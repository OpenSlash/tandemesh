package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/store"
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

func TestTerminalProgramStatus(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx := context.Background()
	if err := st.UpsertMachine(ctx, &domain.Machine{ID: "mch_term", Name: "terminal host", Status: "online", Concurrency: 1}); err != nil {
		t.Fatal(err)
	}
	mtk := testMachineToken(t, st, "mch_term")
	term := postJSON[domain.TerminalSession](t, ts.URL+"/api/v1/terminal-sessions", map[string]any{"workspaceId": "ws_default", "machineId": "mch_term"})
	machineDo[map[string]string](t, http.MethodPost, ts.URL+"/api/v1/agentd/terminals/"+term.ID+"/state", mtk, map[string]any{"status": "running"})
	report := func(events ...map[string]any) {
		machineDo[map[string]string](t, http.MethodPost, ts.URL+"/api/v1/agentd/terminals/"+term.ID+"/status", mtk, map[string]any{"events": events})
	}
	attention := func() []domain.AttentionItem {
		return getAt[struct {
			Items []domain.AttentionItem `json:"items"`
		}](t, ts.URL+"/api/v1/attention").Items
	}
	unreadTerminalNotices := func() int {
		t.Helper()
		items, _, err := st.ListNotifications(ctx, []string{"ws_default"}, "", true, store.Page{})
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, item := range items {
			if item.Type == "terminal.blocked" || item.Type == "terminal.error" {
				if item.Link != "/conversations?terminal="+term.ID {
					t.Errorf("notice link = %q, want the terminal in Direct", item.Link)
				}
				n++
			}
		}
		return n
	}

	report(map[string]any{"report": map[string]any{"state": "blocked", "kind": "permission", "app": "claude-code", "msg": "Run the tests?"}},
		map[string]any{"report": map[string]any{"state": "bogus"}})
	items := attention()
	if len(items) != 1 || items[0].Reason != domain.AttentionTerminal || items[0].TerminalID != term.ID || items[0].Kind != "permission" {
		t.Fatalf("attention = %+v", items)
	}
	report(map[string]any{"report": map[string]any{"state": "blocked", "kind": "permission", "app": "claude-code"}})
	if n := unreadTerminalNotices(); n != 1 {
		t.Fatalf("unread terminal notices = %d, want one folded notice", n)
	}
	got := getAt[domain.TerminalSession](t, ts.URL+"/api/v1/terminal-sessions/"+term.ID)
	if len(got.ProgramStatus) != 1 || got.ProgramStatus[0].State != "blocked" {
		t.Fatalf("programStatus = %+v", got.ProgramStatus)
	}

	// A new prompt ends the program: its wait and its notice go.
	report(map[string]any{"prompt": true})
	if items := attention(); len(items) != 0 {
		t.Fatalf("attention after prompt = %+v", items)
	}
	if n := unreadTerminalNotices(); n != 0 {
		t.Fatalf("unread terminal notices after prompt = %d", n)
	}

	// done stays until someone looks.
	report(map[string]any{"report": map[string]any{"state": "done", "app": "cargo"}})
	if got := getAt[domain.TerminalSession](t, ts.URL+"/api/v1/terminal-sessions/"+term.ID); len(got.ProgramStatus) != 1 {
		t.Fatalf("done not kept: %+v", got.ProgramStatus)
	}
	postJSON[map[string]string](t, ts.URL+"/api/v1/terminal-sessions/"+term.ID+"/status/seen", nil)
	if got := getAt[domain.TerminalSession](t, ts.URL+"/api/v1/terminal-sessions/"+term.ID); len(got.ProgramStatus) != 0 {
		t.Fatalf("seen kept: %+v", got.ProgramStatus)
	}
}

func TestTerminalResizeReachesAgentd(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	if err := st.UpsertMachine(context.Background(), &domain.Machine{ID: "mch_term", Name: "terminal host", Status: "online", Concurrency: 1}); err != nil {
		t.Fatal(err)
	}
	mtk := testMachineToken(t, st, "mch_term")
	term := postJSON[domain.TerminalSession](t, ts.URL+"/api/v1/terminal-sessions", map[string]any{"workspaceId": "ws_default", "machineId": "mch_term", "cols": 120, "rows": 32})
	postJSON[map[string]int](t, ts.URL+"/api/v1/terminal-sessions/"+term.ID+"/resize", map[string]any{"cols": 98, "rows": 41})
	poll := machineDo[struct {
		Cols int `json:"cols"`
		Rows int `json:"rows"`
	}](t, http.MethodGet, ts.URL+"/api/v1/agentd/terminals/"+term.ID+"/input", mtk, nil)
	if poll.Cols != 98 || poll.Rows != 41 {
		t.Fatalf("agentd sees %dx%d, want 98x41", poll.Cols, poll.Rows)
	}

	body, _ := json.Marshal(map[string]any{"cols": 0, "rows": 41})
	resp, err := http.Post(ts.URL+"/api/v1/terminal-sessions/"+term.ID+"/resize", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("zero cols: status %d, want 400", resp.StatusCode)
	}
}
