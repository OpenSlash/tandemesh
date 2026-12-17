package api

import (
	"context"
	"time"

	"github.com/OpenSlash/tandemesh/internal/automation"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/store"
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
	ref := automationTaskRef(a, "schedule")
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
	if err := s.store.SetTaskAssignee(ctx, task.ID, a.AgentID, store.AssignedBy{Via: store.AssignedByAutomation, Name: a.Name}); err != nil {
		return nil, err
	}
	if sessionID != "" {
		_ = s.store.RecordSessionRun(ctx, sessionID, "", run.ID)
	}
	return run, nil
}

// automationTaskRef names an automation's own task. Non-default workspaces
// use a distinct id so legacy schedule tasks in ws_default keep their history
// while agent and group paths resolve the same workspace-scoped task.
func automationTaskRef(a *domain.Automation, kind string) domain.WorkRef {
	id := a.ID
	if a.WorkspaceID != "" && a.WorkspaceID != "ws_default" {
		id = a.ID + "@" + a.WorkspaceID
	}
	return domain.WorkRef{Provider: "automation", Instance: kind, Type: kind, ID: id}
}
