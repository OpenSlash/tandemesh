package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/agent"
	"github.com/OpenSlash/tandemesh/internal/api"
	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/scheduler"
	"github.com/OpenSlash/tandemesh/internal/store"
)

// cuttable is a transport that can be cut, as the network is when a process
// is killed: nothing it sends after that arrives.
type cuttable struct {
	cut  atomic.Bool
	base http.RoundTripper
}

func (c *cuttable) RoundTrip(r *http.Request) (*http.Response, error) {
	if c.cut.Load() {
		return nil, errors.New("process killed")
	}
	return c.base.RoundTrip(r)
}

type resumePlane struct {
	url string
	st  *store.Store
	log *slog.Logger
}

// startPlane runs a real plane and scheduler in process.
func startPlane(t *testing.T) *resumePlane {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "plane.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := config.Config{User: "alice", JoinToken: "join", LeaseTTL: time.Minute, MaxAttempts: 5}
	ts := httptest.NewServer(api.New(cfg, st, nil, hub.New(), nil, nil, log).Router())
	t.Cleanup(ts.Close)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go scheduler.New(st, nil, time.Minute, 5, log).Run(ctx)
	return &resumePlane{url: ts.URL, st: st, log: log}
}

// agentdProc is one agentd process: its client, drainer and lease loop.
type agentdProc struct {
	net    *cuttable
	d      *drainer
	cancel context.CancelFunc
	done   chan struct{}
}

func (p *resumePlane) startAgentd(t *testing.T, token string) (*agentdProc, *machine) {
	t.Helper()
	return p.startAgentdWith(t, token, agent.NewMock(150*time.Millisecond))
}

func (p *resumePlane) startAgentdWith(t *testing.T, token string, runner agent.Runner) (*agentdProc, *machine) {
	t.Helper()
	return p.startAgentdOver(t, token, runner, http.DefaultTransport)
}

func (p *resumePlane) startAgentdOver(t *testing.T, token string, runner agent.Runner, base http.RoundTripper) (*agentdProc, *machine) {
	t.Helper()
	net := &cuttable{base: base}
	c := newPlaneClient(p.url, "", 35*time.Second)
	c.Transport.(*planeAuthTransport).base = net
	m, err := register(c, p.url, token, "box", nil, &runtimeHost{log: p.log}, 2, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	setMachineToken(c, m.Token)
	ctx, cancel := context.WithCancel(context.Background())
	proc := &agentdProc{net: net, d: newDrainer(), cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(proc.done)
		leaseLoop(ctx, proc.d, c, p.url, m.ID, 2, runner, t.TempDir(), nil, p.log)
	}()
	return proc, m
}

func (p *resumePlane) waitRun(t *testing.T, id string, ok func(*domain.Run) bool) *domain.Run {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		r, err := p.st.GetRun(context.Background(), id)
		if err == nil && r != nil && ok(r) {
			return r
		}
		time.Sleep(50 * time.Millisecond)
	}
	r, _ := p.st.GetRun(context.Background(), id)
	t.Fatalf("run %s never reached the expected state; last %+v", id, r)
	return nil
}

