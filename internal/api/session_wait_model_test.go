package api

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestSessionSaysItsMachineIsOffline(t *testing.T) {
	f := newGuestFixture(t, "desk")
	ctx, now := t.Context(), time.Now().UTC()
	if err := f.st.UpsertMachine(ctx, &domain.Machine{ID: "mch_air", Name: "Air", Status: "offline", Agents: []string{"codex"}, LastSeen: now.Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if err := f.st.UpsertAgent(ctx, &domain.Agent{ID: "ag_air", WorkspaceID: "ws_default", Name: "Dev", Backend: "codex", MachineID: "mch_air", SessionMode: "off", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	sess, err := f.st.CreateAgentSession(ctx, &domain.AgentSession{WorkspaceID: "ws_default", AgentID: "ag_air", Mode: "chat", Title: "Hi"})
	if err != nil {
		t.Fatal(err)
	}
	const want = `"waitingFor":{"reason":"offline","machine":"Air","runtime":"codex"}`
	// Known before the first message, and while it waits.
	if code, body := f.do("desk", "GET", "/api/v1/sessions/"+sess.ID, nil); code != http.StatusOK || !strings.Contains(body, want) {
		t.Fatalf("before a message: %d %s", code, body)
	}
	if code, body := f.do("desk", "POST", "/api/v1/sessions/"+sess.ID+"/runs", map[string]any{"prompt": "hi"}); code != http.StatusCreated {
		t.Fatalf("send: %d %s", code, body)
	}
	if code, body := f.do("desk", "GET", "/api/v1/sessions/"+sess.ID, nil); code != http.StatusOK || !strings.Contains(body, want) || !strings.Contains(body, `"lastRunStatus":"queued"`) {
		t.Fatalf("while it waits: %d %s", code, body)
	}
}

func TestSessionChangesItsModel(t *testing.T) {
	f := newGuestFixture(t, "desk")
	sess, err := f.st.CreateAgentSession(t.Context(), &domain.AgentSession{WorkspaceID: "ws_default", AgentID: "ag_dev", Mode: "chat", Title: "Hi"})
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/sessions/" + sess.ID
	if code, body := f.do("desk", "PATCH", path, map[string]any{"model": "large"}); code != http.StatusOK || !strings.Contains(body, `"model":"large"`) || !strings.Contains(body, `"title":"Hi"`) {
		t.Fatalf("model: %d %s", code, body)
	}
	if code, body := f.do("desk", "PATCH", path, map[string]any{"title": "Other"}); code != http.StatusOK || !strings.Contains(body, `"model":"large"`) || !strings.Contains(body, `"title":"Other"`) {
		t.Fatalf("title: %d %s", code, body)
	}
	if code, _ := f.do("desk", "PATCH", path, map[string]any{}); code != http.StatusBadRequest {
		t.Fatalf("nothing to change: %d", code)
	}
}

func TestAssistantModelBelongsToItsBackend(t *testing.T) {
	f := newGuestFixture(t, "desk")
	for _, step := range []struct {
		body map[string]any
		want string
	}{
		{map[string]any{"backend": "codex", "model": "large"}, "large"},
		{map[string]any{"backend": "codex"}, "large"},
		{map[string]any{"backend": "claude"}, ""},
		{map[string]any{"backend": "claude", "model": "other"}, "other"},
		{map[string]any{"backend": "claude", "model": ""}, ""},
	} {
		if code, body := f.do("desk", "PUT", "/api/v1/assistant", step.body); code >= 300 {
			t.Fatalf("%v: %d %s", step.body, code, body)
		}
		_, body := f.do("desk", "GET", "/api/v1/assistant", nil)
		if got := strings.Contains(body, `"model":"`+step.want+`"`); !got {
			t.Fatalf("%v: %s", step.body, body)
		}
	}
}
