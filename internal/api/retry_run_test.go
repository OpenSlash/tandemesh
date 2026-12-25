package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/store"
)

// runningRun creates a run that mch_a is working on.
func runningRun(t *testing.T, st *store.Store, run *domain.Run) {
	t.Helper()
	if err := st.CreateRun(t.Context(), run); err != nil {
		t.Fatal(err)
	}
	startAgain(t, st, run.ID)
}

func startAgain(t *testing.T, st *store.Store, id string) {
	t.Helper()
	ctx := t.Context()
	if _, ok, err := st.AssignRun(ctx, id, "mch_a", time.Now().Add(time.Minute)); err != nil || !ok {
		t.Fatalf("assign: %v %v", ok, err)
	}
	if ok, err := st.UpdateStatus(ctx, id, domain.RunLeased, domain.RunRunning, "", ""); err != nil || !ok {
		t.Fatalf("start: %v %v", ok, err)
	}
}

// failRun reports, as a daemon does, that the current attempt failed.
func failRun(t *testing.T, srv *Server, st *store.Store, id, code string) *domain.Run {
	t.Helper()
	run := mustRun(t, st, id)
	raw, _ := json.Marshal(map[string]any{"status": "failed", "code": code, "message": "it failed"})
	srv.handleDaemonMessage(t.Context(), "mch_a", hub.Message{Type: "run.finished", RunID: id, Fence: run.Fence, Payload: raw})
	return mustRun(t, st, id)
}

func mustRun(t *testing.T, st *store.Store, id string) *domain.Run {
	t.Helper()
	run, err := st.GetRun(t.Context(), id)
	if err != nil || run == nil {
		t.Fatalf("run %s = %v, %v", id, run, err)
	}
	return run
}

func TestModelFailureIsTriedAgainLater(t *testing.T) {
	srv, st, chat, _ := attentionServer(t)
	runningRun(t, st, &domain.Run{ID: "run_1", CreatedBy: "alice"})
	if err := st.SetRunBackendSession(t.Context(), "run_1", "sess_1"); err != nil {
		t.Fatal(err)
	}
	for i, delay := range modelRetryDelays {
		before := time.Now()
		code := []string{domain.CodeAgentError, domain.CodeModelRateLimit, domain.CodeModelUnavailable}[i%3]
		run := failRun(t, srv, st, "run_1", code)
		if run.Status != domain.RunQueued || run.Retries != i+1 || run.RetryAt == nil {
			t.Fatalf("after failure %d = %s retries=%d at=%v", i+1, run.Status, run.Retries, run.RetryAt)
		}
		if wait := run.RetryAt.Sub(before); wait < delay-time.Second || wait > delay+5*time.Second {
			t.Fatalf("failure %d waits %s, want %s", i+1, wait, delay)
		}
		if run.AffinityMachineID != "mch_a" || run.AffinityUntil == nil || !run.AffinityUntil.After(*run.RetryAt) {
			t.Fatalf("session is not kept for its machine: %q until %v", run.AffinityMachineID, run.AffinityUntil)
		}
		startAgain(t, st, "run_1")
	}
	if chat.calls != 0 {
		t.Fatalf("people were told %d times while the run was still tried again", chat.calls)
	}
	if run := failRun(t, srv, st, "run_1", domain.CodeAgentError); run.Status != domain.RunFailed || run.ErrorCode != domain.CodeAgentError {
		t.Fatalf("after the last retry = %s %s", run.Status, run.ErrorCode)
	}
	if chat.calls != 1 {
		t.Fatalf("people were told %d times, want once", chat.calls)
	}
}

func TestFailuresThatAreNotTriedAgain(t *testing.T) {
	for name, tc := range map[string]struct{ role, code string }{
		"login":        {"", domain.CodeModelAuth},
		"quota":        {"", domain.CodeModelQuota},
		"too long":     {"", domain.CodeModelContext},
		"no model":     {"", domain.CodeModelNotFound},
		"no workspace": {"", "E_WORKSPACE"},
		"chat":         {"chat", domain.CodeAgentError},
	} {
		t.Run(name, func(t *testing.T) {
			srv, st, _, _ := attentionServer(t)
			runningRun(t, st, &domain.Run{ID: "run_1", Role: tc.role})
			if run := failRun(t, srv, st, "run_1", tc.code); run.Status != domain.RunFailed || run.ErrorCode != tc.code {
				t.Fatalf("run = %s %s", run.Status, run.ErrorCode)
			}
		})
	}
}

// Retries after a model failure must not use up what a lost machine is allowed.
func TestModelRetriesLeaveMachineAttempts(t *testing.T) {
	srv, st, _, _ := attentionServer(t)
	runningRun(t, st, &domain.Run{ID: "run_1"})
	for range 3 {
		failRun(t, srv, st, "run_1", domain.CodeAgentError)
		startAgain(t, st, "run_1")
	}
	q, err := st.ReconcileMachine(t.Context(), "mch_a", store.RequeuePolicy{Now: time.Now(), MaxAttempts: 3})
	if err != nil || len(q) != 1 || q[0].Failed {
		t.Fatalf("requeued = %+v, %v", q, err)
	}
}

func TestRetryNowAndCancelWhileWaiting(t *testing.T) {
	srv, st, _, _ := attentionServer(t)
	for _, id := range []string{"run_now", "run_stop"} {
		runningRun(t, st, &domain.Run{ID: id})
		failRun(t, srv, st, id, domain.CodeAgentError)
	}
	ts := httptest.NewServer(srv.Router())
	defer ts.Close()
	post := func(path string) (int, domain.Run) {
		resp, err := http.Post(ts.URL+path, "application/json", strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var run domain.Run
		_ = json.NewDecoder(resp.Body).Decode(&run)
		return resp.StatusCode, run
	}
	if code, run := post("/api/v1/runs/run_now/retry"); code != http.StatusOK || run.ID != "run_now" {
		t.Fatalf("retry now = %d %s", code, run.ID)
	}
	if run := mustRun(t, st, "run_now"); run.RetryAt != nil || run.Status != domain.RunQueued {
		t.Fatalf("run_now = %s, waits until %v", run.Status, run.RetryAt)
	}
	if code, _ := post("/api/v1/runs/run_stop/cancel"); code != http.StatusOK {
		t.Fatalf("cancel = %d", code)
	}
	if run := mustRun(t, st, "run_stop"); run.Status != domain.RunCancelled || run.RetryAt != nil {
		t.Fatalf("run_stop = %s, waits until %v", run.Status, run.RetryAt)
	}
}

// The comment on the source task says how the run ended.
func TestSocketFinishWritesTheOutcomeBack(t *testing.T) {
	srv, st, _, automation := deployFixture(t)
	runningRun(t, st, &domain.Run{ID: "run_1", WorkspaceID: "ws_default", AutomationID: automation.ID,
		Work: domain.WorkRef{Provider: "github", Instance: "acme/site", Type: domain.WorkPullRequest, ID: "1"}})
	failRun(t, srv, st, "run_1", domain.CodeModelQuota)
	due, err := st.DueWritebacks(t.Context(), time.Now().Add(time.Minute), 10)
	if err != nil || len(due) != 1 || !strings.Contains(due[0].Markdown, "❌") || !strings.Contains(due[0].Markdown, domain.CodeModelQuota) {
		t.Fatalf("writebacks = %+v, %v", due, err)
	}
}
