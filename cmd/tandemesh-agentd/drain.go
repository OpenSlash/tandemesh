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

// errStopping is why a run's context ends when agentd stops: the run is
// handed back to the plane as interrupted, not reported as failed.
var errStopping = errors.New("agentd is stopping")

// drainer stops agentd without losing runs. Runs get a while to finish;
// the rest are interrupted, and the plane requeues them to wait for this
// machine, so they resume when it is back.
type drainer struct {
	// runs is the parent of every run's context.
	runs       context.Context
	cancelRuns context.CancelCauseFunc
	// conn keeps the plane connection and heartbeats up while runs drain.
	conn       context.Context
	cancelConn context.CancelFunc
	stopping   atomic.Bool
	active     sync.WaitGroup
}

func newDrainer() *drainer {
	d := &drainer{}
	d.runs, d.cancelRuns = context.WithCancelCause(context.Background())
	d.conn, d.cancelConn = context.WithCancel(context.Background())
	return d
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

// interrupted reports whether a run ended because agentd is stopping.
func interrupted(ctx context.Context) bool {
	return errors.Is(context.Cause(ctx), errStopping)
}

// reportInterrupt hands a run back to the plane. It runs after the run's
// context ended, so it gets its own short deadline.
func reportInterrupt(ctx context.Context, c *http.Client, plane string, r *run, reason string, log *slog.Logger) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	post(ctx, c, plane+"/api/v1/agentd/runs/"+r.ID+"/interrupt", map[string]any{"fence": r.Fence, "reason": reason})
	log.Info("run interrupted", "run", r.ID, "reason", reason)
}
