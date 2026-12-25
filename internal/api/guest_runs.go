package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/assistant"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/scheduler"
	"github.com/OpenSlash/tandemesh/internal/store"
)

// What one guest may use of the owner's machines and model.
const (
	// One agent at a time works for a guest, on a run or in a conversation.
	guestRunsPerDay = 20
	guestPromptMax  = 8000
)

func guestCollaborates(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if guestOf(r).Role != domain.GuestCollaborator {
			writeErr(w, http.StatusForbidden, "E_GUEST_ROLE", "this access is for viewing only")
			return
		}
		next.ServeHTTP(w, r)
	})
}

type guestAgentView struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// agentsForGuests lists the workspace's agents that some machine can run
// isolated for a guest.
func (s *Server) agentsForGuests(ctx context.Context, workspaceID string) ([]guestAgentView, error) {
	agents, err := s.store.ListAgents(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	machines, err := s.store.ListMachines(ctx)
	if err != nil {
		return nil, err
	}
	out := []guestAgentView{}
	for _, a := range agents {
		if a.Role == assistant.Role {
			continue
		}
		for _, m := range machines {
			if (a.MachineID == "" || a.MachineID == m.ID) && scheduler.WhyNotIsolated(m, a.Backend, true) == "" {
				out = append(out, guestAgentView{ID: a.ID, Name: a.Name})
				break
			}
		}
	}
	return out, nil
}

func (s *Server) guestAgents(w http.ResponseWriter, r *http.Request) {
	agents, err := s.agentsForGuests(r.Context(), guestOf(r).WorkspaceID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", "could not read the agents")
		return
	}
	ws, err := s.store.GetWorkspace(r.Context(), guestOf(r).WorkspaceID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", "could not read the workspace")
		return
	}
	rules, err := scheduler.GuestIsolation(r.Context(), s.store, ws, guestOf(r).ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", "could not read the access")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": agents, "folder": ws != nil && ws.Workdir != "" || rules.Open})
}

