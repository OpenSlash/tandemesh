package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/tailnet"
)

func TestWaitShowsSignInThenConnects(t *testing.T) {
	state := filepath.Join(t.TempDir(), "agentd.json")
	rep := newReporter(state, "http://100.64.0.1")
	rep.report(progress{State: progressNeedsLogin, LoginURL: "https://login.example/a/1"})
	go func() {
		time.Sleep(30 * time.Millisecond)
		rep.report(progress{State: progressRegistered, Machine: "build-1"})
	}()
	var out bytes.Buffer
	if code := waitForProgress(progressPath(state), 0, 2*time.Second, 5*time.Millisecond, &out); code != 0 {
		t.Fatalf("exit %d: %s", code, out.String())
	}
	got := out.String()
	if strings.Count(got, "https://login.example/a/1") != 1 || !strings.Contains(got, "Connected to http://100.64.0.1 as build-1.") {
		t.Fatalf("output:\n%s", got)
	}
}

// Progress left by the agentd that ran before a restart must not end the
// wait for the new one.
func TestWaitIgnoresProgressFromBeforeRestart(t *testing.T) {
	state := filepath.Join(t.TempDir(), "agentd.json")
	rep := newReporter(state, "http://plane")
	rep.now = func() time.Time { return time.Unix(100, 0) }
	rep.report(progress{State: progressRegistered, Machine: "old"})
	var out bytes.Buffer
	if code := waitForProgress(progressPath(state), 200_000, 50*time.Millisecond, 5*time.Millisecond, &out); code == 0 {
		t.Fatalf("stale progress ended the wait:\n%s", out.String())
	}
}

func TestWaitReportsFailure(t *testing.T) {
	state := filepath.Join(t.TempDir(), "agentd.json")
	newReporter(state, "http://plane").report(progress{State: progressFailed, Error: "the plane rejected the join token"})
	var out bytes.Buffer
	if code := waitForProgress(progressPath(state), 0, time.Second, 5*time.Millisecond, &out); code != 1 || !strings.Contains(out.String(), "rejected the join token") {
		t.Fatalf("exit %d:\n%s", code, out.String())
	}
}

type fakeNode struct{ states []tailnet.Status }

func (f *fakeNode) Status(context.Context) tailnet.Status {
	st := f.states[0]
	if len(f.states) > 1 {
		f.states = f.states[1:]
	}
	return st
}

func TestAwaitTailnetPassesOnTheSignInLink(t *testing.T) {
	state := filepath.Join(t.TempDir(), "agentd.json")
	node := &fakeNode{states: []tailnet.Status{
		{State: tailnet.StateStarting},
		{State: tailnet.StateNeedsLogin, LoginURL: "https://login.example/a/2"},
		{State: tailnet.StateRunning},
	}}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := awaitTailnet(context.Background(), node, newReporter(state, "http://plane"), log, time.Millisecond); err != nil {
		t.Fatal(err)
	}
	p, ok := readProgress(progressPath(state))
	if !ok || p.State != progressNeedsLogin || p.LoginURL != "https://login.example/a/2" {
		t.Fatalf("progress %+v", p)
	}
}

func TestWaitSaysEachRetryProblemOnce(t *testing.T) {
	state := filepath.Join(t.TempDir(), "agentd.json")
	rep := newReporter(state, "http://plane")
	rep.report(progress{State: progressRegistering, Error: "plane unreachable, retrying in 1s: connection refused"})
	go func() {
		time.Sleep(20 * time.Millisecond)
		rep.report(progress{State: progressRegistering, Error: "plane unreachable, retrying in 2s: connection refused"})
	}()
	var out bytes.Buffer
	waitForProgress(progressPath(state), 0, 60*time.Millisecond, 5*time.Millisecond, &out)
	if n := strings.Count(out.String(), "Still trying"); n != 1 || !strings.Contains(out.String(), "plane unreachable: connection refused") {
		t.Fatalf("%d lines:\n%s", n, out.String())
	}
}

func TestProgressPathFollowsTheStateFile(t *testing.T) {
	for state, want := range map[string]string{
		filepath.Join("cfg", "agentd.json"):         filepath.Join("cfg", "agentd-progress.json"),
		filepath.Join("cfg", "desktop-agentd.json"): filepath.Join("cfg", "desktop-agentd-progress.json"),
	} {
		if got := progressPath(state); got != want {
			t.Errorf("%s: %s, want %s", state, got, want)
		}
	}
}
