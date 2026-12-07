package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// errStopping and errSleeping are why a run's context ends when agentd
// stops or the system sleeps: the run is handed back to the plane as
// interrupted, not reported as failed.
var (
	errStopping = errors.New("agentd is stopping")
	errSleeping = errors.New("system is going to sleep")
)

// drainer stops agentd without losing runs. Runs get a while to finish;
// the rest are interrupted, and the plane requeues them to wait for this
// machine, so they resume when it is back.
type drainer struct {
	mu sync.Mutex
	// runs is the parent of every run's context; a wake replaces it.
	runs   context.Context
	cancel context.CancelCauseFunc
	// conn keeps the plane connection and heartbeats up while runs drain.
	conn       context.Context
	cancelConn context.CancelFunc
	stopping   atomic.Bool
	asleep     atomic.Bool
	active     sync.WaitGroup
}

func newDrainer() *drainer {
	d := &drainer{}
	d.runs, d.cancel = context.WithCancelCause(context.Background())
	d.conn, d.cancelConn = context.WithCancel(context.Background())
	return d
}

func (d *drainer) runContext() context.Context {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.runs
}

func (d *drainer) cancelRuns(cause error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.cancel(cause)
}

// paused names why agentd takes no work now, or is empty.
func (d *drainer) paused() string {
	switch {
	case d.stopping.Load():
		return "agentd_stop"
	case d.asleep.Load():
		return "system_sleep"
	}
	return ""
}

// sleep interrupts every run before the system sleeps. There is no time to
// let them finish: the OS gives a few seconds at most.
func (d *drainer) sleep(timeout time.Duration, log *slog.Logger) {
	d.asleep.Store(true)
	d.cancelRuns(errSleeping)
	if !waitTimeout(&d.active, timeout) {
		log.Warn("some runs did not report their interrupt before sleep; the plane treats them as lost")
	}
}

// wake lets agentd take work again after the system wakes.
func (d *drainer) wake() {
	d.mu.Lock()
	d.runs, d.cancel = context.WithCancelCause(context.Background())
	d.mu.Unlock()
	d.asleep.Store(false)
}

// track counts a run until the returned func is called.
func (d *drainer) track() func() {
	d.active.Add(1)
	return d.active.Done
}

// drain lets running work finish for up to timeout, then interrupts the
// rest and waits briefly for them to report.
func (d *drainer) drain(timeout time.Duration, log *slog.Logger) {
	d.stopping.Store(true)
	if !waitTimeout(&d.active, timeout) {
		log.Info("interrupting runs that did not finish in time", "drain", timeout)
	}
	// Heartbeats stop first: a heartbeat would mark the machine online
	// again after an interrupt took it out of scheduling.
	d.cancelConn()
	d.cancelRuns(errStopping)
	if !waitTimeout(&d.active, 10*time.Second) {
		log.Warn("some runs did not report their interrupt; the plane requeues them when this machine registers again")
	}
}

func waitTimeout(wg *sync.WaitGroup, d time.Duration) bool {
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return true
	case <-time.After(d):
		return false
	}
}

// interruptReason names why a run's context ended, if agentd stopping or
// the system sleeping ended it, and is empty otherwise.
func interruptReason(ctx context.Context) string {
	switch cause := context.Cause(ctx); {
	case errors.Is(cause, errStopping):
		return "agentd_stop"
	case errors.Is(cause, errSleeping):
		return "system_sleep"
	}
	return ""
}

// reportInterrupt hands a run back to the plane. It runs after the run's
// context ended, so it gets its own short deadline.
func reportInterrupt(ctx context.Context, c *http.Client, plane string, r *run, reason string, log *slog.Logger) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	post(ctx, c, plane+"/api/v1/agentd/runs/"+r.ID+"/interrupt", map[string]any{"fence": r.Fence, "reason": reason})
	log.Info("run interrupted", "run", r.ID, "reason", reason)
}
