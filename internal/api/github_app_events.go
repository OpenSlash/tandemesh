package api

import (
	"context"

	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/store"
)

type githubAppPushPayload struct {
	Ref        string `json:"ref"`
	Repository struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
	Commits []struct {
		ID      string `json:"id"`
		URL     string `json:"url"`
		Message string `json:"message"`
		Author  struct {
			Name     string `json:"name"`
			Username string `json:"username"`
		} `json:"author"`
	} `json:"commits"`
	HeadCommit *struct {
		ID      string `json:"id"`
		URL     string `json:"url"`
		Message string `json:"message"`
		Author  struct {
			Name     string `json:"name"`
			Username string `json:"username"`
		} `json:"author"`
	} `json:"head_commit"`
}

func (s *Server) linkGitHubPushEvent(ctx context.Context, payload githubAppPushPayload) int {
	if payload.Repository.FullName == "" {
		return 0
	}
	binding, _ := s.store.FindBinding(ctx, "github", payload.Repository.FullName)
	if binding == nil {
		return 0
	}
	tasks, err := s.store.AllTasks(ctx, store.TaskFilter{
		Workspace: binding.WorkspaceID, Provider: "github", Instance: payload.Repository.FullName,
	})
	if err != nil {
		return 0
	}
	commits := payload.Commits
	linked := 0
	for _, commit := range commits {
		for _, task := range tasks {
			if !taskKeyInText(task, commit.Message) {
				continue
			}
			author := commit.Author.Username
			if author == "" {
				author = commit.Author.Name
			}
			item := &domain.TaskCommitLink{
				ID: "commit_" + ulid.Make().String(), TaskID: task.ID, WorkspaceID: task.WorkspaceID,
				Provider: "github", Repo: payload.Repository.FullName, SHA: commit.ID,
				URL: commit.URL, Message: commit.Message, Author: author,
			}
			if err := s.store.UpsertTaskCommit(ctx, item); err == nil {
				linked++
			}
		}
	}
	return linked
}
