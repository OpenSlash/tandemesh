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
	s.enrichTaskInstanceNames(ctx, []*domain.Task{task})
	return task.InstanceName
}

// enrichTaskInstanceNames fills InstanceName for a page of tasks while loading
// bindings and workspace names once per workspace.
func (s *Server) enrichTaskInstanceNames(ctx context.Context, tasks []*domain.Task) {
	bindings := map[string][]*domain.ResourceBinding{}
	workspaces := map[string]string{}
	for _, task := range tasks {
		if task == nil || task.InstanceName != "" {
			continue
		}
		if task.Provider == "local" || task.Origin == "local" || (task.Instance != "" && task.Instance == task.WorkspaceID) {
			name, ok := workspaces[task.WorkspaceID]
			if !ok {
				if workspace, err := s.store.GetWorkspace(ctx, task.WorkspaceID); err == nil && workspace != nil {
					name = workspace.Name
				}
				workspaces[task.WorkspaceID] = name
			}
			if name != "" {
				task.InstanceName = name
				continue
			}
		} else {
			list, ok := bindings[task.WorkspaceID]
			if !ok {
				list, _ = s.store.ListBindings(ctx, task.WorkspaceID, "")
				bindings[task.WorkspaceID] = list
			}
			bestScope, name := -1, ""
			for _, binding := range list {
				if binding.Provider != task.Provider || binding.Name == "" || binding.Name == binding.ExternalID ||
					!domain.InstanceCovers(binding.ExternalID, task.Instance) {
					continue
				}
				if len(binding.ExternalID) > bestScope {
					bestScope, name = len(binding.ExternalID), binding.Name
				}
			}
			if name != "" {
				task.InstanceName = name
				continue
			}
		}
		task.InstanceName = task.Instance
	}
}
