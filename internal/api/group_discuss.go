package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// leadChatInstructions frame a chat with the lead about its group run: the
// lead explains and weighs alternatives, and leaves the work to the members.
const leadChatInstructions = `A person wants to talk with you, the lead, about this group run: the plan, the
work so far and the results. Answer their questions, explain reasons and weigh
alternatives they raise. You may read the code to answer. Do not change files,
do not start the work and do not run anything that changes state: the members do
the work. A message may start with what changed in the run since your last
answer. When the person asks for a summary, give short points they can approve
or send back the plan with, add as a note the members read, or start the task
again with.`

// stepOutputLimit keeps each step's reply in the chat short; the run page
// has the rest.
const stepOutputLimit = 3000

// discussGroupPlan opens the chat with the group's lead about one group run,
// at any point of it, seeded with the task and the run so far. Asking again
// returns the chat already open for that run.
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
	task, err := s.store.GetTask(ctx, gr.TaskID)
	if err != nil || task == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "task not found")
		return
	}
	t, err := s.runTeam(ctx, gr)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if t.lead == "" {
		writeErr(w, http.StatusConflict, "E_LEAD", "the group has no lead")
		return
	}
	open, err := s.store.FindGroupChat(ctx, gr.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if open != nil {
		writeJSON(w, http.StatusOK, open)
		return
	}
	base, err := s.taskPrompt(ctx, task, "")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_TASK", err.Error())
		return
	}
	state, err := s.groupRunState(ctx, gr, t, time.Time{})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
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
	seed := fmt.Sprintf("%s\nTask:\n%s\n\n%s\n\n%s", t.brief(t.lead, domain.RoleLead), base, state, leadChatInstructions)
	sess, err := s.store.CreateAgentSession(ctx, &domain.AgentSession{
		WorkspaceID: gr.WorkspaceID,
		TaskID:      task.ID,
		AgentID:     t.lead,
		Backend:     backend,
		CreatedBy:   userOf(r),
		Mode:        "chat",
		Title:       "Chat with the lead · " + truncate(task.Title, 60),
		Repo:        gr.Repo,
		Base:        branch,
		Context:     seed,
		GroupRunID:  gr.ID,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	s.recordTaskEvent(ctx, task.ID, "task.session.created", map[string]any{
		"sessionId": sess.ID, "mode": sess.Mode, "agentId": sess.AgentID, "groupRunId": gr.ID,
	})
	writeJSON(w, http.StatusCreated, sess)
}

// leadChatUpdate is what changed in the chat's group run since its last
// message, to lead the next one; empty when nothing did. A failed lookup
// leaves the update out rather than the person's message: the lead can still
// answer from what it was told before.
func (s *Server) leadChatUpdate(ctx context.Context, sess *domain.AgentSession) string {
	if sess.GroupRunID == "" {
		return ""
	}
	// The seed, not sent yet, was read when the chat opened.
	since := sess.CreatedAt
	if sess.Context == "" {
		last, err := s.store.LastSessionRunAt(ctx, sess.ID)
		if err != nil {
			s.log.Warn("lead chat update", "session", sess.ID, "err", err)
			return ""
		}
		since = last
	}
	if since.IsZero() {
		return ""
	}
	gr, err := s.store.GetGroupRun(ctx, sess.GroupRunID)
	if err != nil || gr == nil {
		s.log.Warn("lead chat update", "session", sess.ID, "groupRun", sess.GroupRunID, "err", err)
		return ""
	}
	t, err := s.runTeam(ctx, gr)
	if err == nil {
		var state string
		if state, err = s.groupRunState(ctx, gr, t, since); err == nil {
			return state
		}
	}
	s.log.Warn("lead chat update", "session", sess.ID, "err", err)
	return ""
}

// groupRunState tells the lead where its group run stands: its status, the
// decision waiting, and each step with what its agent said. With since set,
// it keeps only what happened after it, and is empty when nothing did.
func (s *Server) groupRunState(ctx context.Context, gr *domain.GroupRun, t *team, since time.Time) (string, error) {
	update := !since.IsZero()
	runs, err := s.groupRunSteps(ctx, gr)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, run := range runs {
		ended := run.Status.Terminal()
		if update && (!ended || run.EndedAt == nil || !run.EndedAt.After(since)) {
			continue
		}
		role := run.Role
		if role == "" {
			role = domain.RoleImplementer
		}
		fmt.Fprintf(&b, "\n### %s · %s · %s", role, t.name(run.AgentID), run.Status)
		if run.Outcome != "" && run.Outcome != domain.RunOutcomeDone {
			fmt.Fprintf(&b, " · %s: %s", run.Outcome, run.OutcomeReason)
		}
		b.WriteString(" (run " + run.ID + ")\n")
		if !ended {
			continue
		}
		if run.ErrorMessage != "" {
			b.WriteString("Error: " + run.ErrorMessage + "\n")
		}
		if out := strings.TrimSpace(s.agentOutput(ctx, run.ID)); out != "" {
			if len(out) > stepOutputLimit {
				cut := len(out) - stepOutputLimit
				for cut < len(out) && !utf8.RuneStart(out[cut]) {
					cut++
				}
				out = "…" + out[cut:]
			}
			b.WriteString(out + "\n")
		}
	}
	steps := b.String()
	var head strings.Builder
	status := gr.Status
	if gr.Status == domain.GroupRunRunning {
		status += ", step " + fmt.Sprint(gr.Step+1)
	}
	if !update || gr.UpdatedAt.After(since) {
		fmt.Fprintf(&head, "Group run status: %s.\n", status)
	}
	gate, err := s.openPlanGate(ctx, gr)
	if err != nil {
		return "", err
	}
	if gate != nil && (!update || gate.CreatedAt.After(since)) {
		head.WriteString("\nYour plan, waiting for the person's decision:\n" + gate.Question + "\n")
	}
	// A note or feedback given since comes along with the change it made to the run.
	if !update || gr.UpdatedAt.After(since) {
		if gr.ApprovalNote != "" {
			head.WriteString("\nThe person approved the plan with this note:\n" + gr.ApprovalNote + "\n")
		}
		if gr.Feedback != "" {
			head.WriteString("\nChanges asked for in the last review:\n" + gr.Feedback + "\n")
		}
	}
	if gr.Status != domain.GroupRunRunning && (!update || gr.UpdatedAt.After(since)) {
		if gr.Error != "" {
			head.WriteString("It stopped: " + gr.Error + "\n")
		}
		if gr.PullRequest != "" {
			head.WriteString("Draft pull request: " + gr.PullRequest + "\n")
		}
	}
	if update && steps == "" && head.Len() == 0 {
		return "", nil
	}
	var out strings.Builder
	if update {
		out.WriteString("Since then, in the group run:\n")
	} else {
		out.WriteString("The group run so far:\n")
	}
	out.WriteString(head.String())
	if steps != "" {
		out.WriteString("\nSteps:" + steps)
	}
	return strings.TrimRight(out.String(), "\n"), nil
}

// groupRunSteps are the task's runs that belong to the group run: started
// after it and before the task's next group run, not chats.
func (s *Server) groupRunSteps(ctx context.Context, gr *domain.GroupRun) ([]*domain.Run, error) {
	all, err := s.store.ListRunsByTask(ctx, gr.TaskID)
	if err != nil {
		return nil, err
	}
	others, err := s.store.ListGroupRuns(ctx, gr.TaskID, "")
	if err != nil {
		return nil, err
	}
	var until time.Time
	for _, other := range others {
		if other.CreatedAt.After(gr.CreatedAt) && (until.IsZero() || other.CreatedAt.Before(until)) {
			until = other.CreatedAt
		}
	}
	var out []*domain.Run
	for _, run := range all {
		if run.Role == "chat" || run.Work.Type == "session" || run.CreatedAt.Before(gr.CreatedAt) {
			continue
		}
		if !until.IsZero() && !run.CreatedAt.Before(until) {
			continue
		}
		out = append(out, run)
	}
	return out, nil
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
