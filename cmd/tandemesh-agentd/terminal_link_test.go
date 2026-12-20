package main

import (
	"context"
	"encoding/json"
	"github.com/OpenSlash/tandemesh/internal/ptyhost"
	"github.com/OpenSlash/tandemesh/internal/termstatus"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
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
		var f terminalLinkFrame
		if err := json.NewDecoder(r.Body).Decode(&f); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		attempts <- f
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
		var f terminalLinkFrame
		if err := json.NewDecoder(r.Body).Decode(&f); err != nil {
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