// startGuestRun has an agent work on a task for a guest. With the same agent
// it goes on in the guest's own conversation, never in one of the owner's.
func (s *Server) startGuestRun(w http.ResponseWriter, r *http.Request) {
	ctx, guest := r.Context(), guestOf(r)
	var req struct {
		AgentID string `json:"agentId"`
		Prompt  string `json:"prompt"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BAD_REQUEST", "invalid JSON body")
		return
	}
	req.Prompt = strings.TrimSpace(req.Prompt)
	if len([]rune(req.Prompt)) > guestPromptMax {
		writeErr(w, http.StatusBadRequest, "E_BAD_REQUEST", "the instructions are too long")
		return
	}
	failed := func(err error) {
		s.log.Warn("start a guest's run", "guest", guest.ID, "err", err)
		writeErr(w, http.StatusInternalServerError, "E_DB", "could not start the agent")
	}
	agents, err := s.agentsForGuests(ctx, guest.WorkspaceID)
	if err != nil {
		failed(err)
		return
	}
	known := false
	for _, a := range agents {
		known = known || a.ID == req.AgentID
	}
	if !known {
		writeErr(w, http.StatusBadRequest, "E_GUEST_AGENT", "guests cannot use this agent")
		return
	}

	s.guestMu.Lock()
	defer s.guestMu.Unlock()
	// Read under the lock, so that another guest's run on it is seen.
	task := s.guestTaskByID(w, r)
	if task == nil {
		return
	}
	actor := domain.GuestActor(guest.ID)
	busy, err := s.guestBusy(ctx, actor)
	if err != nil {
		failed(err)
		return
	}
	if busy {
		writeErr(w, http.StatusConflict, "E_GUEST_BUSY", "one of your agents is still working")
		return
	}
	today, err := s.store.CountRunsBy(ctx, actor, time.Now().Add(-24*time.Hour))
	if err != nil {
		failed(err)
		return
	}
	if today >= guestRunsPerDay {
		writeErr(w, http.StatusTooManyRequests, "E_GUEST_LIMIT", "the limit for one day is reached")
		return
	}
	if !s.taskStartable(w, r, task) {
		return
	}
	repo, base, err := s.guestRepo(ctx, task)
	if err != nil {
		failed(err)
		return
	}
	if repo == "" {
		// It would work in the owner's own folder.
		writeErr(w, http.StatusConflict, "E_GUEST_REPO", "the task has no repository for an agent to work in")
		return
	}
	session, err := s.store.FindAgentSessionBy(ctx, actor, task.ID, req.AgentID)
	if err != nil {
		failed(err)
		return
	}
	prompt := req.Prompt
	if session == nil || prompt == "" {
		prompt = taskBrief(task, req.Prompt)
	}
	if session == nil {
		agent, err := s.store.GetAgent(ctx, req.AgentID)
		if err != nil || agent == nil {
			failed(err)
			return
		}
		if session, err = s.store.CreateAgentSession(ctx, &domain.AgentSession{
			WorkspaceID: task.WorkspaceID, TaskID: task.ID, AgentID: agent.ID, Backend: agent.Backend, Model: agent.Model,
			Mode: "chat", Title: task.Title, Repo: repo, Base: base, Status: "active", CreatedBy: actor,
		}); err != nil {
			failed(err)
			return
		}
	}
	run, err := s.newTaskRun(ctx, task, req.AgentID, "", repo, base, "", session.ID, prompt, taskRunOptions{CreatedBy: actor})
	if err != nil {
		failed(err)
		return
	}
	s.auditGuest(r, guest, actor, "guest.run")
	writeJSON(w, http.StatusCreated, map[string]string{"id": run.ID})
}

// guestRepo is where a guest's agent works on a task: the task's own
// repository, else the one its latest run used. A guest does not choose.
func (s *Server) guestRepo(ctx context.Context, task *domain.Task) (repo, base string, err error) {
	if task.WorkType == domain.WorkPullRequest {
		checkout, err := pullRequestCheckout(task)
		return checkout.Repo, checkout.Base, err
	}
	runs, err := s.store.ListRunsByTask(ctx, task.ID)
	if err != nil {
		return "", "", err
	}
	repo, base = s.issueRepo(ctx, task), "main"
	for _, run := range runs {
		if run.Repo != "" && run.Base != "" && (repo == "" || run.Repo == repo) {
			base = run.Base
		}
	}
	if repo == "" {
		for _, run := range runs {
			if run.Repo != "" {
				repo = run.Repo
			}
		}
	}
	return repo, base, nil
}

func (s *Server) cancelGuestRun(w http.ResponseWriter, r *http.Request, run *domain.Run) {
	actor := domain.GuestActor(guestOf(r).ID)
	if run.CreatedBy != actor {
		writeErr(w, http.StatusForbidden, "E_FORBIDDEN", "only runs you started can be stopped")
		return
	}
	ok, err := s.cancelRunNow(r.Context(), run.ID, actor)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", "could not stop the agent")
		return
	}
	if !ok {
		writeErr(w, http.StatusConflict, "E_STATE", "the agent has already stopped")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "cancelled"})
}

// guestNames looks up guests' names, each workspace once.
type guestNames struct {
	store *store.Store
	known map[string]map[string]string
}

func (n *guestNames) of(ctx context.Context, workspaceID, id string) string {
	names, ok := n.known[workspaceID]
	if !ok {
		names = map[string]string{}
		guests, _ := n.store.ListGuests(ctx, workspaceID) // only for show: the id does otherwise
		for _, g := range guests {
			names[g.ID] = g.Name
		}
		if n.known == nil {
			n.known = map[string]map[string]string{}
		}
		n.known[workspaceID] = names
	}
	if names[id] == "" {
		return id
	}
	return names[id]
}

// nameGuests says who started the runs that guests did.
func (s *Server) nameGuests(ctx context.Context, runs ...*domain.Run) {
	names := guestNames{store: s.store}
	for _, run := range runs {
		if guest := domain.GuestIDOf(run.CreatedBy); guest != "" {
			run.GuestName = names.of(ctx, run.WorkspaceID, guest)
		}
	}
}
