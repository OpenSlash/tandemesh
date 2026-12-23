package scheduler

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/store"
)

func resumeStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "resume.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	return st
}

func machine(t *testing.T, st *store.Store, id, status string, seen time.Time) {
	t.Helper()
	if err := st.UpsertMachine(context.Background(), &domain.Machine{ID: id, Name: id, Status: status, Concurrency: 2, LastSeen: seen}); err != nil {
		t.Fatal(err)
	}
}

// runOn creates a run that mch_a holds and whose agent session is known.
func runOn(t *testing.T, st *store.Store, id string) {
	t.Helper()
	ctx := context.Background()
	if err := st.CreateRun(ctx, &domain.Run{ID: id, AgentID: "claude"}); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := st.AssignRun(ctx, id, "mch_a", time.Now().Add(-time.Second)); err != nil || !ok {
		t.Fatalf("assign: %v %v", ok, err)
	}
	if err := st.SetRunBackendSession(ctx, id, "sess_1"); err != nil {
		t.Fatal(err)
	}
}

func getRun(t *testing.T, st *store.Store, id string) *domain.Run {
	t.Helper()
	r, err := st.GetRun(context.Background(), id)
	if err != nil || r == nil {
		t.Fatalf("get run: %v", err)
	}
	return r
}

// A run lost without notice waits for its machine for the grace period,
// then starts fresh on another.
func TestLostRunWaitsForItsMachineThenStartsFresh(t *testing.T) {
	ctx := context.Background()
	st := resumeStore(t)
	machine(t, st, "mch_a", "offline", time.Now()) // gone without notice
	machine(t, st, "mch_b", "online", time.Now())
	runOn(t, st, "run_1")

	s := New(st, nil, time.Minute, 3, slog.New(slog.NewTextHandler(io.Discard, nil)))
	s.SetResumeGrace(300 * time.Millisecond)
	s.Tick(ctx)
	r := getRun(t, st, "run_1")
	if r.Status != domain.RunQueued || r.AffinityMachineID != "mch_a" || r.AffinityUntil == nil || r.Attempt != 1 {
		t.Fatalf("after loss: %s on %q affinity=%q until=%v attempt=%d", r.Status, r.MachineID, r.AffinityMachineID, r.AffinityUntil, r.Attempt)
	}
	s.Tick(ctx)
	if r := getRun(t, st, "run_1"); r.Status != domain.RunQueued {
		t.Fatalf("leased to %s during the grace period", r.MachineID)
	}

	time.Sleep(400 * time.Millisecond)
	s.Tick(ctx)
	r = getRun(t, st, "run_1")
	if r.Status != domain.RunLeased || r.MachineID != "mch_b" || r.BackendSessionID != "" {
		t.Fatalf("after grace: %s on %q session=%q", r.Status, r.MachineID, r.BackendSessionID)
	}
	if got := ResumeOf(ctx, st, r, "mch_b"); got.Resume {
		t.Fatalf("fresh attempt marked as resume: %+v", got)
	}
	evs, _ := st.ListEvents(ctx, "run_1", 0)
	skipped := false
	for _, ev := range evs {
		if ev.Type == domain.EventRunResumeSkipped && ev.Payload["reason"] == "machine_unavailable" {
			skipped = true
		}
	}
	if !skipped {
		t.Fatalf("no resume_skipped event: %+v", evs)
	}
}

// A run its agentd stopped on purpose waits for that machine however long
// it takes, and resumes there.
func TestInterruptedRunWaitsUntilItsMachineReturns(t *testing.T) {
	ctx := context.Background()
	st := resumeStore(t)
	machine(t, st, "mch_a", "offline", time.Now())
	machine(t, st, "mch_b", "online", time.Now())
	runOn(t, st, "run_1")
	r := getRun(t, st, "run_1")
	q, err := st.InterruptRun(ctx, "run_1", r.Fence, store.RequeuePolicy{MaxAttempts: 3})
	if err != nil || q == nil || !q.Resumable {
		t.Fatalf("interrupt: %+v %v", q, err)
	}

	s := New(st, nil, time.Minute, 3, slog.New(slog.NewTextHandler(io.Discard, nil)))
	s.SetResumeGrace(time.Millisecond)
	time.Sleep(10 * time.Millisecond)
	s.Tick(ctx)
	if r := getRun(t, st, "run_1"); r.Status != domain.RunQueued || r.AffinityUntil != nil {
		t.Fatalf("did not wait: %s on %q until=%v", r.Status, r.MachineID, r.AffinityUntil)
	}

	machine(t, st, "mch_a", "online", time.Now())
	s.Tick(ctx)
	r = getRun(t, st, "run_1")
	if r.Status != domain.RunLeased || r.MachineID != "mch_a" {
		t.Fatalf("after return: %s on %q", r.Status, r.MachineID)
	}
	if got := ResumeOf(ctx, st, r, "mch_a"); !got.Resume || got.SessionID != "sess_1" {
		t.Fatalf("resume = %+v", got)
	}
}

