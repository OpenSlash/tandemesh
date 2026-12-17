package api

import (
	"context"

	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/store"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// linkPushEvent links commits in a normalized push to tasks whose key appears
// in the commit message. The binding carries the workspace authority, so a
// push verified for one connection cannot write into another workspace.
func (s *Server) linkPushEvent(ctx context.Context, provider string, payload *integration.PushEvent, binding *domain.ResourceBinding) int {
	if payload == nil || payload.Repo == "" || binding == nil || !domain.InstanceCovers(binding.ExternalID, payload.Repo) {
		return 0
	}
	tasks, err := s.store.AllTasks(ctx, store.TaskFilter{
		Workspace: binding.WorkspaceID, Provider: provider, Instance: payload.Repo,
	})
	if err != nil {
		return 0
	}
	linked := 0
	for _, commit := range payload.Commits {
		for _, task := range tasks {
			if !taskKeyInText(task, commit.Message) {
				continue
			}
			item := &domain.TaskCommitLink{
				ID: "commit_" + ulid.Make().String(), TaskID: task.ID, WorkspaceID: task.WorkspaceID,
				Provider: provider, Repo: payload.Repo, SHA: commit.ID,
				URL: commit.URL, Message: commit.Message, Author: commit.Author,
			}
			if err := s.store.UpsertTaskCommit(ctx, item); err == nil {
				linked++
			}
		}
	}
	return linked
}
