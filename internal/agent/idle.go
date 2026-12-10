package agent

import (
	"context"
	"errors"
	"sync"
	"time"
)

// ErrIdle ends a turn whose agent stopped producing anything: no message,
// tool call or state change for the idle limit, while nothing it started
// (a tool, a question to a person) was still under way. A model that never
// answers otherwise holds the run until the overall timeout.
var ErrIdle = errors.New("agent produced no output")

// idleWatch notices a turn that went quiet. Events touch it; an open tool
// call or a pending question or approval holds it, since those are quiet
// for good reason.
type idleWatch struct {
	limit time.Duration
	mu    sync.Mutex
	last  time.Time
	tools map[string]bool
	held  int
}

func newIdleWatch(limit time.Duration) *idleWatch {
	return &idleWatch{limit: limit, last: time.Now(), tools: map[string]bool{}}
}

// event records activity, and tracks tool calls until they finish.
func (w *idleWatch) event(ev Event) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.last = time.Now()
	id, _ := ev.Payload["toolCallId"].(string)
	switch ev.Type {
	case "tool.call":
		if id != "" {
			w.tools[id] = true
		}
	case "tool.result":
		if status, _ := ev.Payload["status"].(string); status == "completed" || status == "failed" {
			delete(w.tools, id)
		}
	}
}

// hold keeps the turn from counting as idle until the returned func runs.
func (w *idleWatch) hold() func() {
	w.mu.Lock()
	w.held++
	w.mu.Unlock()
	return func() {
		w.mu.Lock()
		w.held--
		w.last = time.Now()
		w.mu.Unlock()
	}
}

// idle tells whether the turn has been quiet past the limit at now.
func (w *idleWatch) idle(now time.Time) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.held == 0 && len(w.tools) == 0 && now.Sub(w.last) >= w.limit
}

// watch calls stop once the turn goes idle, until ctx ends.
func (w *idleWatch) watch(ctx context.Context, stop func()) {
	tick := w.limit / 10
	if tick < time.Second {
		tick = time.Second
	}
	t := time.NewTicker(tick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			if w.idle(now) {
				stop()
				return
			}
		}
	}
}

// CodeIdle is the result code of a turn ended by ErrIdle. agentd hands
// such a run back to the plane to try again rather than failing it.
const CodeIdle = "E_AGENT_IDLE"
