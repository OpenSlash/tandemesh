package api

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func (s *Server) listTaskComments(w http.ResponseWriter, r *http.Request) {
	task, err := s.store.GetTask(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if !s.requireTask(w, r, task) {
		return
	}
	items, err := s.store.ListTaskComments(r.Context(), task.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if items == nil {
		items = []*domain.TaskComment{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

type commentRequest struct {
	Body   string `json:"body"`
	Author string `json:"author"`
	// Start also hands the comment to the task's agent to act on.
	Start bool `json:"start"`
	// AgentID is the agent the comment mentions; with Start it acts on the
	// comment instead of the task's agent.
	AgentID string `json:"agentId"`
	// Platform posts the comment on the task's platform instead of keeping
	// it in Tandemesh.
	Platform bool `json:"platform"`
}

func (s *Server) addTaskComment(w http.ResponseWriter, r *http.Request) {
	task, err := s.store.GetTask(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if !s.requireTask(w, r, task) {
		return
	}
	var req commentRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	req.Body = strings.TrimSpace(req.Body)
	if req.Body == "" {
		writeErr(w, http.StatusBadRequest, "E_BODY", "body is required")
		return
	}
	var agentID string
	var last *domain.Run
	if req.Start {
		if task.ActiveRuns > 0 {
			writeErr(w, http.StatusConflict, "E_ACTIVE", "task is already running")
			return
		}
		if req.AgentID != "" {
			agent, err := s.store.GetAgent(r.Context(), req.AgentID)
			if err != nil || agent == nil || !s.agentInWorkspace(agent, task.WorkspaceID) {
				writeErr(w, http.StatusBadRequest, "E_AGENT", "agent not found in this workspace")
				return
			}
		}
		agentID, last, err = s.taskAgent(r.Context(), task, req.AgentID)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return
		}
		if agentID == "" {
			writeErr(w, http.StatusConflict, "E_NO_AGENT", "assign the task to an agent first")
			return
		}
	}
	if req.Platform {
		posted, _, err := s.postPlatformComment(r.Context(), task, req.Body, "")
		if err != nil {
			writePlatformCommentErr(w, err)
			return
		}
		out := map[string]any{"platformComment": posted}
		if req.Start {
			run, err := s.continueTask(r.Context(), task, agentID, last, req.Body)
			if err != nil {
				writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
				return
			}
			// Asked on the platform, answered there, whatever the project's
			// comment writeback says.
			if _, err := s.store.ClaimIdempotency(r.Context(), explicitCommentKey+run.ID, run.ID); err != nil {
				s.log.Warn("mark platform reply", "run", run.ID, "err", err)
			}
			out["run"] = run
		}
		writeJSON(w, http.StatusCreated, out)
		return
	}
	author := req.Author
	if author == "" {
		author = userOf(r)
	}
	comment := &domain.TaskComment{
		ID: "cmt_" + ulid.Make().String(), TaskID: task.ID, Author: author,
		Body: req.Body, CreatedAt: time.Now().UTC(),
	}
	if err := s.store.AddTaskComment(r.Context(), comment); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	s.recordTaskEvent(r.Context(), task.ID, "task.comment", map[string]any{
		"commentId": comment.ID, "body": comment.Body, "author": comment.Author,
	})
	if !req.Start {
		writeJSON(w, http.StatusCreated, comment)
		return
	}
	run, err := s.continueTask(r.Context(), task, agentID, last, comment.Body)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"comment": comment, "run": run})
}

// taskAgent is the agent a reply on the task goes to: the one mentioned, else
// the one assigned, else the one that ran it last; last is that agent's
// latest run on it.
func (s *Server) taskAgent(ctx context.Context, task *domain.Task, mentioned string) (string, *domain.Run, error) {
	runs, err := s.store.ListRunsByTask(ctx, task.ID)
	if err != nil {
		return "", nil, fmt.Errorf("list task runs: %w", err)
	}
	agentID := cmp.Or(mentioned, task.AssigneeAgentID)
	for i := len(runs) - 1; i >= 0; i-- {
		if agentID == "" || runs[i].AgentID == agentID {
			return runs[i].AgentID, runs[i], nil
		}
	}
	return agentID, nil, nil
}

// continueTask has the agent act on what the user said, in a run of the
// task. It goes on in the session of the agent's last run here, so the agent
// remembers what it found whatever its context setting; with none to go on
// in, it starts the task with the words as extra instructions.
func (s *Server) continueTask(ctx context.Context, task *domain.Task, agentID string, last *domain.Run, text string) (*domain.Run, error) {
	repo, base, role := "", "main", domain.RoleImplementer
	if last != nil {
		repo, base = last.Repo, cmp.Or(last.Base, "main")
		if last.Role == domain.RoleLead || last.Role == domain.RoleReviewer {
			role = last.Role
		}
		if last.SessionID != "" {
			sess, err := s.store.GetAgentSession(ctx, last.SessionID)
			if err != nil {
				return nil, fmt.Errorf("get session: %w", err)
			}
			if sess != nil && sess.Status == "active" {
				return s.newTaskRun(ctx, task, agentID, role, repo, base, "", sess.ID, text)
			}
		}
	}
	prompt, err := s.taskPrompt(ctx, task, text)
	if err != nil {
		return nil, fmt.Errorf("task prompt: %w", err)
	}
	return s.createTaskRun(ctx, task, agentID, role, repo, base, prompt)
}
