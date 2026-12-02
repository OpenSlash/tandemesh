package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestTerminalSessionLifecycle(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	if err := st.UpsertMachine(context.Background(), &domain.Machine{
		ID: "mch_term", Name: "terminal host", Status: "online", Concurrency: 1,
	}); err != nil {
		t.Fatal(err)
	}
	mtk := testMachineToken(t, st, "mch_term")
	sess := postJSON[domain.AgentSession](t, ts.URL+"/api/v1/sessions", map[string]any{
		"workspaceId": "ws_default", "mode": "terminal", "agentId": "claude",
	})
	term := postJSON[domain.TerminalSession](t, ts.URL+"/api/v1/terminal-sessions", map[string]any{
		"workspaceId": "ws_default", "agentSessionId": sess.ID,
	})
	if term.ID == "" || term.Status != "pending" || term.MachineID != "mch_term" {
		t.Fatalf("terminal = %+v", term)
	}
	got := getAt[struct {
		Terminal domain.TerminalSession `json:"terminal"`
		Events   []domain.TerminalEvent `json:"events"`
	}](t, ts.URL+"/api/v1/terminal-sessions/"+term.ID+"/output?after=0")
	if got.Terminal.ID != term.ID || len(got.Events) != 0 {
		t.Fatalf("empty output = %+v", got)
	}
	machineDo[map[string]string](t, http.MethodPost, ts.URL+"/api/v1/agentd/terminals/"+term.ID+"/state", mtk, map[string]any{"status": "running"})
	postJSON[map[string]string](t, ts.URL+"/api/v1/terminal-sessions/"+term.ID+"/input", map[string]any{"data": "echo hi\r"})
	inputs := machineDo[struct {
		Inputs []domain.TerminalInput `json:"inputs"`
	}](t, http.MethodGet, ts.URL+"/api/v1/agentd/terminals/"+term.ID+"/input", mtk, nil)
	if len(inputs.Inputs) != 1 || inputs.Inputs[0].Data != "echo hi\r" {
		t.Fatalf("inputs = %+v", inputs.Inputs)
	}
	machineDo[map[string]string](t, http.MethodPost, ts.URL+"/api/v1/agentd/terminals/"+term.ID+"/output", mtk, map[string]any{"data": "hi\n"})
	got = getAt[struct {
		Terminal domain.TerminalSession `json:"terminal"`
		Events   []domain.TerminalEvent `json:"events"`
	}](t, ts.URL+"/api/v1/terminal-sessions/"+term.ID+"/output?after=0")
	if len(got.Events) != 1 || got.Events[0].Data != "hi\n" {
		t.Fatalf("events = %+v", got.Events)
	}
	machineDo[map[string]string](t, http.MethodPost, ts.URL+"/api/v1/agentd/terminals/"+term.ID+"/state", mtk, map[string]any{"status": "exited", "exitCode": 0})
	final := getAt[domain.TerminalSession](t, ts.URL+"/api/v1/terminal-sessions/"+term.ID)
	if final.Status != "exited" || final.ExitCode == nil || *final.ExitCode != 0 {
		t.Fatalf("final = %+v", final)
	}
}

func TestTerminalResumeCommand(t *testing.T) {
	cases := []struct {
		sess domain.AgentSession
		want string
	}{
		{domain.AgentSession{Backend: "claude", BackendSessionID: "abc"}, "claude --resume abc"},
		{domain.AgentSession{Backend: "codex", BackendSessionID: "xyz"}, "codex resume xyz"},
		{domain.AgentSession{Backend: "claude"}, "claude"},
		{domain.AgentSession{}, ""},
	}
	for _, tc := range cases {
		if got := terminalResumeCommand(&tc.sess); got != tc.want {
			t.Fatalf("terminalResumeCommand(%+v) = %q, want %q", tc.sess, got, tc.want)
		}
	}
}

func TestTerminalOpensInLatestRunDirectory(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	if err := st.UpsertMachine(context.Background(), &domain.Machine{
		ID: "mch_cwd", Name: "cwd host", Status: "online", Concurrency: 1,
	}); err != nil {
		t.Fatal(err)
	}
	sess := postJSON[domain.AgentSession](t, ts.URL+"/api/v1/sessions", map[string]any{
		"workspaceId": "ws_default", "mode": "chat", "agentId": "claude",
	})
	run := postJSON[domain.Run](t, ts.URL+"/api/v1/sessions/"+sess.ID+"/runs", map[string]any{"prompt": "look around"})
	dir := t.TempDir()
	if err := st.MarkWorktreeReady(context.Background(), run.ID, dir, ""); err != nil {
		t.Fatal(err)
	}
	term := postJSON[domain.TerminalSession](t, ts.URL+"/api/v1/terminal-sessions", map[string]any{
		"workspaceId": "ws_default", "agentSessionId": sess.ID,
	})
	if term.Cwd != dir {
		t.Fatalf("cwd = %q, want %q", term.Cwd, dir)
	}
}

func TestSessionTerminalOpensOnTheMachineThatRanIt(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx := context.Background()
	for _, id := range []string{"mch_a", "mch_b"} {
		if err := st.UpsertMachine(ctx, &domain.Machine{ID: id, Name: id, Status: "online", Concurrency: 1}); err != nil {
			t.Fatal(err)
		}
	}
	sess := postJSON[domain.AgentSession](t, ts.URL+"/api/v1/sessions", map[string]any{
		"workspaceId": "ws_default", "mode": "chat", "agentId": "claude",
	})
	run := postJSON[domain.Run](t, ts.URL+"/api/v1/sessions/"+sess.ID+"/runs", map[string]any{"prompt": "look around"})
	if _, ok, err := st.AssignRun(ctx, run.ID, "mch_b", time.Now().Add(time.Minute)); err != nil || !ok {
		t.Fatalf("assign = %v %v", ok, err)
	}
	term := postJSON[domain.TerminalSession](t, ts.URL+"/api/v1/terminal-sessions", map[string]any{
		"workspaceId": "ws_default", "agentSessionId": sess.ID,
	})
	if term.MachineID != "mch_b" {
		t.Fatalf("terminal on %q, want the session's machine", term.MachineID)
	}
}

func TestMachineOwnerCanRefuseTerminals(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	if err := st.UpsertMachine(context.Background(), &domain.Machine{
		ID: "mch_locked", Name: "locked", Status: "online", Concurrency: 1, Labels: []string{TerminalOffLabel},
	}); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{"workspaceId": "ws_default", "machineId": "mch_locked"})
	resp, err := http.Post(ts.URL+"/api/v1/terminal-sessions", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("terminal on a refusing machine = %d", resp.StatusCode)
	}
}