// Every requeue counts an attempt; a run waiting for approval on a lost
// machine keeps its approval; a run out of attempts fails.
func TestRequeueCountsAttempts(t *testing.T) {
	ctx := context.Background()
	st := resumeStore(t)
	machine(t, st, "mch_a", "online", time.Now())
	runOn(t, st, "run_wait")
	if ok, err := st.UpdateStatus(ctx, "run_wait", domain.RunLeased, domain.RunWaitingApproval, "", ""); err != nil || !ok {
		t.Fatalf("wait: %v %v", ok, err)
	}
	runOn(t, st, "run_last")
	if _, err := st.ReconcileMachine(ctx, "mch_a", store.RequeuePolicy{MaxAttempts: 3}); err != nil {
		t.Fatal(err)
	}
	// Two more losses use up three attempts.
	for range 2 {
		if _, ok, err := st.AssignRun(ctx, "run_last", "mch_a", time.Now().Add(-time.Second)); err != nil || !ok {
			t.Fatalf("reassign: %v %v", ok, err)
		}
		if _, err := st.RequeueRunsFromMachine(ctx, "mch_a", store.RequeuePolicy{MaxAttempts: 3}); err != nil {
			t.Fatal(err)
		}
	}
	if r := getRun(t, st, "run_last"); r.Status != domain.RunFailed || r.ErrorCode != "E_ATTEMPTS" {
		t.Fatalf("run_last = %s %s attempt=%d", r.Status, r.ErrorCode, r.Attempt)
	}
	// Reconcile took run_wait back once; a lost machine does not.
	if r := getRun(t, st, "run_wait"); r.Status != domain.RunQueued || r.Attempt != 1 {
		t.Fatalf("run_wait = %s attempt=%d", r.Status, r.Attempt)
	}
}

// A requeued run with no session to continue shows as interrupted until
// its next attempt starts.
func TestRequeuedRunWithoutSessionNeedsAttention(t *testing.T) {
	ctx := context.Background()
	st := resumeStore(t)
	machine(t, st, "mch_a", "offline", time.Now())
	if err := st.CreateRun(ctx, &domain.Run{ID: "run_1", AgentID: "claude", CreatedBy: "alice"}); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := st.AssignRun(ctx, "run_1", "mch_a", time.Now().Add(-time.Second)); err != nil || !ok {
		t.Fatalf("assign: %v %v", ok, err)
	}
	if _, err := st.ExpireLeases(ctx, store.RequeuePolicy{Now: time.Now(), MaxAttempts: 3}); err != nil {
		t.Fatal(err)
	}
	if a := getRun(t, st, "run_1").Attention; a == nil || a.Reason != domain.AttentionInterrupted {
		t.Fatalf("attention = %+v", a)
	}
	items, err := st.ListAttention(ctx, []string{"ws_default"})
	if err != nil || len(items) != 1 || items[0].Reason != domain.AttentionInterrupted || items[0].Owner != "alice" {
		t.Fatalf("items = %+v %v", items, err)
	}
	machine(t, st, "mch_a", "online", time.Now())
	New(st, nil, time.Minute, 3, slog.New(slog.NewTextHandler(io.Discard, nil))).Tick(ctx)
	if a := getRun(t, st, "run_1").Attention; a != nil {
		t.Fatalf("attention after lease = %+v", a)
	}
}

