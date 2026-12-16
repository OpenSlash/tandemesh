package api

import (
	"context"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// taskInstanceName resolves the human name of a task's source project: the
// binding name, or the workspace name for local work. It falls back to the raw
// instance when no name is known.
func (s *Server) taskInstanceName(ctx context.Context, task *domain.Task) string {
	if task == nil {
		return ""
	}
	if task.Provider == "local" || task.Origin == "local" || (task.Instance != "" && task.Instance == task.WorkspaceID) {
		if workspace, err := s.store.GetWorkspace(ctx, task.WorkspaceID); err == nil && workspace != nil && workspace.Name != "" {
			return workspace.Name
		}
		return task.Instance
	}
	bindings, err := s.store.ListBindings(ctx, task.WorkspaceID, "")
	if err == nil {
		bestScope, name := -1, ""
		for _, binding := range bindings {
			if binding.Provider != task.Provider || binding.Name == "" || binding.Name == binding.ExternalID ||
				!domain.InstanceCovers(binding.ExternalID, task.Instance) {
				continue
			}
			if len(binding.ExternalID) > bestScope {
				bestScope, name = len(binding.ExternalID), binding.Name
			}
		}
		if name != "" {
			return name
		}
	}
	return task.Instance
}
