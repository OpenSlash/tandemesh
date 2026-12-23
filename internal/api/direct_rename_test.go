package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestRenameDirectItems(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx := t.Context()
	if err := st.CreateConversation(ctx, &domain.Conversation{ID: "conv", WorkspaceID: "ws_default", Title: "Codex chat"}); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateTerminalSession(ctx, &domain.TerminalSession{ID: "term", WorkspaceID: "ws_default", Status: "running"}); err != nil {
		t.Fatal(err)
	}
	conversation, terminal := "conversations/conv", "terminal-sessions/term"
	for _, tt := range []struct {
		name, path, field string
		body              map[string]any
		status            int
		want              string
	}{
		{name: "conversation", path: conversation, field: "title", body: map[string]any{"title": "  Fix \n login "}, status: http.StatusOK, want: "Fix login"},
		{name: "conversation needs a title", path: conversation, field: "title", body: map[string]any{"title": " "}, status: http.StatusBadRequest, want: "Fix login"},
		{name: "terminal", path: terminal, field: "name", body: map[string]any{"name": "Dev server"}, status: http.StatusOK, want: "Dev server"},
		{name: "longest name", path: terminal, field: "name", body: map[string]any{"name": strings.Repeat("\u00e9", 80)}, status: http.StatusOK, want: strings.Repeat("\u00e9", 80)},
		{name: "too long", path: terminal, field: "name", body: map[string]any{"name": strings.Repeat("a", 81)}, status: http.StatusBadRequest, want: strings.Repeat("\u00e9", 80)},
		{name: "missing name does not clear", path: terminal, field: "name", body: map[string]any{}, status: http.StatusBadRequest, want: strings.Repeat("\u00e9", 80)},
		{name: "empty name clears", path: terminal, field: "name", body: map[string]any{"name": ""}, status: http.StatusOK, want: ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if resp, body := doJSON(t, http.MethodPatch, ts.URL+"/api/v1/"+tt.path, tt.body, ""); resp.StatusCode != tt.status {
				t.Fatalf("status %d: %v", resp.StatusCode, body)
			}
			_, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/"+tt.path, nil, "")
			if inner, ok := body["conversation"].(map[string]any); ok {
				body = inner
			}
			if got, _ := body[tt.field].(string); got != tt.want {
				t.Fatalf("%s = %q, want %q", tt.field, got, tt.want)
			}
		})
	}
	for _, path := range []string{"conversations/none", "terminal-sessions/none"} {
		if resp, _ := doJSON(t, http.MethodPatch, ts.URL+"/api/v1/"+path, map[string]any{"title": "x", "name": "x"}, ""); resp.StatusCode != http.StatusNotFound {
			t.Fatalf("%s: status %d", path, resp.StatusCode)
		}
	}
}

func TestReopenedTerminalKeepsItsName(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	if err := st.UpsertMachine(t.Context(), &domain.Machine{ID: "m", Name: "m", Status: "online"}); err != nil {
		t.Fatal(err)
	}
	made := postJSON[domain.TerminalSession](t, ts.URL+"/api/v1/terminal-sessions", map[string]any{"machineId": "m", "name": "Dev server"})
	if got := getAt[domain.TerminalSession](t, ts.URL+"/api/v1/terminal-sessions/"+made.ID); got.Name != "Dev server" {
		t.Fatalf("name = %q", got.Name)
	}
}