func (p *resumePlane) eventTypes(t *testing.T, id string) []string {
	evs, err := p.st.ListEvents(context.Background(), id, 0)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, ev := range evs {
		out = append(out, ev.Type)
	}
	return out
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func running(r *domain.Run) bool { return r.Status == domain.RunRunning && r.BackendSessionID != "" }

// Killed mid-run and started again, agentd continues the same agent session.
func TestKilledAgentdResumesRunAfterRestart(t *testing.T) {
	p := startPlane(t)
	first, m := p.startAgentd(t, "join")
	if err := p.st.CreateRun(context.Background(), &domain.Run{ID: "run_kill", AgentID: "claude", Prompt: "fix it"}); err != nil {
		t.Fatal(err)
	}
	r := p.waitRun(t, "run_kill", running)
	session := r.BackendSessionID

	// SIGKILL: the process vanishes without a word to the plane.
	first.net.cut.Store(true)
	first.cancel()
	first.d.cancelRuns(errors.New("killed"))
	<-first.done

	second, _ := p.startAgentd(t, m.Token)
	defer second.cancel()
	r = p.waitRun(t, "run_kill", func(r *domain.Run) bool { return r.Status == domain.RunSucceeded })
	if r.Attempt != 1 || r.BackendSessionID != session {
		t.Fatalf("attempt=%d session=%q, want 1 and %q", r.Attempt, r.BackendSessionID, session)
	}
	if types := p.eventTypes(t, "run_kill"); !contains(types, domain.EventRunInterrupted) || !contains(types, domain.EventRunResumed) {
		t.Fatalf("events = %v", types)
	}
}

// Stopped with SIGTERM, agentd hands the run back at once; the run waits
// for this machine instead of a lease expiry.
func TestStoppedAgentdHandsRunBack(t *testing.T) {
	p := startPlane(t)
	proc, m := p.startAgentd(t, "join")
	if err := p.st.CreateRun(context.Background(), &domain.Run{ID: "run_term", AgentID: "claude", Prompt: "fix it"}); err != nil {
		t.Fatal(err)
	}
	p.waitRun(t, "run_term", running)

	proc.cancel()
	proc.d.drain(0, p.log)
	<-proc.done

	r, err := p.st.GetRun(context.Background(), "run_term")
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != domain.RunQueued || r.AffinityMachineID != m.ID || r.AffinityUntil != nil || r.Attempt != 1 {
		t.Fatalf("run = %s affinity=%q until=%v attempt=%d", r.Status, r.AffinityMachineID, r.AffinityUntil, r.Attempt)
	}
	mach, err := p.st.GetMachine(context.Background(), m.ID)
	if err != nil || mach.Status != "offline" {
		t.Fatalf("machine = %+v, %v", mach, err)
	}
	if types := p.eventTypes(t, "run_term"); contains(types, "run.finished") || !contains(types, domain.EventRunInterrupted) {
		t.Fatalf("events = %v", types)
	}
}

// A resumed attempt whose worktree is gone starts fresh instead of loading
// a session that would act on files that no longer exist.
func TestResumeWithoutWorktreeStartsFresh(t *testing.T) {
	p := startPlane(t)
	first, m := p.startAgentd(t, "join")
	ctx := context.Background()
	if err := p.st.CreateRun(ctx, &domain.Run{ID: "run_gone", AgentID: "claude", Prompt: "fix it"}); err != nil {
		t.Fatal(err)
	}
	p.waitRun(t, "run_gone", running)
	if err := p.st.MarkWorktreeReady(ctx, "run_gone", filepath.Join(t.TempDir(), "removed"), "tm/gone"); err != nil {
		t.Fatal(err)
	}
	first.net.cut.Store(true)
	first.cancel()
	first.d.cancelRuns(errors.New("killed"))
	<-first.done

	second, _ := p.startAgentd(t, m.Token)
	defer second.cancel()
	p.waitRun(t, "run_gone", func(r *domain.Run) bool { return r.Status == domain.RunSucceeded })
	types := p.eventTypes(t, "run_gone")
	if !contains(types, domain.EventRunResumeSkipped) || contains(types, domain.EventRunResumed) {
		t.Fatalf("events = %v", types)
	}
}

// Before the system sleeps agentd hands its run back; on wake the run comes
// back to this machine and continues the same session.
func TestSleepHandsRunBackAndWakeResumesIt(t *testing.T) {
	p := startPlane(t)
	proc, m := p.startAgentd(t, "join")
	defer proc.cancel()
	if err := p.st.CreateRun(context.Background(), &domain.Run{ID: "run_sleep", AgentID: "claude", Prompt: "fix it"}); err != nil {
		t.Fatal(err)
	}
	session := p.waitRun(t, "run_sleep", running).BackendSessionID

	c := newPlaneClient(p.url, "", 5*time.Second)
	setMachineToken(c, m.Token)
	onSleep, onWake := sleepHandlers(proc.d, c, p.url, m.ID, p.log)
	onSleep()
	r, err := p.st.GetRun(context.Background(), "run_sleep")
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != domain.RunQueued || r.AffinityMachineID != m.ID || r.AffinityUntil != nil {
		t.Fatalf("asleep: run = %s affinity=%q until=%v", r.Status, r.AffinityMachineID, r.AffinityUntil)
	}
	if mach, err := p.st.GetMachine(context.Background(), m.ID); err != nil || mach.Status != "offline" {
		t.Fatalf("asleep: machine = %+v, %v", mach, err)
	}

	onWake()
	r = p.waitRun(t, "run_sleep", func(r *domain.Run) bool { return r.Status == domain.RunSucceeded })
	if r.MachineID != m.ID || r.BackendSessionID != session {
		t.Fatalf("after wake: machine=%q session=%q, want %q and %q", r.MachineID, r.BackendSessionID, m.ID, session)
	}
	evs, err := p.st.ListEvents(context.Background(), "run_sleep", 0)
	if err != nil {
		t.Fatal(err)
	}
	var reason string
	for _, ev := range evs {
		if ev.Type == domain.EventRunInterrupted {
			reason, _ = ev.Payload["reason"].(string)
		}
	}
	if reason != "system_sleep" || !contains(p.eventTypes(t, "run_sleep"), domain.EventRunResumed) {
		t.Fatalf("interrupt reason %q, events %v", reason, p.eventTypes(t, "run_sleep"))
	}
}

// The plane leases as many runs as the machine registered; agentd runs them
// side by side instead of leaving the second to expire.
func TestAgentdRunsAsManyAsItRegistered(t *testing.T) {
	p := startPlane(t)
	proc, _ := p.startAgentd(t, "join")
	defer proc.cancel()
	ctx := context.Background()
	for _, id := range []string{"run_a", "run_b"} {
		if err := p.st.CreateRun(ctx, &domain.Run{ID: id, AgentID: "claude", Prompt: "fix it"}); err != nil {
			t.Fatal(err)
		}
	}
	done := func(r *domain.Run) bool { return r.Status == domain.RunSucceeded }
	p.waitRun(t, "run_a", done)
	p.waitRun(t, "run_b", done)
	at := func(id, typ string) time.Time {
		evs, err := p.st.ListEvents(ctx, id, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, ev := range evs {
			if ev.Type == typ {
				return ev.TS
			}
		}
		t.Fatalf("%s has no %s", id, typ)
		return time.Time{}
	}
	if !at("run_b", domain.EventRunStarted).Before(at("run_a", domain.EventRunFinished)) ||
		!at("run_a", domain.EventRunStarted).Before(at("run_b", domain.EventRunFinished)) {
		t.Fatal("runs ran one after the other")
	}
}

// quietOnce goes quiet on its first attempt, as a model that never answers
// does, and finishes on the next.
type quietOnce struct{ calls atomic.Int32 }

func (q *quietOnce) Name() string { return "quiet-once" }

func (q *quietOnce) Run(ctx context.Context, spec agent.Spec, emit agent.Emitter) (agent.Result, error) {
	if q.calls.Add(1) == 1 {
		emit(agent.Event{Type: "agent.session.started", Payload: map[string]any{"sessionId": "sess_quiet"}})
		return agent.Result{Status: "failed", Code: agent.CodeIdle, Message: "no output for 5m0s"}, nil
	}
	return agent.Result{Status: "succeeded"}, nil
}

// A run whose agent went quiet goes back to the queue and runs again,
// while its machine stays online.
func TestQuietAgentRunIsTriedAgain(t *testing.T) {
	p := startPlane(t)
	runner := &quietOnce{}
	proc, m := p.startAgentdWith(t, "join", runner)
	defer proc.cancel()
	if err := p.st.CreateRun(context.Background(), &domain.Run{ID: "run_quiet", AgentID: "claude", Prompt: "fix it"}); err != nil {
		t.Fatal(err)
	}
	r := p.waitRun(t, "run_quiet", func(r *domain.Run) bool { return r.Status == domain.RunSucceeded })
	if runner.calls.Load() != 2 || r.Attempt != 1 {
		t.Fatalf("calls = %d, attempt = %d", runner.calls.Load(), r.Attempt)
	}
	if mach, err := p.st.GetMachine(context.Background(), m.ID); err != nil || mach.Status == "offline" {
		t.Fatalf("machine = %+v, %v", mach, err)
	}
	evs, err := p.st.ListEvents(context.Background(), "run_quiet", 0)
	if err != nil {
		t.Fatal(err)
	}
	var reason string
	for _, ev := range evs {
		if ev.Type == domain.EventRunInterrupted {
			reason, _ = ev.Payload["reason"].(string)
		}
	}
	if reason != "agent_idle" {
		t.Fatalf("interrupt reason = %q", reason)
	}
}

// lateLease holds back the answer to the second lease poll until the run
// has ended, and answers with the lease that run was started from.
type lateLease struct {
	base  http.RoundTripper
	polls atomic.Int32
	first []byte
	once  sync.Once
	ended chan struct{}
	again chan struct{}
}

func (l *lateLease) RoundTrip(r *http.Request) (*http.Response, error) {
	if !strings.HasSuffix(r.URL.Path, "/agentd/lease") {
		resp, err := l.base.RoundTrip(r)
		if strings.HasSuffix(r.URL.Path, "/finish") {
			l.once.Do(func() { close(l.ended) })
		}
		return resp, err
	}
	switch l.polls.Add(1) {
	case 1:
		resp, err := l.base.RoundTrip(r)
		if err != nil {
			return nil, err
		}
		l.first, err = io.ReadAll(resp.Body)
		resp.Body.Close()
		resp.Body = io.NopCloser(bytes.NewReader(l.first))
		return resp, err
	case 2:
		<-l.ended
		time.Sleep(100 * time.Millisecond) // the run leaves agentd's list
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(l.first)), Request: r}, nil
	case 3:
		close(l.again)
	}
	return l.base.RoundTrip(r)
}