// The requeue hook hears every run the scheduler takes back, so the plane
// can tell people.
func TestRequeueHookHearsLostRuns(t *testing.T) {
	ctx := context.Background()
	st := resumeStore(t)
	machine(t, st, "mch_a", "offline", time.Now())
	runOn(t, st, "run_1")
	s := New(st, nil, time.Minute, 3, slog.New(slog.NewTextHandler(io.Discard, nil)))
	var heard []string
	s.SetRequeueHook(func(_ context.Context, runs []store.Requeued) {
		for _, q := range runs {
			heard = append(heard, q.Run.ID)
		}
	})
	s.Tick(ctx)
	if len(heard) != 1 || heard[0] != "run_1" {
		t.Fatalf("heard = %v", heard)
	}
}

// A run waiting for approval on a machine that never came back is taken
// back when its approval expires; on a machine that is online it is left
// to agentd, which hears the expiry.
func TestExpiredApprovalFreesARunWhoseMachineIsGone(t *testing.T) {
	ctx := context.Background()
	st := resumeStore(t)
	machine(t, st, "mch_a", "offline", time.Now())
	machine(t, st, "mch_b", "online", time.Now())
	for _, c := range []struct{ run, mch string }{{"run_gone", "mch_a"}, {"run_here", "mch_b"}} {
		if err := st.CreateRun(ctx, &domain.Run{ID: c.run, AgentID: "claude"}); err != nil {
			t.Fatal(err)
		}
		if _, ok, err := st.AssignRun(ctx, c.run, c.mch, time.Now().Add(time.Minute)); err != nil || !ok {
			t.Fatalf("assign: %v %v", ok, err)
		}
		if ok, err := st.UpdateStatus(ctx, c.run, domain.RunLeased, domain.RunWaitingApproval, "", ""); err != nil || !ok {
			t.Fatalf("wait: %v %v", ok, err)
		}
		past := time.Now().Add(-time.Minute)
		if err := st.CreateApproval(ctx, &domain.Approval{ID: "apr_" + c.run, RunID: c.run, Tool: "bash",
			Status: domain.ApprovalPending, RequestedAt: past.Add(-time.Hour), ExpiresAt: past}); err != nil {
			t.Fatal(err)
		}
	}
	New(st, hub.New(), time.Minute, 3, slog.New(slog.NewTextHandler(io.Discard, nil))).Tick(ctx)
	// Taken back and, with no session to wait for, leased to mch_b at once.
	if r := getRun(t, st, "run_gone"); r.Status != domain.RunLeased || r.MachineID != "mch_b" || r.Attempt != 1 {
		t.Fatalf("run_gone = %s on %q attempt=%d", r.Status, r.MachineID, r.Attempt)
	}
	if r := getRun(t, st, "run_here"); r.Status != domain.RunWaitingApproval {
		t.Fatalf("run_here = %s", r.Status)
	}
}

// A run waiting to be tried again is not leased before its time.
func TestRetryWaitsForItsTime(t *testing.T) {
	st := resumeStore(t)
	ctx := context.Background()
	machine(t, st, "mch_a", "online", time.Now())
	runOn(t, st, "run_1")
	if _, err := st.UpdateStatus(ctx, "run_1", domain.RunLeased, domain.RunRunning, "", ""); err != nil {
		t.Fatal(err)
	}
	if ok, err := st.RetryRunAt(ctx, getRun(t, st, "run_1"), time.Now().Add(time.Hour), 0); err != nil || !ok {
		t.Fatalf("retry: %v %v", ok, err)
	}
	s := New(st, hub.New(), time.Minute, 3, slog.New(slog.NewTextHandler(io.Discard, nil)))
	s.Tick(ctx)
	if r := getRun(t, st, "run_1"); r.Status != domain.RunQueued {
		t.Fatalf("leased before its time: %s", r.Status)
	}
	// It does not take the place of a run that is ready.
	if err := st.CreateRun(ctx, &domain.Run{ID: "run_2", AgentID: "claude"}); err != nil {
		t.Fatal(err)
	}
	if due, err := st.ListDueRuns(ctx, time.Now(), 1); err != nil || len(due) != 1 || due[0].ID != "run_2" {
		t.Fatalf("due = %+v, %v", due, err)
	}
	if ok, err := st.RetryRunNow(ctx, "run_1"); err != nil || !ok {
		t.Fatalf("retry now: %v %v", ok, err)
	}
	s.Tick(ctx)
	if r := getRun(t, st, "run_1"); r.Status != domain.RunLeased || r.RetryAt != nil {
		t.Fatalf("run = %s, waits until %v", r.Status, r.RetryAt)
	}
}
