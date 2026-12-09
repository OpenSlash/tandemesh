package main

import (
	"bytes"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestSubcommandsLeaveDaemonFlagsAlone(t *testing.T) {
	var out bytes.Buffer
	for _, args := range [][]string{nil, {"-plane", "http://x"}, {"-help"}} {
		if handled, _ := runSubcommand(args, &out, &out); handled {
			t.Fatalf("%v was taken as a subcommand", args)
		}
	}
	if handled, code := runSubcommand([]string{"help"}, &out, &out); !handled || code != 0 || !bytes.Contains(out.Bytes(), []byte("uninstall")) {
		t.Fatalf("help = %v %d %q", handled, code, out.String())
	}
}

func TestFollowFilePrintsTheTailThenWhatIsAppended(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agentd.log")
	if err := os.WriteFile(path, []byte("one\ntwo\nthree\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out syncBuffer
	stop := make(chan struct{})
	done := make(chan error, 1)
	go func() { done <- followFile(path, 2, &out, stop) }()
	time.Sleep(200 * time.Millisecond)
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	_, _ = f.WriteString("four\n")
	f.Close()
	time.Sleep(900 * time.Millisecond)
	close(stop)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "two\nthree\nfour\n" {
		t.Fatalf("followed %q", got)
	}
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestRemoveStateTakesProgressAndNodeAlong(t *testing.T) {
	dir := t.TempDir()
	state := filepath.Join(dir, "agentd.json")
	desktop := filepath.Join(dir, "desktop-agentd.json")
	for _, f := range []string{state, progressPath(state), desktop, filepath.Join(dir, "tailscale-agentd", "tailscaled.state")} {
		if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	removeState(&out, state)
	for _, gone := range []string{state, progressPath(state), filepath.Join(dir, "tailscale-agentd")} {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Fatalf("%s still there", gone)
		}
	}
	// The desktop app's agentd keeps its own tokens beside it.
	if _, err := os.Stat(desktop); err != nil {
		t.Fatalf("desktop state removed: %v", err)
	}
}
