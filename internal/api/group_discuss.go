package api

import (
	"context"
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// discussInstructions frame a chat about a plan waiting for a decision: the
// lead explains and weighs alternatives, and leaves the decision and the
// code alone.
const discussInstructions = `A person wants to talk your plan through before deciding on it. Answer their
questions, explain your reasons and weigh alternatives they raise. You may read
the code to answer. Do not change files and do not start the work: the plan is
not approved yet. When the person asks for a summary, list the changes you
agreed on as short points they can send back as the plan's changes.`

// discussGroupPlan opens a chat with the group's lead about the plan that is
// waiting for a decision, seeded with the task and the plan. Asking again
// for the same plan returns the chat already open.
func (s *Server) discussGroupPlan(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	gr, err := s.store.GetGroupRun(ctx, chi.URLParam(r, "id"))
	if err != nil || gr == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "group run not found")
		return
	}
	if !s.requireWorkspace(w, r, gr.WorkspaceID) {
		return
	}
	gate, err := s.openPlanGate(ctx, gr)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if gate == nil {
		writeErr(w, http.StatusConflict, "E_STATE", "no plan is waiting for a decision")
		return
	}
	task, err := s.store.GetTask(ctx, gr.TaskID)
	if err != nil || task == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "task not found")
		return
	}
	t, err := s.loadTeam(ctx, gr.GroupID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if t.lead == "" {
		writeErr(w, http.StatusConflict, "E_LEAD", "the group has no lead")
		return
	}
	title := "Discuss the plan · " + truncate(task.Title, 60)
	if open, err := s.store.FindReusableAgentSession(ctx, gr.WorkspaceID, task.ID, t.lead); err == nil && open != nil &&
		open.Title == title && !open.CreatedAt.Before(gate.CreatedAt) {
		writeJSON(w, http.StatusOK, open)
		return
	}
	base, err := s.taskPrompt(ctx, task, "")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_TASK", err.Error())
		return
	}
	branch := "main"
	if plan, err := s.store.GetRun(ctx, gr.PlanRunID); err == nil && plan != nil && plan.Base != "" {
		branch = plan.Base
	}
	backend := ""
	if agent := t.agents[t.lead]; agent != nil {
		backend = agent.Backend
	}
	seed := fmt.Sprintf("%s\nTask:\n%s\n\nYour plan, waiting for the person's decision:\n%s\n\n%s",
		t.brief(t.lead, domain.RoleLead), base, gate.Question, discussInstructions)
	// The chat shares the task and repository, so on the lead's machine it
	// reads the group's worktree, the code the plan was made against.
	sess, err := s.store.CreateAgentSession(ctx, &domain.AgentSession{
		WorkspaceID: gr.WorkspaceID,
		TaskID:      task.ID,
		AgentID:     t.lead,
		Backend:     backend,
		CreatedBy:   userOf(r),
		Mode:        "chat",
		Title:       title,
		Repo:        gr.Repo,
		Base:        branch,
		Context:     seed,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	s.recordTaskEvent(ctx, task.ID, "task.session.created", map[string]any{
		"sessionId": sess.ID, "mode": sess.Mode, "agentId": sess.AgentID, "gateId": gate.ID,
	})
	writeJSON(w, http.StatusCreated, sess)
}

// openPlanGate is the decision the group run is waiting on, or nil.
func (s *Server) openPlanGate(ctx context.Context, gr *domain.GroupRun) (*domain.DecisionGate, error) {
	if gr.Status != domain.GroupRunRunning || gr.GateID == "" {
		return nil, nil
	}
	gate, err := s.store.GetGate(ctx, gr.GateID)
	if err != nil || gate == nil || gate.Status != "open" {
		return nil, err
	}
	return gate, nil
}
