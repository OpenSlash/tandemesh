//go:build !windows

package main

import (
	"bufio"
	"io"
	"log/slog"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A session whose agent started a child of its own, as Codex's node launcher
// starts app-server: stopping agentd must take the child down too, or it keeps
// the thread locked.
func TestStopAllEndsSessionsWithTheirChildren(t *testing.T) {
	cmd := exec.Command("sh", "-c", "sleep 60 & echo $!; wait")
	isolateProcess(cmd)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	child, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait() // killed on purpose
		close(done)
	}()

	l := newLiveHosts("http://127.0.0.1:1", "", "", &runtimeHost{}, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	l.procs["h"] = &liveProc{cmd: cmd, done: done}
	l.stopAll()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("session still running")
	}
	for deadline := time.Now().Add(5 * time.Second); syscall.Kill(child, 0) == nil; {
		if time.Now().After(deadline) {
			_ = syscall.Kill(child, syscall.SIGKILL)
			t.Fatalf("the session's child %d outlived it", child)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
