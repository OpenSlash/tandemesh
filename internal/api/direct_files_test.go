package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestConversationFilesAskTheSessionMachine(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx := t.Context()
	m := &domain.Machine{ID: "remote", Name: "remote", Status: "online"}
	if err := st.UpsertMachine(ctx, m); err != nil {
		t.Fatal(err)
	}
	c := &domain.Conversation{ID: "conv", WorkspaceID: "ws_default", MachineID: m.ID, CWD: "/session"}
	if err := st.CreateConversation(ctx, c); err != nil {
		t.Fatal(err)
	}
	term := &domain.TerminalSession{ID: "term", WorkspaceID: "ws_default", MachineID: m.ID, Cwd: "/shell", Status: "running"}
	if err := st.CreateTerminalSession(ctx, term); err != nil {
		t.Fatal(err)
	}
	token := testMachineToken(t, st, m.ID)
	base := ts.URL + "/api/v1/"
	// Larger than a stored job's result may be: previews are not stored.
	preview := json.RawMessage(`{"path":"src","text":"` + strings.Repeat("a", 3<<20) + `"}`)
	for _, tt := range []struct {
		name, url, cwd, path string
		read                 bool
	}{
		{name: "folder", url: "conversations/conv/files?path=src", cwd: c.CWD, path: "src"},
		{name: "file", url: "conversations/conv/files/content?path=src%2Fmain.go", cwd: c.CWD, path: "src/main.go", read: true},
		{name: "terminal folder", url: "terminal-sessions/term/files?path=src", cwd: term.Cwd, path: "src"},
		{name: "terminal file", url: "terminal-sessions/term/files/content?path=src%2Fmain.go", cwd: term.Cwd, path: "src/main.go", read: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			done := make(chan *http.Response, 1)
			go func() {
				resp, err := http.Get(base + tt.url)
				if err != nil {
					t.Error(err)
				}
				done <- resp
			}()
			resp, result := doJSON(t, http.MethodGet, base+"agentd/machine-jobs/remote?wait=3", nil, token)
			raw, err := json.Marshal(result["items"])
			if err != nil {
				t.Fatal(err)
			}
			var jobs []domain.MachineJob
			if err := json.Unmarshal(raw, &jobs); err != nil || resp.StatusCode != http.StatusOK || len(jobs) != 1 || jobs[0].Kind != domain.MachineJobDirectFiles {
				t.Fatalf("claim %d: %v %v", resp.StatusCode, result, err)
			}
			var payload domain.DirectFilesRequest
			if err := json.Unmarshal(jobs[0].Payload, &payload); err != nil || payload != (domain.DirectFilesRequest{CWD: tt.cwd, Path: tt.path, Read: tt.read}) {
				t.Fatalf("payload %+v: %v", payload, err)
			}
			if resp, result := doJSON(t, http.MethodPost, base+"agentd/machine-jobs/remote/"+jobs[0].ID, MachineJobResult{Status: "done", Result: preview}, token); resp.StatusCode != http.StatusOK {
				t.Fatalf("finish: %v", result)
			}
			got := <-done
			if got == nil {
				t.FailNow()
			}
			defer got.Body.Close()
			var body struct{ Path string }
			if err := json.NewDecoder(got.Body).Decode(&body); err != nil || body.Path != "src" || got.Header.Get("Cache-Control") != "no-store" {
				t.Fatalf("reply %+v, %v", body, err)
			}
			if job, err := st.GetMachineJob(ctx, jobs[0].ID); err != nil || job != nil {
				t.Fatalf("stored file request %+v %v", job, err)
			}
		})
	}
}

func TestConversationFilesNeedAFolder(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx := t.Context()
	if err := st.UpsertMachine(ctx, &domain.Machine{ID: "remote", Name: "remote", Status: "online"}); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateConversation(ctx, &domain.Conversation{ID: "conv", WorkspaceID: "ws_default", MachineID: "remote"}); err != nil {
		t.Fatal(err)
	}
	resp, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/conversations/conv/files", nil, "")
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("status %d: %v", resp.StatusCode, body)
	}
}

func TestTerminalFilesRespectTheTerminalSwitch(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx := t.Context()
	if err := st.UpsertMachine(ctx, &domain.Machine{ID: "remote", Name: "remote", Status: "online", Labels: []string{TerminalOffLabel}}); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateTerminalSession(ctx, &domain.TerminalSession{ID: "term", WorkspaceID: "ws_default", MachineID: "remote", Cwd: "/shell", Status: "running"}); err != nil {
		t.Fatal(err)
	}
	resp, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/terminal-sessions/term/files", nil, "")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status %d: %v", resp.StatusCode, body)
	}
}
