package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/coder/websocket"

	"github.com/OpenSlash/tandemesh/internal/ptyhost"
	"github.com/OpenSlash/tandemesh/internal/termstatus"
)

func TestTerminalSocketURL(t *testing.T) {
	for plane, want := range map[string]string{
		"http://127.0.0.1:8080":      "ws://127.0.0.1:8080/api/v1/agentd/terminals/term_1/ws",
		"https://plane.example.com/": "wss://plane.example.com/api/v1/agentd/terminals/term_1/ws",
	} {
		if got := terminalSocketURL(plane, "term_1"); got != want {
			t.Errorf("terminalSocketURL(%q) = %q, want %q", plane, got, want)
		}
	}
}

// A failing HTTP path must not acknowledge the chunk or forget its receipt.
func TestTerminalOutputRetriesUntilStored(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	attempts := make(chan terminalLinkFrame, 8)
	permit := make(chan struct{})
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var f struct {
			Data    string `json:"data"`
			Receipt string `json:"receipt"`
		}
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&f); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		attempts <- terminalLinkFrame{Data: f.Data, Receipt: f.Receipt}
		select {
		case <-permit:
			w.WriteHeader(200)
		default:
			w.WriteHeader(503)
		}
	}))
	defer ts.Close()
	l := newTerminalLink(ts.Client(), ts.URL, "terminal", slog.New(slog.NewTextHandler(io.Discard, nil)))
	offsets := loadTerminalOffsets("")
	offsets.set("terminal", 10)
	done := make(chan error, 1)
	go func() {
		done <- relayTerminalOutput(ctx, l, offsets, "terminal", ptyhost.Frame{Offset: 10, Data: []byte("hello")}, &termstatus.Parser{}, func([]byte) error { return nil })
	}()
	take := func() terminalLinkFrame {
		t.Helper()
		select {
		case f := <-attempts:
			return f
		case <-ctx.Done():
			t.Fatal("no retry")
			return terminalLinkFrame{}
		}
	}
	first, second := take(), take()
	if first.Receipt == "" || first != second {
		t.Fatalf("changed frame on retry: %+v %+v", first, second)
	}
	if at, _ := offsets.get("terminal"); at != 10 {
		t.Fatalf("advanced before persistence: %d", at)
	}
	close(permit)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if at, _ := offsets.get("terminal"); at != 15 {
		t.Fatalf("offset %d", at)
	}
}

func TestTerminalOutputSplitsLargeReplay(t *testing.T) {
	var mu sync.Mutex
	var got strings.Builder
	var count int
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var f struct {
			Data    string `json:"data"`
			Receipt string `json:"receipt"`
		}
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&f); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		if len(f.Data) > 32<<10 || !utf8.ValidString(f.Data) {
			t.Error("invalid replay chunk")
		}
		mu.Lock()
		got.WriteString(f.Data)
		count++
		mu.Unlock()
	}))
	defer ts.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	l := newTerminalLink(ts.Client(), ts.URL, "terminal", slog.New(slog.NewTextHandler(io.Discard, nil)))
	offsets := loadTerminalOffsets("")
	data := strings.Repeat("你好\x1b[0m", 100000)
	if err := relayTerminalOutput(ctx, l, offsets, "terminal", ptyhost.Frame{Data: []byte(data)}, &termstatus.Parser{}, func([]byte) error { return nil }); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if got.String() != data || count < 2 {
		t.Fatalf("replay length %d, frames %d", got.Len(), count)
	}
	if at, _ := offsets.get("terminal"); at != int64(len(data)) {
		t.Fatalf("offset %d", at)
	}
}

