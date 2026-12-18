package api

import (
	"context"
	"time"

	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// automationForTask finds the event automation whose connection matches the task instance.
func (s *Server) automationForTask(ctx context.Context, task *domain.Task) *domain.Automation {
	automations, err := s.store.ListAutomations(ctx, task.WorkspaceID)
	if err != nil {
		return nil
	}
	for _, automation := range automations {
		if automation.Schedule != "" || automation.Provider != task.Provider {
			continue
		}
		conn, err := s.store.GetConnection(ctx, automation.ConnectionID)
		if err == nil && conn != nil {
			if domain.InstanceCovers(conn.Instance, task.Instance) {
				return automation
			}
			if bindings, err := s.store.ListBindings(ctx, task.WorkspaceID, conn.ID); err == nil {
				for _, binding := range bindings {
					if domain.InstanceCovers(binding.ExternalID, task.Instance) && binding.Enabled {
						return automation
					}
				}
			}
		}
	}
	return nil
}

// conflictPolicy reads the automation conflict strategy; platform is the default.
func conflictPolicy(b *domain.Automation) string {
	if b == nil || b.Writeback == nil {
		return "platform"
	}
	if value, ok := b.Writeback["conflict"].(string); ok {
		switch value {
		case "local", "manual":
			return value
		}
	}
	return "platform"
}

// targetStateName resolves the provider state name for a local status.
func targetStateName(b *domain.Automation, status string) string {
	if b == nil {
		return ""
	}
	key := ""
	switch status {
	case domain.TaskOpen:
		key = "stateOpen"
	case domain.TaskInProgress:
		key = "stateInProgress"
	case domain.TaskDone:
		key = "stateDone"
	case domain.TaskCancelled:
		key = "stateCancelled"
	}
	if key != "" && b.Writeback != nil {
		if value, ok := b.Writeback[key].(string); ok && value != "" {
			return value
		}
	}
	for name, mapped := range b.StateMap {
		if mapped == status {
			return name
		}
	}
	return ""
}

// enqueueStatusWriteback pushes a local status change back to the platform.
// A binding with writebackStatus on opts in by itself; otherwise the
// deployment-wide flag and the automation's status option both have to be on.
func (s *Server) enqueueStatusWriteback(ctx context.Context, task *domain.Task, status string) {
	// A pull request's state is the platform's: "done" would close it unmerged.
	if task == nil || task.WorkType == domain.WorkPullRequest {
		return
	}
	binding, _ := s.store.FindBinding(ctx, task.Provider, task.Instance)
	bindingOn := binding != nil && binding.Settings[settingWritebackStatus] == "true"
	automation := s.automationForTask(ctx, task)
	legacyOn := s.cfg.WritebackState && automation != nil && boolOption(automation.Writeback, "status", false)
	if !bindingOn && !legacyOn {
		return
	}
	ad, ok := s.integrations.Get(task.Provider)
	if !ok || !hasCapability(ad, integration.CapTransition) {
		return
	}
	target, connectionID, accountID := "", "", ""
	if binding != nil {
		target = binding.Settings[stateOutPrefix+status]
		connectionID, accountID = binding.ConnectionID, binding.AccountID
	}
	if target == "" && automation != nil {
		target = targetStateName(automation, status)
	}
	if connectionID == "" && automation != nil {
		connectionID = automation.ConnectionID
	}
	cred := s.accountCredential(ctx, task.Provider, accountID, s.providerCredential(ctx, task.Provider, connectionID))
	target = s.resolveStateTarget(ctx, ad, cred, task, target, status)
	if target == "" {
		return
	}
	item := &domain.Writeback{
		ID: "wb_" + ulid.Make().String(),
		// Each change is its own: setting a status again, after another, is
		// written back again.
		RunID:        "status:" + task.ID + ":" + status + ":" + ulid.Make().String(),
		Provider:     task.Provider,
		ConnectionID: connectionID,
		Action:       "transition",
		Work: domain.WorkRef{
			Provider: task.Provider, Instance: task.Instance, Type: task.WorkType,
			ID: task.WorkID, URL: task.URL, Revision: task.Revision,
		},
		URL:    target,
		Kind:   "transition",
		NextAt: time.Now().UTC(),
	}
	if err := s.store.EnqueueWriteback(ctx, item); err != nil {
		s.log.Warn("enqueue status writeback", "task", task.ID, "err", err)
	}
}
