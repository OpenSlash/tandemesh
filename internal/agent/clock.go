package agent

import (
	"context"
	"errors"
	"sync"
	"time"
)

// ErrOvertime ends a turn that worked longer than its limit.
var ErrOvertime = errors.New("the agent worked longer than its time limit")

// workClock limits how long an agent works on a turn. It stands still while
// the agent waits on a person, who may take hours to answer.
type workClock struct {
	mu      sync.Mutex
	left    time.Duration
	resumed time.Time
	held    int
	timer   *time.Timer
}

// newWorkClock calls stop once the limit is used up.
func newWorkClock(limit time.Duration, stop func()) *workClock {
	return &workClock{left: limit, resumed: time.Now(), timer: time.AfterFunc(limit, stop)}
}

// hold stops the clock until the returned func runs.
func (c *workClock) hold() func() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.held == 0 {
		c.timer.Stop()
		c.left -= time.Since(c.resumed)
	}
	c.held++
	return func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.held--; c.held == 0 {
			c.resumed = time.Now()
			c.timer.Reset(c.left)
		}
	}
}

// waitOnPeople has the clock stand still, and the turn not count as idle,
// while a question or approval waits on a person.
func waitOnPeople(spec Spec, hold func() func()) Spec {
	if ask := spec.Ask; ask != nil {
		spec.Ask = func(ctx context.Context, question string, options []string) (string, error) {
			defer hold()()
			return ask(ctx, question, options)
		}
	}
	if approve := spec.Approve; approve != nil {
		spec.Approve = func(ctx context.Context, tool, command, risk string) (bool, error) {
			defer hold()()
			return approve(ctx, tool, command, risk)
		}
	}
	return spec
}