func TestTerminalOutputLegacyPlane(t *testing.T) {
	for _, legacy := range []bool{true, false} {
		t.Run(fmt.Sprint("legacy=", legacy), func(t *testing.T) {
			var stored, attempts atomic.Int32
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				attempts.Add(1)
				dec := json.NewDecoder(r.Body)
				dec.DisallowUnknownFields()
				var f struct {
					Data string `json:"data"`
				}
				err := dec.Decode(&f)
				if err != nil {
					w.WriteHeader(http.StatusBadRequest)
					message := err.Error()
					if !legacy {
						message = "invalid receipt"
					}
					if err := json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": "E_BODY", "message": message}}); err != nil {
						t.Error(err)
					}
					return
				}
				if f.Data != "hello" {
					t.Errorf("data %q", f.Data)
				}
				stored.Add(1)
			}))
			defer ts.Close()
			err := terminalOutput(t.Context(), ts.Client(), ts.URL, "term", terminalLinkFrame{Type: "output", Data: "hello", Receipt: "01ARZ3NDEKTSV4RRFFQ69G5FAV"})
			if legacy {
				if err != nil || stored.Load() != 1 || attempts.Load() != 2 {
					t.Fatalf("legacy fallback: %v %d %d", err, stored.Load(), attempts.Load())
				}
			} else if err == nil || stored.Load() != 0 || attempts.Load() != 1 {
				t.Fatalf("unexpected fallback: %v %d %d", err, stored.Load(), attempts.Load())
			}
		})
	}
}

// relayUntilStopped relays one chunk, stops agentd once stored says the plane has it,
// and returns the offset kept for the next agentd.
func relayUntilStopped(t *testing.T, l *terminalLink, stored <-chan struct{}, stopped func()) int64 {
	t.Helper()
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	offsets := loadTerminalOffsets("")
	offsets.set("terminal", 10)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = relayTerminalOutput(ctx, l, offsets, "terminal", ptyhost.Frame{Offset: 10, Data: []byte("hello")}, &termstatus.Parser{}, func([]byte) error { return nil })
	}()
	select {
	case <-stored:
	case <-time.After(5 * time.Second):
		t.Fatal("the plane never got the output")
	}
	stop()
	stopped()
	select {
	case <-done:
	case <-time.After(2 * stopGrace):
		t.Fatal("the relay did not stop")
	}
	at, _ := offsets.get("terminal")
	return at
}

// The plane has stored the output but its answer is still on the way when
// agentd stops: the next agentd must not send that output again.
func TestStoppingWaitsForTheAnswerToOutput(t *testing.T) {
	stored, answer := make(chan struct{}), make(chan struct{})
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		close(stored)
		<-answer
	}))
	defer ts.Close()
	l := newTerminalLink(ts.Client(), ts.URL, "terminal", slog.New(slog.NewTextHandler(io.Discard, nil)))
	at := relayUntilStopped(t, l, stored, func() {
		time.Sleep(50 * time.Millisecond)
		close(answer)
	})
	if at != 15 {
		t.Fatalf("offset %d, want 15", at)
	}
}

// Stopping closes the socket, so its receipt never comes. Asking again over
// HTTP with the same receipt settles it without storing the output twice.
func TestStoppingConfirmsSocketOutputOverHTTP(t *testing.T) {
	stored := make(chan struct{})
	receipts := make(chan string, 2)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var f terminalLinkFrame
		if r.Method == http.MethodPost {
			_ = json.NewDecoder(r.Body).Decode(&f)
			receipts <- f.Receipt
			return
		}
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.CloseNow()
		_, raw, err := conn.Read(r.Context())
		if err != nil {
			t.Error(err)
			return
		}
		_ = json.Unmarshal(raw, &f)
		receipts <- f.Receipt
		close(stored)
		_, _, _ = conn.Read(r.Context())
	}))
	defer ts.Close()
	l := newTerminalLink(ts.Client(), ts.URL, "terminal", slog.New(slog.NewTextHandler(io.Discard, nil)))
	conn, _, err := l.dial(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	l.conn, l.receipts = conn, true
	if at := relayUntilStopped(t, l, stored, func() {}); at != 15 {
		t.Fatalf("offset %d, want 15", at)
	}
	if first, second := <-receipts, <-receipts; first == "" || first != second {
		t.Fatalf("receipts %q and %q", first, second)
	}
}

// A plane that never answers must not keep agentd from stopping.
func TestStoppingGivesUpOnASilentPlane(t *testing.T) {
	stored, answer := make(chan struct{}), make(chan struct{})
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		close(stored)
		<-answer
	}))
	defer ts.Close()
	defer close(answer)
	l := newTerminalLink(ts.Client(), ts.URL, "terminal", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if at := relayUntilStopped(t, l, stored, func() {}); at != 10 {
		t.Fatalf("offset %d, want 10", at)
	}
}
