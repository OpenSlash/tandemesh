package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

type leasesReply struct {
	Items []struct {
		ID     string `json:"id"`
		Shell  string `json:"shell"`
		Cwd    string `json:"cwd"`
		Starts *int   `json:"starts"`
		Run    string `json:"run"`
	} `json:"items"`
}

func TestReopenedTerminalKeepsItsOutputAndResumesItsAgent(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	if err := st.UpsertMachine(t.Context(), &domain.Machine{ID: "mch_term", Name: "host", Status: "online", Concurrency: 1}); err != nil {
		t.Fatal(err)
	}
	mtk := testMachineToken(t, st, "mch_term")
	const id = "01a2ac46-6c7e-7941-86fc-0f04bf3d37af"
	for name, tc := range map[string]struct {
		shell     string
		cli       any
		run, want string // typed at the prompt, and the command started
		cwd       string
	}{
		"plain shell":           {cwd: "/work"},
		"codex in a shell":      {cli: domain.TerminalCLI{Agent: "codex", SessionID: id, Cwd: "/work/api"}, run: "codex resume " + id, cwd: "/work/api"},
		"claude in a shell":     {cli: domain.TerminalCLI{Agent: "claude", SessionID: id, Cwd: "/work/api"}, run: "claude --resume " + id, cwd: "/work/api"},
		"unknown conversation":  {cli: domain.TerminalCLI{Agent: "codex", Pick: true}, run: "codex resume", cwd: "/work"},
		"nothing said yet":      {cli: domain.TerminalCLI{Agent: "claude"}, run: "claude", cwd: "/work"},
		"a CLI with options":    {shell: "/opt/bin/codex --yolo", cli: domain.TerminalCLI{Agent: "codex", SessionID: id}, want: "codex resume " + id, cwd: "/work"},
		"another program":       {shell: "npm run dev", cwd: "/work"},
		"a chosen shell":        {shell: "/bin/zsh", want: "/bin/zsh", cwd: "/work"},
		"a terminal of the CLI": {shell: "codex", cli: domain.TerminalCLI{Agent: "codex", SessionID: id}, want: "codex resume " + id, cwd: "/work"},
	} {
		t.Run(name, func(t *testing.T) {
			term := postJSON[domain.TerminalSession](t, ts.URL+"/api/v1/terminal-sessions", map[string]any{"machineId": "mch_term", "cwd": "/work", "shell": tc.shell})
			agentd := ts.URL + "/api/v1/agentd/terminals/" + term.ID
			leased := func() leasesReply {
				return machineDo[leasesReply](t, http.MethodGet, ts.URL+"/api/v1/agentd/terminals?machineId=mch_term", mtk, nil)
			}
			if first := leased(); len(first.Items) != 1 || first.Items[0].Run != "" || first.Items[0].Starts == nil || *first.Items[0].Starts != 0 {
				t.Fatalf("first lease = %+v", first)
			}
			machineDo[map[string]string](t, http.MethodPost, agentd+"/state?starts=0", mtk, map[string]any{"status": "running"})
			machineDo[map[string]string](t, http.MethodPost, agentd+"/cli?starts=0", mtk, map[string]any{"cli": tc.cli})
			machineDo[map[string]string](t, http.MethodPost, agentd+"/output?starts=0", mtk, map[string]any{"data": "before"})
			if resp := postStatus(t, ts.URL+"/api/v1/terminal-sessions/"+term.ID+"/reopen", map[string]any{}); resp != http.StatusConflict {
				t.Fatalf("reopening a running terminal: %d", resp)
			}
			machineDo[map[string]string](t, http.MethodPost, agentd+"/state?starts=0", mtk, map[string]any{"status": "exited"})

			again := postJSON[domain.TerminalSession](t, ts.URL+"/api/v1/terminal-sessions/"+term.ID+"/reopen", map[string]any{"cols": 90, "rows": 20})
			if again.ID != term.ID || again.Status != "pending" || again.ExitCode != nil || again.Cols != 90 || again.Cwd != tc.cwd {
				t.Fatalf("reopened = %+v", again)
			}
			// What the old shell still says arrives late: it is not the new one's.
			for path, body := range map[string]any{
				"/state?starts=0":  map[string]any{"status": "exited"},
				"/output?starts=0": map[string]any{"data": "late"},
				"/output":          map[string]any{"data": "late, from an older agentd"},
				"/status?starts=0": map[string]any{"events": []any{}},
			} {
				if code := machinePost(t, agentd+path, mtk, body); code != http.StatusGone {
					t.Fatalf("%s: %d", path, code)
				}
			}
			if code := machinePost(t, agentd+"/cli?starts=0", mtk, map[string]any{"cli": nil}); code != http.StatusConflict {
				t.Fatalf("late cli: %d", code)
			}
			lease := leased()
			if len(lease.Items) != 1 || lease.Items[0].Run != tc.run || lease.Items[0].Shell != tc.want || lease.Items[0].Cwd != tc.cwd || *lease.Items[0].Starts != 1 {
				t.Fatalf("lease = %+v", lease)
			}
			out := getAt[struct {
				Events []domain.TerminalEvent `json:"events"`
			}](t, ts.URL+"/api/v1/terminal-sessions/"+term.ID+"/output?after=0")
			if len(out.Events) != 2 || out.Events[0].Data != "before" || !strings.Contains(out.Events[1].Data, "reopened") {
				t.Fatalf("output = %+v", out.Events)
			}
			machineDo[map[string]string](t, http.MethodPost, agentd+"/state?starts=1", mtk, map[string]any{"status": "running"})
		})
	}
}