// countRuns counts how often an agent was started.
type countRuns struct{ calls atomic.Int32 }

func (*countRuns) Name() string { return "count" }

func (c *countRuns) Run(context.Context, agent.Spec, agent.Emitter) (agent.Result, error) {
	c.calls.Add(1)
	return agent.Result{Status: "succeeded"}, nil
}

// A poll answered while a run was starting can arrive after that run ended.
// The agent must not do the same work twice.
func TestLateLeaseDoesNotRunAgain(t *testing.T) {
	p := startPlane(t)
	runner := &countRuns{}
	late := &lateLease{base: http.DefaultTransport, ended: make(chan struct{}), again: make(chan struct{})}
	if err := p.st.CreateRun(context.Background(), &domain.Run{ID: "run_once", AgentID: "claude", Prompt: "fix it"}); err != nil {
		t.Fatal(err)
	}
	proc, _ := p.startAgentdOver(t, "join", runner, late)
	defer proc.cancel()
	select {
	case <-late.again:
	case <-time.After(10 * time.Second):
		t.Fatal("agentd did not poll again")
	}
	proc.cancel()
	<-proc.done
	proc.d.active.Wait()
	if n := runner.calls.Load(); n != 1 {
		t.Fatalf("the agent ran %d times", n)
	}
}

