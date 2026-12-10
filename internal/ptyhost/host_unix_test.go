//go:build !windows

package ptyhost

import (
	"os"
	"strings"
	"testing"
	"time"
)

// TestMain lets the test binary be the host, as agentd is in production.
func TestMain(m *testing.M) {
	if path := os.Getenv("PTYHOST_TEST_SERVE"); path != "" {
		ln, err := Listen(path)
		if err != nil {
			os.Exit(2)
		}
		_ = (&Server{Version: "test"}).Serve(ln)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// A real host in its own process keeps a real shell; a program running in
// it keeps it from closing when idle, and it survives its client leaving.
func TestARealHostKeepsARealShell(t *testing.T) {
	path := socketPath(t)
	t.Setenv("PTYHOST_TEST_SERVE", path)
	c, err := Ensure(path, "test", os.Args[0], "-test.run=^$")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Shutdown() })

	s, err := c.Open("t1", "/bin/sh", t.TempDir(), 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Input([]byte("echo hi-$((40+2))\n")); err != nil {
		t.Fatal(err)
	}
	end := readUntil(t, s, "hi-42")

	if err := s.Input([]byte("sleep 30\n")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond)
	if err := s.CloseIfIdle(); err != nil {
		t.Fatal(err)
	}
	if f := skipOutput(t, s); f.Type != "idle" || f.Closed {
		t.Fatalf("a shell running sleep = %+v", f)
	}

	// The client goes away and comes back; the shell is still there.
	_ = s.Detach()
	again, err := c.Attach("t1", end)
	if err != nil {
		t.Fatal(err)
	}
	if err := again.Input([]byte{3}); err != nil { // Ctrl-C ends sleep
		t.Fatal(err)
	}
	if err := again.Input([]byte("echo back-$((1+1))\n")); err != nil {
		t.Fatal(err)
	}
	readUntil(t, again, "back-2")
	if err := again.Close(); err != nil {
		t.Fatal(err)
	}
	for {
		f := recv(t, again)
		if f.Type == "exited" {
			break
		}
	}
}

// readUntil reads output until it contains want, and returns the offset
// after it.
func readUntil(t *testing.T, s *Stream, want string) int64 {
	t.Helper()
	var seen strings.Builder
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		f := recv(t, s)
		if f.Type != "output" {
			continue
		}
		seen.Write(f.Data)
		if strings.Contains(seen.String(), want) {
			return f.Offset + int64(len(f.Data))
		}
	}
	t.Fatalf("never saw %q in %q", want, seen.String())
	return 0
}

func skipOutput(t *testing.T, s *Stream) Frame {
	t.Helper()
	for {
		if f := recv(t, s); f.Type != "output" {
			return f
		}
	}
}
