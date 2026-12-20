package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestDirectChangesOnSessionMachine(t *testing.T) {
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
	term := &domain.TerminalSession{WorkspaceID: c.WorkspaceID, MachineID: m.ID, Cwd: "/terminal", Status: "running"}
	if err := st.CreateTerminalSession(ctx, term); err != nil {
		t.Fatal(err)
	}
	token := testMachineToken(t, st, m.ID)
	base := ts.URL + "/api/v1/"
	for path, cwd := range map[string]string{"conversations/conv": c.CWD, "terminal-sessions/" + term.ID: term.Cwd} {
		t.Run(path, func(t *testing.T) {
			type response struct {
				resp *http.Response
				err  error
			}
			done := make(chan response, 1)
			go func() {
				resp, err := http.Get(base + path + "/changes?file=a%20b&cwd=/other&machineId=other")
				done <- response{resp, err}
			}()
			resp, result := doJSON(t, http.MethodGet, base+"agentd/machine-jobs/remote?wait=3", nil, token)
			raw, err := json.Marshal(result["items"])
			if err != nil {
				t.Fatal(err)
			}
			var jobs []domain.MachineJob
			if err := json.Unmarshal(raw, &jobs); err != nil || resp.StatusCode != http.StatusOK {
				t.Fatalf("claim %d: %v %v", resp.StatusCode, result, err)
			}
			if len(jobs) != 1 || jobs[0].Kind != domain.MachineJobDirectChanges {
				t.Fatalf("jobs %+v", jobs)
			}
			var payload domain.DirectChangesRequest
			if err := json.Unmarshal(jobs[0].Payload, &payload); err != nil || payload.CWD != cwd || payload.File != "a b" {
				t.Fatalf("payload %+v: %v", payload, err)
			}
			id := jobs[0].ID
			if resp, result := doJSON(t, http.MethodPost, base+"agentd/machine-jobs/remote/"+id, MachineJobResult{Status: "done", Result: json.RawMessage(`{"repository":true,"files":[]}`)}, token); resp.StatusCode != http.StatusOK {
				t.Fatalf("finish: %v", result)
			}
			got := <-done
			if got.err != nil {
				t.Fatal(got.err)
			}
			defer got.resp.Body.Close()
			var body struct{ Repository bool }
			if err := json.NewDecoder(got.resp.Body).Decode(&body); err != nil || !body.Repository || got.resp.Header.Get("Cache-Control") != "no-store" {
				t.Fatalf("reply %+v, %v", body, err)
			}
			if job, err := st.GetMachineJob(ctx, id); err != nil || job != nil {
				t.Fatalf("unexpected stored patch %+v %v", job, err)
			}
		})
	}
}

func TestDirectChangesReplyOnce(t *testing.T) {
	var q changeRequests
	job := domain.MachineJob{ID: "a", MachineID: "m"}
	q.add(job)
	if q.finish("a", "m", MachineJobResult{}) || len(q.claim("other")) != 0 || len(q.claim("m")) != 1 || len(q.claim("m")) != 0 {
		t.Fatal("incorrect machine or duplicate delivery")
	}
	if q.finish("a", "other", MachineJobResult{}) || !q.finish("a", "m", MachineJobResult{}) || q.finish("a", "m", MachineJobResult{}) {
		t.Fatal("incorrect or duplicate result")
	}
	q.add(job)
	q.claim("m")
	q.remove("a")
	if q.finish("a", "m", MachineJobResult{}) {
		t.Fatal("late reply accepted")
	}
}
