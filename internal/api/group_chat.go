package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// groupChatInstructions frame a free chat with a group's lead before there is
// a task: anything goes, and the outcome may become the group's work.
const groupChatInstructions = `A person opened this chat with you from your team's page. Help with whatever
they ask: research, reading or changing code, trying things out, or questions
unrelated to the team. They may hand the outcome to the team as a task, which
you then plan for the members. When they ask for a handoff, write only the
handoff: a one-line title first, then the goal, the approach, what is in and out
of scope, and how to check that it is done.`

type openGroupChatRequest struct {
	Repo string `json:"repo"`
}

// openGroupChat opens a new chat with a group's lead, not tied to a task. A
// group without members has no one to talk to.
func (s *Server) openGroupChat(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var req openGroupChatRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	group, err := s.store.GetGroup(ctx, chi.URLParam(r, "id"))
	if err != nil || group == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "group not found")
		return
	}
	if !s.requireWorkspace(w, r, group.WorkspaceID) {
		return
	}
	t, err := s.loadTeam(ctx, group.ID)
	if err != nil {
		writeErr(w, http.StatusConflict, "E_GROUP", err.Error())
		return
	}
	backend := ""
	if agent := t.agents[t.lead]; agent != nil {
		backend = agent.Backend
	}
	sess, err := s.store.CreateAgentSession(ctx, &domain.AgentSession{
		WorkspaceID: group.WorkspaceID,
		AgentID:     t.lead,
		Backend:     backend,
		CreatedBy:   userOf(r),
		Mode:        "chat",
		Title:       domain.DefaultSessionTitle,
		Repo:        strings.TrimSpace(req.Repo),
		Base:        "main",
		Context:     t.brief(t.lead, domain.RoleLead) + "\n" + groupChatInstructions,
		GroupID:     group.ID,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, sess)
}

type handOffRequest struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	Repo  string `json:"repo"`
}

type handOffResponse struct {
	Task     *domain.Task     `json:"task"`
	GroupRun *domain.GroupRun `json:"groupRun"`
}

// handOffSession turns a group chat's outcome into a local task the group
// works on, and makes the chat that run's lead chat.
func (s *Server) handOffSession(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sess, err := s.store.GetAgentSession(ctx, chi.URLParam(r, "id"))
	if err != nil || sess == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "session not found")
		return
	}
	if !s.requireWorkspace(w, r, sess.WorkspaceID) {
		return
	}
	var req handOffRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	req.Title = strings.TrimSpace(req.Title)
	if req.Title == "" {
		writeErr(w, http.StatusBadRequest, "E_FIELDS", "title is required")
		return
	}
	if sess.GroupID == "" {
		writeErr(w, http.StatusConflict, "E_GROUP", "this chat was not opened for a group")
		return
	}
	if sess.GroupRunID != "" {
		writeErr(w, http.StatusConflict, "E_HANDED_OFF", "this chat already handed its work to the group")
		return
	}
	group, err := s.store.GetGroup(ctx, sess.GroupID)
	if err != nil || group == nil || group.WorkspaceID != sess.WorkspaceID {
		writeErr(w, http.StatusConflict, "E_GROUP", "the group is gone")
		return
	}
	repo := strings.TrimSpace(req.Repo)
	if repo == "" {
		repo = sess.Repo
	}
	ref := domain.WorkRef{Provider: "local", Instance: sess.WorkspaceID, Type: "task", ID: "tsk_" + ulid.Make().String()}
	task, err := s.store.EnsureTaskIn(ctx, sess.WorkspaceID, ref, domain.Snapshot{Title: req.Title, Body: strings.TrimSpace(req.Body)})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if err := s.store.SetTaskOrigin(ctx, task.ID, "local"); err != nil {
		s.log.Warn("hand off: task origin", "task", task.ID, "err", err)
	}
	task.Origin = "local"
	gr, err := s.startGroupRun(ctx, task, group.ID, repo)
	if errors.Is(err, errGroupRunActive) {
		writeErr(w, http.StatusConflict, "E_ACTIVE", err.Error())
		return
	}
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "E_GROUP", err.Error())
		return
	}
	note := fmt.Sprintf("The person handed this to the team as the task %q. You plan it for the members as usual; "+
		"from here this chat follows that group run, and messages may start with what changed in it.", req.Title)
	if ok, err := s.store.HandAgentSessionToGroupRun(ctx, sess.ID, task.ID, gr.ID, note); err != nil || !ok {
		// The task and its run stand; only the chat stays apart from them.
		s.log.Warn("hand off: tie chat", "session", sess.ID, "groupRun", gr.ID, "tied", ok, "err", err)
	}
	s.recordTaskEvent(ctx, task.ID, "task.session.created", map[string]any{
		"sessionId": sess.ID, "mode": sess.Mode, "agentId": sess.AgentID, "groupRunId": gr.ID,
	})
	writeJSON(w, http.StatusCreated, handOffResponse{Task: task, GroupRun: gr})
}
