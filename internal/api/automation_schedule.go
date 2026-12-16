package api

import (
	"context"
	"time"

	"github.com/OpenSlash/tandemesh/internal/automation"
	"github.com/OpenSlash/tandemesh/internal/domain"
)

// StartScheduledAutomation starts a cron automation through the same task run
// builder as interactive and event runs, preserving its optional session reuse.
func (s *Server) StartScheduledAutomation(ctx context.Context, a *domain.Automation, _ time.Time) (*domain.Run, error) {
	if err := automation.RunPrecheck(ctx, a); err != nil {
		return nil, err
	}
	workspaceID := a.WorkspaceID
	if workspaceID == "" {
		workspaceID = "ws_default"
	}
	ref := domain.WorkRef{Provider: "automation", Instance: "schedule", Type: "schedule", ID: a.ID}
	if workspaceID != "ws_default" {
		// Keep schedule task history scoped to its workspace; legacy schedule
		// tasks created before workspaces were separate stay in ws_default.
		ref.ID = a.ID + "@" + workspaceID
	}
	task, err := s.store.EnsureTaskIn(ctx, workspaceID, ref, domain.Snapshot{Title: a.Name})
	if err != nil || task == nil {
		return nil, err
	}
	sessionID := ""
	if a.ReuseSession {
		sessionID = a.SessionID
		if sessionID == "" {
			sess, err := s.store.CreateAgentSession(ctx, &domain.AgentSession{
				WorkspaceID: workspaceID, AgentID: a.AgentID, Mode: "chat", Title: a.Name,
			})
			if err != nil {
				return nil, err
			}
			sessionID = sess.ID
			if err := s.store.SetAutomationSession(ctx, a.ID, sessionID); err != nil {
				return nil, err
			}
			a.SessionID = sessionID
		}
	}
	prompt, err := s.taskPrompt(ctx, task, a.Prompt)
	if err != nil {
		return nil, err
	}
	repo := a.Repo
	if a.ReuseSession {
		repo = ""
	}
	base := a.Base
	if base == "" {
		base = "main"
	}
	run, err := s.newTaskRun(ctx, task, a.AgentID, "", repo, base, "", sessionID, prompt, taskRunOptions{
		AutomationID: a.ID,
		Priority:     a.Priority,
		ReuseSession: a.ReuseSession,
		FreshSession: !a.ReuseSession,
	})
	if err != nil {
		return nil, err
	}
	if err := s.store.SetTaskAssignee(ctx, task.ID, a.AgentID); err != nil {
		return nil, err
	}
	if sessionID != "" {
		_ = s.store.RecordSessionRun(ctx, sessionID, "", run.ID)
	}
	return run, nil
}
