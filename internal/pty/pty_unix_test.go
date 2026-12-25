//go:build !windows

package pty

import (
	"strings"
	"testing"
	"time"
)

func TestShellRunsInATerminal(t *testing.T) {
	sess, err := Start("/bin/sh", t.TempDir(), 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	// "[ -t 0 ]" is true only on a terminal; pipes would print "pipe".
	if _, err := sess.Write([]byte("[ -t 0 ] && echo tty-$((1+1)) || echo pipe-$((1+1))\nexit\n")); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 4096)
		for {
			n, err := sess.Read(buf)
			out.Write(buf[:n])
			if err != nil {
				return
			}
		}
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("shell did not exit")
	}
	if code, err := sess.Wait(); err != nil || code != 0 {
		t.Fatalf("exit code %d, %v", code, err)
	}
	if !strings.Contains(out.String(), "tty-2") {
		t.Fatalf("not a terminal: %q", out.String())
	}
}
