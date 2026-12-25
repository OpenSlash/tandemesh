//go:build !windows

package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/ptyhost"
)

// TestMain lets the test binary be the terminal host when agentd starts
// one, as the agentd binary is in production.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "pty-host" {
		os.Exit(runPTYHost(os.Args[2:], os.Stderr))
	}
	os.Exit(m.Run())
}

// fakeTerminalPlane records what agentd sends for one terminal and hands
// it queued input.
type fakeTerminalPlane struct {
	mu     sync.Mutex
	output strings.Builder
	states []string
	inputs []string
	closed bool
}

func (p *fakeTerminalPlane) handler(t *testing.T) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/agentd/terminals/{id}/output", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Data string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		p.mu.Lock()
		p.output.WriteString(body.Data)
		p.mu.Unlock()
	})
	mux.HandleFunc("POST /api/v1/agentd/terminals/{id}/state", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Status string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		p.mu.Lock()
		p.states = append(p.states, body.Status)
		p.mu.Unlock()
	})
	mux.HandleFunc("GET /api/v1/agentd/terminals/{id}/input", func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.closed {
			w.WriteHeader(http.StatusGone)
			return
		}
		poll := terminalPoll{}
		for i, in := range p.inputs {
			poll.Inputs = append(poll.Inputs, terminalInputChunk{Seq: i, Data: in})
		}
		p.inputs = nil
		_ = json.NewEncoder(w).Encode(poll)
	})
	// No socket: agentd falls back to posting and polling.
	mux.HandleFunc("GET /api/v1/agentd/terminals/{id}/ws", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	return mux
}

func (p *fakeTerminalPlane) send(s string) {
	p.mu.Lock()
	p.inputs = append(p.inputs, s)
	p.mu.Unlock()
}

func (p *fakeTerminalPlane) seen() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.output.String()
}

func (p *fakeTerminalPlane) waitFor(t *testing.T, want string) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(p.seen(), want) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("plane never got %q; got %q", want, p.seen())
}

// agentd stops while its terminal keeps printing; when it comes back, the
// shell is still there and the plane gets the output from the gap once.
func TestATerminalOutlivesAgentd(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "tth")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	th := newTerminalHost(filepath.Join(dir, "agentd.json"), log)
	ln, err := ptyhost.Listen(th.socket)
	if err != nil {
		t.Fatal(err)
	}
	srv := &ptyhost.Server{Version: version}
	go func() { _ = srv.Serve(ln) }()
	client := ptyhost.Client{Path: th.socket, Version: version}
	t.Cleanup(func() { _ = client.Shutdown() })
	th.client = &client

	plane := &fakeTerminalPlane{}
	ts := httptest.NewServer(plane.handler(t))
	defer ts.Close()
	lease := terminalLease{ID: "trm_1", Shell: "/bin/sh", Cwd: dir, Cols: 80, Rows: 24}

	first, stopFirst := context.WithCancel(context.Background())
	firstDone := make(chan struct{})
	go func() {
		defer close(firstDone)
		runTerminal(first, ts.Client(), ts.URL, lease, th, false, 0, log)
	}()
	plane.send("echo one-$((0+1))\n")
	plane.waitFor(t, "one-1")

	// agentd stops; the shell goes on printing.
	stopFirst()
	<-firstDone
	away, err := client.Attach("trm_1", 1<<40)
	if err != nil {
		t.Fatalf("the shell did not outlive agentd: %v", err)
	}
	if err := away.Input([]byte("echo two-$((1+1))\n")); err != nil {
		t.Fatal(err)
	}
	waitForOutput(t, away, "two-2")
	_ = away.Detach()

	offset, ok := th.offsets.get("trm_1")
	if !ok || offset == 0 {
		t.Fatalf("no offset was kept: %d %v", offset, ok)
	}
	second, stopSecond := context.WithCancel(context.Background())
	defer stopSecond()
	secondDone := make(chan struct{})
	go func() {
		defer close(secondDone)
		runTerminal(second, ts.Client(), ts.URL, lease, th, true, offset, log)
	}()
	plane.waitFor(t, "two-2")
	if n := strings.Count(plane.seen(), "one-1"); n != 1 {
		t.Fatalf("output from before the restart arrived %d times: %q", n, plane.seen())
	}

	// The plane closes the terminal: the shell ends and the host forgets it.
	plane.mu.Lock()
	plane.closed = true
	plane.mu.Unlock()
	select {
	case <-secondDone:
	case <-time.After(15 * time.Second):
		t.Fatal("closing the terminal did not end it")
	}
	plane.mu.Lock()
	states := strings.Join(plane.states, ",")
	plane.mu.Unlock()
	if states != "running,exited" {
		t.Fatalf("states = %s", states)
	}
	if shells, _ := client.List(); len(shells) != 0 {
		t.Fatalf("the host kept %+v", shells)
	}
}

