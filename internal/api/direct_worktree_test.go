package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestDirectWorktreeBinding(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx := t.Context()
	m := &domain.Machine{ID: "m", Name: "remote", Status: "online", RuntimeDetails: []domain.RuntimeStatus{{ID: "mock", Status: domain.RuntimeReady}}}
	if err := st.UpsertMachine(ctx, m); err != nil {
		t.Fatal(err)
	}
	endpoint := ts.URL + "/api/v1/conversations/worktree"
	for _, body := range []string{`{"runtimeId":"mock","machineId":"m"}`, `{"runtimeId":"mock","machineId":"m","cwd":"/src","backendSessionId":"history"}`} {
		resp, err := http.Post(endpoint, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 400 {
			t.Fatalf("invalid source: %d", resp.StatusCode)
		}
	}
	claim := func(kind string) *domain.MachineJob {
		t.Helper()
		for deadline := time.Now().Add(4 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
			jobs, err := st.ClaimMachineJobs(ctx, m.ID, 5)
			if err != nil {
				t.Fatal(err)
			}
			if len(jobs) == 0 {
				continue
			}
			if len(jobs) != 1 || jobs[0].Kind != kind {
				t.Fatalf("unexpected jobs: %+v", jobs)
			}
			return jobs[0]
		}
		t.Fatalf("no %s job", kind)
		return nil
	}
	for _, out := range []string{`{}`, `{"cwd":"/src"}`, `{"cwd":"/isolated"}`} {
		status := make(chan int, 1)
		go func() {
			resp, err := http.Post(endpoint, "application/json", strings.NewReader(`{"workspaceId":"ws_default","machineId":"m","runtimeId":"mock","cwd":"/src"}`))
			if err != nil {
				status <- 0
				return
			}
			resp.Body.Close()
			status <- resp.StatusCode
		}()
		prepare := claim(domain.MachineJobDirectWorktree)
		var req domain.DirectWorktreeRequest
		if err := json.Unmarshal(prepare.Payload, &req); err != nil || req.CWD != "/src" || req.Deadline.IsZero() {
			t.Fatalf("request: %+v %v", req, err)
		}
		if err := st.FinishMachineJob(ctx, prepare.ID, m.ID, "done", json.RawMessage(out), ""); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out, "isolated") {
			start := claim(domain.MachineJobLiveStart)
			var launch domain.LiveStart
			if err := json.Unmarshal(start.Payload, &launch); err != nil || launch.CWD != "/isolated" {
				t.Fatalf("launch: %+v %v", launch, err)
			}
			saved, err := st.GetConversation(ctx, launch.ConversationID)
			if err != nil || saved == nil || conversationStart(saved).CWD != "/isolated" {
				t.Fatalf("resume: %+v %v", saved, err)
			}
			if err := st.FinishMachineJob(ctx, start.ID, m.ID, "failed", nil, "test stop"); err != nil {
				t.Fatal(err)
			}
		}
		select {
		case code := <-status:
			if code != http.StatusBadGateway {
				t.Fatalf("got %d", code)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("no startup response")
		}
	}
}
