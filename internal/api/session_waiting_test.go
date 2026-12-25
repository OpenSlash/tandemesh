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