func waitForOutput(t *testing.T, s *ptyhost.Stream, want string) {
	t.Helper()
	var seen strings.Builder
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			f, err := s.Recv()
			if err != nil {
				return
			}
			seen.Write(f.Data)
			if strings.Contains(seen.String(), want) {
				return
			}
		}
	}()
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		t.Fatalf("shell never printed %q", want)
	}
}

// A host that has gone (idle, or ended by stop-terminals) is started
// again for the next terminal instead of being dialled forever.
func TestAGoneHostIsStartedAgain(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "tth")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	th := newTerminalHost(filepath.Join(dir, "agentd.json"), slog.New(slog.NewTextHandler(io.Discard, nil)))
	gone := ptyhost.Client{Path: th.socket, Version: version}
	th.client = &gone
	c, err := th.ensure()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Shutdown() })
	if th.inProcess != nil {
		t.Fatal("no host process started; agentd fell back to one inside itself")
	}
	if _, err := c.Hello(); err != nil {
		t.Fatalf("no host after ensure: %v", err)
	}
}

// A reopened terminal starts though the host still holds the shell from
// before, which ends, and types its command once the prompt is there.
func TestAReopenedTerminalReplacesItsShellAndRuns(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "tth")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	th := newTerminalHost(filepath.Join(dir, "agentd.json"), log)
	ln, err := ptyhost.Listen(th.socket)
	if err != nil {
		t.Fatal(err)
	}
	srv := &ptyhost.Server{Version: version}
	go func() { _ = srv.Serve(ln) }()
	client := ptyhost.Client{Path: th.socket, Version: version}
	t.Cleanup(func() { _ = client.Shutdown() })
	th.client = &client
	old, err := client.Open("trm_1", "/bin/sh", dir, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	waitForOutput(t, old, "$")
	before, err := client.List()
	if err != nil || len(before) != 1 || before[0].Pid == 0 || before[0].Busy == nil || *before[0].Busy {
		t.Fatalf("shells = %+v, %v", before, err)
	}
	_ = old.Detach()

	plane := &fakeTerminalPlane{}
	ts := httptest.NewServer(plane.handler(t))
	defer ts.Close()
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	starts := 1
	go runTerminal(ctx, ts.Client(), ts.URL, terminalLease{ID: "trm_1", Shell: "/bin/sh", Cwd: dir, Cols: 80, Rows: 24, Starts: &starts, Run: "echo ran-$((1+1))"}, th, false, 0, log)
	plane.waitFor(t, "ran-2")
	if n := strings.Count(plane.seen(), "ran-2"); n != 1 {
		t.Fatalf("ran %d times: %q", n, plane.seen())
	}
	var after []ptyhost.Shell
	for range 50 {
		if after, err = client.List(); err != nil {
			t.Fatal(err)
		}
		if len(after) == 1 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if len(after) != 1 || after[0].ID != "trm_1.1" || keptIDs(after)[0] != "trm_1" {
		t.Fatalf("shells = %+v after %+v", after, before)
	}
}