func TestTerminalCLIMustBeSafeToRun(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	if err := st.UpsertMachine(t.Context(), &domain.Machine{ID: "mch_term", Name: "host", Status: "online", Concurrency: 1}); err != nil {
		t.Fatal(err)
	}
	mtk := testMachineToken(t, st, "mch_term")
	term := postJSON[domain.TerminalSession](t, ts.URL+"/api/v1/terminal-sessions", map[string]any{"machineId": "mch_term"})
	for _, cli := range []domain.TerminalCLI{{Agent: "sh"}, {Agent: "codex", SessionID: "x; rm -rf ~"}, {Agent: "claude", SessionID: "--dangerously-skip-permissions"}} {
		if code := machinePost(t, ts.URL+"/api/v1/agentd/terminals/"+term.ID+"/cli", mtk, map[string]any{"cli": cli}); code != http.StatusBadRequest {
			t.Errorf("%+v: %d", cli, code)
		}
	}
}

func machinePost(t *testing.T, url, token string, body any) int {
	t.Helper()
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, url, bytes.NewReader(raw))
	req.Header.Set(machineTokenHeader, token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

// The keyboard and the machine's socket of the shell before do not reach the
// one after.
func TestReopeningTakesBackControl(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	if err := st.UpsertMachine(t.Context(), &domain.Machine{ID: "mch_term", Name: "host", Status: "online", Concurrency: 1}); err != nil {
		t.Fatal(err)
	}
	mtk := testMachineToken(t, st, "mch_term")
	term := postJSON[domain.TerminalSession](t, ts.URL+"/api/v1/terminal-sessions", map[string]any{"machineId": "mch_term"})
	agentd := ts.URL + "/api/v1/agentd/terminals/" + term.ID
	machineDo[map[string]string](t, http.MethodPost, agentd+"/state?starts=0", mtk, map[string]any{"status": "running"})
	ws := strings.Replace(ts.URL, "http", "ws", 1)
	machine, _, err := websocket.Dial(t.Context(), ws+"/api/v1/agentd/terminals/"+term.ID+"/ws?starts=0", &websocket.DialOptions{HTTPHeader: http.Header{machineTokenHeader: {mtk}}})
	if err != nil {
		t.Fatal(err)
	}
	defer machine.CloseNow()
	viewer, _, err := websocket.Dial(t.Context(), ws+"/api/v1/terminal-sessions/"+term.ID+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer viewer.CloseNow()
	if _, _, err := viewer.Read(t.Context()); err != nil { // attached, with the keyboard
		t.Fatal(err)
	}
	machineDo[map[string]string](t, http.MethodPost, agentd+"/state?starts=0", mtk, map[string]any{"status": "exited"})
	postJSON[domain.TerminalSession](t, ts.URL+"/api/v1/terminal-sessions/"+term.ID+"/reopen", map[string]any{})

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for {
		if _, _, err := machine.Read(ctx); err != nil {
			break
		}
	}
	if ctx.Err() != nil {
		t.Fatal("the old shell's socket stayed")
	}
	if err := viewer.Write(ctx, websocket.MessageText, []byte(`{"type":"input","data":"rm -rf x"}`)); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if got, err := st.TakeTerminalInputs(ctx, term.ID); err != nil || len(got) > 0 {
		t.Fatalf("input for the new shell = %+v, %v", got, err)
	}
}

func TestReopeningTwiceStartsOnce(t *testing.T) {
	_, st := newTestServerWithStore(t)
	term := &domain.TerminalSession{WorkspaceID: "ws_default", MachineID: "m", Status: "exited"}
	if err := st.CreateTerminalSession(t.Context(), term); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := st.ReopenTerminalSession(t.Context(), term.ID, "", 80, 24, "mark"); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if err := st.AppendTerminalInput(t.Context(), term.ID, "typed"); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := st.ReopenTerminalSession(t.Context(), term.ID, "", 80, 24, "mark"); err != nil || ok {
		t.Fatal(ok, err)
	}
	in, err := st.TakeTerminalInputs(t.Context(), term.ID)
	if err != nil || len(in) != 1 {
		t.Fatalf("input = %+v, %v", in, err)
	}
	if out, err := st.TerminalOutputPage(t.Context(), term.ID, 0, 10); err != nil || len(out) != 1 {
		t.Fatalf("output = %+v, %v", out, err)
	}
}
