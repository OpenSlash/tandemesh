package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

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
			machineDo[map[string]string](t, http.MethodPost, agentd+"/state", mtk, map[string]any{"status": "running", "starts": 0})
			machineDo[map[string]string](t, http.MethodPost, agentd+"/cli", mtk, map[string]any{"cli": tc.cli})
			machineDo[map[string]string](t, http.MethodPost, agentd+"/output", mtk, map[string]any{"data": "before"})
			if resp := postStatus(t, ts.URL+"/api/v1/terminal-sessions/"+term.ID+"/reopen", map[string]any{}); resp != http.StatusConflict {
				t.Fatalf("reopening a running terminal: %d", resp)
			}
			machineDo[map[string]string](t, http.MethodPost, agentd+"/state", mtk, map[string]any{"status": "exited", "starts": 0})

			again := postJSON[domain.TerminalSession](t, ts.URL+"/api/v1/terminal-sessions/"+term.ID+"/reopen", map[string]any{"cols": 90, "rows": 20})
			if again.ID != term.ID || again.Status != "pending" || again.ExitCode != nil || again.Cols != 90 || again.Cwd != tc.cwd {
				t.Fatalf("reopened = %+v", again)
			}
			// The old shell's end arrives late: it is not the new one's.
			machineDo[map[string]string](t, http.MethodPost, agentd+"/state", mtk, map[string]any{"status": "exited", "starts": 0})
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
			machineDo[map[string]string](t, http.MethodPost, agentd+"/state", mtk, map[string]any{"status": "running", "starts": 1})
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
		raw, _ := json.Marshal(map[string]any{"cli": cli})
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/agentd/terminals/"+term.ID+"/cli", bytes.NewReader(raw))
		req.Header.Set(machineTokenHeader, mtk)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%+v: %d", cli, resp.StatusCode)
		}
	}
}