// flakyModel fails its first turn the way an agent does when its model is
// unreachable, and records what the next turn is asked.
type flakyModel struct{ specs chan agent.Spec }

func (*flakyModel) Name() string { return "flaky" }

func (f *flakyModel) Run(_ context.Context, spec agent.Spec, emit agent.Emitter) (agent.Result, error) {
	emit(agent.Event{Type: "agent.session.started", Payload: map[string]any{"sessionId": "sess_1", "backend": "codex"}})
	f.specs <- spec
	usage := &agent.Usage{InputTokens: 10, OutputTokens: 1}
	if !spec.Resume {
		return agent.Result{Status: "failed", Code: domain.CodeAgentError, Message: "stream closed", Usage: usage}, nil
	}
	return agent.Result{Status: "succeeded", Usage: usage}, nil
}

func TestModelFailureContinuesTheSession(t *testing.T) {
	p := startPlane(t)
	model := &flakyModel{specs: make(chan agent.Spec, 2)}
	proc, _ := p.startAgentdWith(t, "join", model)
	defer proc.cancel()
	ctx := context.Background()
	if err := p.st.CreateRun(ctx, &domain.Run{ID: "run_flaky", AgentID: "claude", Prompt: "fix it"}); err != nil {
		t.Fatal(err)
	}
	p.waitRun(t, "run_flaky", func(r *domain.Run) bool { return r.Status == domain.RunQueued && r.RetryAt != nil })
	// The event follows the status.
	deadline := time.Now().Add(5 * time.Second)
	for !contains(p.eventTypes(t, "run_flaky"), domain.EventRunRetryScheduled) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if types := p.eventTypes(t, "run_flaky"); contains(types, "run.finished") || !contains(types, domain.EventRunRetryScheduled) {
		t.Fatalf("events = %v", types)
	}
	if ok, err := p.st.RetryRunNow(ctx, "run_flaky"); err != nil || !ok {
		t.Fatalf("retry now: %v %v", ok, err)
	}
	r := p.waitRun(t, "run_flaky", func(r *domain.Run) bool { return r.Status == domain.RunSucceeded })
	if r.InputTokens != 20 || r.OutputTokens != 2 {
		t.Fatalf("usage = %d in, %d out; want both attempts", r.InputTokens, r.OutputTokens)
	}
	<-model.specs
	if again := <-model.specs; again.SessionID != "sess_1" || !strings.Contains(again.ResumePrompt, "fix it") {
		t.Fatalf("second attempt = session %q, prompt %q", again.SessionID, again.ResumePrompt)
	}
}
