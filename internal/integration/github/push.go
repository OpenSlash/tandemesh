package github

import (
	"encoding/json"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

type pushPayload struct {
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
}

// parsePush normalizes a repository push event. It returns nil for other
// payloads so Parse can continue with pull requests and issues.
func parsePush(body []byte) *integration.Event {
	var p pushPayload
	if err := json.Unmarshal(body, &p); err != nil {
		return nil
	}
	if p.Repository.FullName == "" || p.Ref == "" || len(p.Commits) == 0 {
		return nil
	}
	push := &integration.PushEvent{Ref: p.Ref, Repo: p.Repository.FullName}
	for _, commit := range p.Commits {
		author := commit.Author.Username
		if author == "" {
			author = commit.Author.Name
		}
		push.Commits = append(push.Commits, integration.PushCommit{
			ID: commit.ID, URL: commit.URL, Message: commit.Message, Author: author,
		})
	}
	return &integration.Event{Kind: "push", Push: push, Raw: body}
}
