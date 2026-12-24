package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestIsolatedConversation(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx := t.Context()
	yes, no := true, false
	for _, m := range []*domain.Machine{
		{ID: "able", Name: "able", Status: "online", RuntimeDetails: []domain.RuntimeStatus{{ID: "codex", CLI: "codex", Status: domain.RuntimeReady, CanIsolate: &yes}}},
		{ID: "unable", Name: "unable", Status: "online", RuntimeDetails: []domain.RuntimeStatus{{ID: "codex", CLI: "codex", Status: domain.RuntimeReady, CanIsolate: &no, IsolationError: "no node"}}},
		{ID: "old", Name: "old", Status: "online", RuntimeDetails: []domain.RuntimeStatus{{ID: "codex", CLI: "codex", Status: domain.RuntimeReady}}},
	} {
		if err := st.UpsertMachine(ctx, m); err != nil {
			t.Fatal(err)
		}
	}
	post := func(body string) (int, string) {
		resp, err := http.Post(ts.URL+"/api/v1/conversations", "application/json", strings.NewReader(body))
		if err != nil {
			return 0, err.Error()
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(raw)
	}
	for name, tc := range map[string]struct {
		body string
		want int
		says string
	}{
		"no folder":       {`{"machineId":"able","runtimeId":"codex","isolated":true}`, 400, "needs a folder"},
		"history":         {`{"machineId":"able","runtimeId":"codex","isolated":true,"cwd":"/src","backendSessionId":"x"}`, 400, "history"},
		"native":          {`{"machineId":"able","runtimeId":"codex","isolated":true,"cwd":"/src","transport":"native"}`, 400, "E_TRANSPORT"},
		"cannot":          {`{"machineId":"unable","runtimeId":"codex","isolated":true,"cwd":"/src"}`, 409, "no node"},
		"does not say so": {`{"machineId":"old","runtimeId":"codex","isolated":true,"cwd":"/src"}`, 409, "does not support isolation"},
	} {
		if code, body := post(tc.body); code != tc.want || !strings.Contains(body, tc.says) {
			t.Errorf("%s: %d %s", name, code, body)
		}
	}

	type answer struct {
		code int
		body string
	}
	answers := make(chan answer, 1)
	go func() {
		code, body := post(`{"workspaceId":"ws_default","machineId":"able","runtimeId":"codex","isolated":true,"cwd":"/src"}`)
		answers <- answer{code, body}
	}()
	var job *domain.MachineJob
	for deadline := time.Now().Add(4 * time.Second); job == nil && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		jobs, err := st.ClaimMachineJobs(ctx, "able", 1)
		if err != nil {
			t.Fatal(err)
		}
		if len(jobs) > 0 {
			job = jobs[0]
		}
	}
	// A kind an older agentd refuses: it would start the agent without walls.
	if job == nil || job.Kind != domain.MachineJobLiveStartIsolated {
		t.Fatalf("job: %+v", job)
	}
	var start domain.LiveStart
	if err := json.Unmarshal(job.Payload, &start); err != nil || start.Isolation == nil || !start.Fresh || start.Transport != "acp" || start.Runtime != "codex" {
		t.Fatalf("start: %+v %v", start, err)
	}
	if err := st.FinishMachineJob(ctx, job.ID, "able", "failed", json.RawMessage(`{"cwd":"/worktree"}`), `unknown machine job kind "live-start-isolated"`); err != nil {
		t.Fatal(err)
	}
	if got := <-answers; got.code != http.StatusConflict || !strings.Contains(got.body, "E_AGENTD_OUTDATED") {
		t.Fatalf("outdated agentd: %+v", got)
	}
	saved, err := st.GetConversation(ctx, start.ConversationID)
	if err != nil || saved == nil || !saved.Isolated || saved.CWD != "/worktree" {
		t.Fatalf("saved: %+v %v", saved, err)
	}
}
