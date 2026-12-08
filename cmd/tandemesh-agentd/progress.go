package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// agentd runs as a background service, so the person who ran the connect
// command cannot see what it is waiting for. It reports its progress in a
// small file next to agentd.json; `tandemesh-agentd wait`, which the
// installers run, and `status` read it.

// Progress states.
const (
	progressStarting    = "starting"
	progressNeedsLogin  = "needs_login"
	progressRegistering = "registering"
	progressRegistered  = "registered"
	progressFailed      = "failed"
)

type progress struct {
	State string `json:"state"`
	// LoginURL is the Tailscale sign-in link while the node waits for one.
	LoginURL string `json:"loginUrl,omitempty"`
	Plane    string `json:"plane,omitempty"`
	Machine  string `json:"machine,omitempty"`
	// Error is the last failure; while registering, agentd keeps retrying.
	Error     string `json:"error,omitempty"`
	UpdatedAt int64  `json:"updatedAt"`
}

// progressPath sits next to the state file and is named after it, so the
// desktop's agentd (desktop-agentd.json) and a standalone one (agentd.json)
// on the same computer report apart.
func progressPath(statePath string) string {
	if statePath == "" {
		return ""
	}
	return strings.TrimSuffix(statePath, filepath.Ext(statePath)) + "-progress.json"
}

// reporter writes progress; a nil reporter or an empty path writes nothing.
type reporter struct {
	path  string
	plane string
	now   func() time.Time
}

func newReporter(statePath, plane string) *reporter {
	return &reporter{path: progressPath(statePath), plane: plane, now: time.Now}
}

func (r *reporter) report(p progress) {
	if r == nil || r.path == "" {
		return
	}
	p.Plane = r.plane
	p.UpdatedAt = r.now().UnixMilli()
	raw, _ := json.Marshal(p) // a progress always marshals
	if err := os.MkdirAll(filepath.Dir(r.path), 0o700); err != nil {
		return // progress is a courtesy; the daemon runs without it
	}
	// The login link joins a device to the tailnet: readable only by the
	// user, and replaced whole so a reader never sees half a file.
	tmp := r.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, r.path)
}

func readProgress(path string) (progress, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return progress{}, false
	}
	var p progress
	if json.Unmarshal(raw, &p) != nil || p.State == "" {
		return progress{}, false
	}
	return p, true
}

// cmdWait follows the progress of the agentd the installer just started and
// says what to do: sign in to Tailscale, or why the plane is not reached.
// It returns once the machine is registered; agentd keeps running whatever
// happens to the wait.
func cmdWait(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("wait", flag.ContinueOnError)
	fs.SetOutput(stderr)
	since := fs.Int64("since", 0, "ignore progress older than this Unix time (seconds), from before a restart")
	timeout := fs.Duration("timeout", 15*time.Minute, "give up waiting after this long")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	return waitForProgress(progressPath(agentdStatePath()), *since*1000, *timeout, time.Second, stdout)
}

func agentdStatePath() string {
	if v := os.Getenv("TANDEMESH_AGENTD_STATE"); v != "" {
		return v
	}
	return defaultStatePath()
}

func waitForProgress(path string, sinceMs int64, timeout, every time.Duration, out io.Writer) int {
	fmt.Fprintln(out, "Waiting for agentd to connect (Ctrl-C leaves it running in the background)...")
	deadline := time.Now().Add(timeout)
	start := time.Now()
	var shownURL, shownErr string
	for time.Now().Before(deadline) {
		p, ok := readProgress(path)
		if ok && p.UpdatedAt >= sinceMs {
			switch p.State {
			case progressRegistered:
				fmt.Fprintf(out, "Connected to %s as %s.\n", p.Plane, p.Machine)
				return 0
			case progressFailed:
				fmt.Fprintf(out, "agentd stopped: %s\n", p.Error)
				return 1
			case progressNeedsLogin:
				if p.LoginURL != "" && p.LoginURL != shownURL {
					fmt.Fprintf(out, "\nSign in to Tailscale to finish (open the link and approve this device):\n\n    %s\n\n", p.LoginURL)
					shownURL = p.LoginURL
				}
			case progressRegistering:
				// Retries differ only in their delay; say each problem once.
				if msg := retryDelay.ReplaceAllString(p.Error, ""); msg != "" && msg != shownErr {
					fmt.Fprintf(out, "Still trying to reach the plane: %s\n", msg)
					shownErr = msg
				}
			}
		} else if time.Since(start) > 30*time.Second && shownErr == "" {
			shownErr = "not started"
			fmt.Fprintln(out, "agentd has not reported yet; `tandemesh-agentd logs` shows what it is doing.")
		}
		time.Sleep(every)
	}
	fmt.Fprintln(out, "Stopped waiting; agentd keeps trying in the background. `tandemesh-agentd status` shows where it is.")
	return 1
}

var retryDelay = regexp.MustCompile(`,? retrying in [^:]+`)

// describeProgress is the line `status` prints.
func describeProgress(p progress) string {
	switch p.State {
	case progressStarting:
		return "starting"
	case progressNeedsLogin:
		return "waiting for a Tailscale sign-in: " + p.LoginURL
	case progressRegistering:
		if p.Error != "" {
			return "trying to reach " + p.Plane + ": " + p.Error
		}
		return "registering with " + p.Plane
	case progressRegistered:
		return "connected to " + p.Plane + " as " + p.Machine
	case progressFailed:
		return "stopped: " + p.Error
	}
	return p.State
}
