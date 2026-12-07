package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"
	"time"
)

func TestParseArgs(t *testing.T) {
	cases := []struct {
		name  string
		args  []string
		pos   []string
		flags map[string]string
	}{
		{"positional and equals", []string{"run_1", "--until=attention"}, []string{"run_1"}, map[string]string{"until": "attention"}},
		{"value flag with space", []string{"run_1", "--timeout", "30m"}, []string{"run_1"}, map[string]string{"timeout": "30m"}},
		{"bool flag before positional", []string{"--follow", "run_1"}, []string{"run_1"}, map[string]string{"follow": "true"}},
		{"text with spaces", []string{"q_1", "use the staging db"}, []string{"q_1", "use the staging db"}, map[string]string{}},
		{"value flag at end", []string{"--until"}, nil, map[string]string{"until": "true"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pos, flags := parseArgs(tc.args)
			if !reflect.DeepEqual(pos, tc.pos) || !reflect.DeepEqual(flags, tc.flags) {
				t.Fatalf("got %q %v, want %q %v", pos, flags, tc.pos, tc.flags)
			}
		})
	}
}

func TestExitFor(t *testing.T) {
	att := &cliAttention{Reason: "approval", Ref: "apr_1"}
	cases := []struct {
		run   cliRun
		until bool
		code  int
		done  bool
	}{
		{cliRun{Status: "succeeded"}, false, exitSucceeded, true},
		{cliRun{Status: "failed"}, false, exitFailed, true},
		{cliRun{Status: "cancelled"}, false, exitCancelled, true},
		{cliRun{Status: "running"}, false, 0, false},
		{cliRun{Status: "waiting_approval", Attention: att}, false, 0, false},
		{cliRun{Status: "waiting_approval", Attention: att}, true, exitAttention, true},
		{cliRun{Status: "running"}, true, 0, false},
		// A finished run reports how it finished, even with attention left.
		{cliRun{Status: "failed", Attention: &cliAttention{Reason: "failed"}}, true, exitFailed, true},
	}
	for _, tc := range cases {
		code, done := exitFor(tc.run, tc.until)
		if code != tc.code || done != tc.done {
			t.Errorf("exitFor(%s, %v) = %d %v, want %d %v", tc.run.Status, tc.until, code, done, tc.code, tc.done)
		}
	}
}

// fakePlane serves one run and its event stream; stream decides what each
// connection sends, given how many came before and the after it asked for.
type fakePlane struct {
	mu     sync.Mutex
	run    cliRun
	afters []string
	stream func(n int, w http.ResponseWriter, r *http.Request, f http.Flusher)
}

func (p *fakePlane) setStatus(s string) {
	p.mu.Lock()
	p.run.Status = s
	p.mu.Unlock()
}

func (p *fakePlane) start(t *testing.T) *client {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/runs/run_1", func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		defer p.mu.Unlock()
		_ = json.NewEncoder(w).Encode(p.run)
	})
	mux.HandleFunc("GET /api/v1/runs/run_1/events", func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		n := len(p.afters)
		p.afters = append(p.afters, r.URL.Query().Get("after"))
		p.mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		f := w.(http.Flusher)
		f.Flush()
		p.stream(n, w, r, f)
	})
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return &client{base: ts.URL, http: ts.Client()}
}

func frame(w io.Writer, f http.Flusher, seq int, typ string) {
	fmt.Fprintf(w, "id: %d\ndata: {\"seq\":%d,\"type\":%q}\n\n", seq, seq, typ)
	f.Flush()
}

func TestWaitResumesAfterDroppedStream(t *testing.T) {
	p := &fakePlane{run: cliRun{ID: "run_1", Status: "running"}}
	p.stream = func(n int, w http.ResponseWriter, r *http.Request, f http.Flusher) {
		if n == 0 {
			frame(w, f, 1, "agent.message")
			frame(w, f, 2, "agent.message")
			return // the connection drops mid-run
		}
		p.setStatus("succeeded")
		frame(w, f, 3, "run.finished")
		fmt.Fprint(w, "event: end\ndata: {}\n\n")
	}
	c := p.start(t)
	code := waitRun(context.Background(), c, "run_1", "done", 10*time.Second, io.Discard)
	if code != exitSucceeded {
		t.Fatalf("code = %d", code)
	}
	if want := []string{"", "2"}; !reflect.DeepEqual(p.afters, want) {
		t.Fatalf("afters = %q, want %q", p.afters, want)
	}
}

func TestWaitStopsAtAttention(t *testing.T) {
	p := &fakePlane{run: cliRun{ID: "run_1", Status: "running"}}
	p.stream = func(n int, w http.ResponseWriter, r *http.Request, f http.Flusher) {
		p.mu.Lock()
		p.run.Status = "waiting_approval"
		p.run.Attention = &cliAttention{Reason: "approval", Ref: "apr_1"}
		p.mu.Unlock()
		frame(w, f, 1, "approval.requested")
		<-r.Context().Done()
	}
	c := p.start(t)
	if code := waitRun(context.Background(), c, "run_1", "attention", 10*time.Second, io.Discard); code != exitAttention {
		t.Fatalf("code = %d", code)
	}
}

func TestWaitTimesOut(t *testing.T) {
	p := &fakePlane{run: cliRun{ID: "run_1", Status: "running"}}
	p.stream = func(n int, w http.ResponseWriter, r *http.Request, f http.Flusher) { <-r.Context().Done() }
	c := p.start(t)
	if code := waitRun(context.Background(), c, "run_1", "done", 300*time.Millisecond, io.Discard); code != exitTimeout {
		t.Fatalf("code = %d", code)
	}
}
