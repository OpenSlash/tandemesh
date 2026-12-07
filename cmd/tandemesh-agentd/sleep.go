package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"
)

// sleepBudget is how long agentd spends handing runs back before the system
// sleeps. macOS waits up to 30 seconds, logind 5 by default, Windows about 2;
// a run not handed back in time counts as lost and waits resumeGrace.
const sleepBudget = 4 * time.Second

// errNoSleepNotice means this build cannot hear the OS sleep notice.
var errNoSleepNotice = errors.New("not available on this platform or build")

// sleepHandlers returns what agentd does when the system sleeps and wakes.
// Before sleep the machine leaves scheduling first, so the plane leases it
// nothing new, then its runs are interrupted and wait for it. On wake it is
// back in scheduling and the plane leases those runs back to resume.
func sleepHandlers(d *drainer, c *http.Client, plane, machineID string, log *slog.Logger) (onSleep, onWake func()) {
	status := func(s string) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		post(ctx, c, plane+"/api/v1/machines/"+machineID+"/status", map[string]string{"status": s})
	}
	onSleep = func() {
		log.Info("system going to sleep; handing runs back")
		d.asleep.Store(true)
		status("offline")
		d.sleep(sleepBudget, log)
	}
	onWake = func() {
		d.wake()
		status("online")
		log.Info("system woke; taking work again")
	}
	return onSleep, onWake
}
