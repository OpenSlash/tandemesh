package workspace

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// A clone's helpers outlive the program that is killed and hold its output
// open, which kept every later run on the machine waiting.
func TestACancelledCloneLetsTheNextRunGoOn(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for git is a shell script")
	}
	git := filepath.Join(t.TempDir(), "git")
	// Leaves half a clone and a helper behind, as a killed git does.
	script := "#!/bin/sh\nfor last; do :; done\nmkdir -p \"$last\"\nsleep 20 &\ntouch \"$0.started\"\nwait\n"
	if err := os.WriteFile(git, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	m := New(t.TempDir(), git, 0, nil)
	origin := t.TempDir()
	sh(t, origin, "git init -q -b main . && git -c user.name=A -c user.email=a@example.com commit -q --allow-empty -m start")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cancelled := make(chan time.Time, 1)
	go func() {
		for {
			if _, err := os.Stat(git + ".started"); err == nil {
				cancelled <- time.Now()
				cancel()
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()
	if _, err := m.Prepare(ctx, Request{RunID: "first", Repo: origin}); err == nil {
		t.Fatal("a cancelled clone counted as done")
	}
	if took := time.Since(<-cancelled); took > 10*time.Second {
		t.Fatalf("held the others up for %s after it was cancelled", took)
	}
	m.Git = "git"
	if _, err := m.Prepare(context.Background(), Request{RunID: "second", Repo: origin}); err != nil {
		t.Fatalf("after a cancelled clone: %v", err)
	}
}
