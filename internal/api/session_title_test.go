package api

import (
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// A chat opened without a title is named after its first message; one with a
// title keeps it.
func TestSessionTakesTitleFromFirstMessage(t *testing.T) {
	ts := newTestServer(t)
	agent := postJSON[domain.Agent](t, ts.URL+"/api/v1/agents", map[string]any{
		"workspaceId": "ws_default", "name": "title agent", "backend": "claude",
	})
	for _, tc := range []struct{ title, want string }{
		{"", "Which runs failed today?"},
		{"Release notes", "Release notes"},
	} {
		sess := postJSON[domain.AgentSession](t, ts.URL+"/api/v1/sessions", map[string]any{
			"workspaceId": "ws_default", "title": tc.title, "agentId": agent.ID,
		})
		postJSON[domain.Run](t, ts.URL+"/api/v1/sessions/"+sess.ID+"/runs", map[string]any{"prompt": "Which runs failed today?\nList them."})
		got := getJSON[struct {
			Session domain.AgentSession `json:"session"`
		}](t, ts.URL+"/api/v1/sessions/"+sess.ID)
		if got.Session.Title != tc.want {
			t.Fatalf("title %q: got %q, want %q", tc.title, got.Session.Title, tc.want)
		}
	}
}
