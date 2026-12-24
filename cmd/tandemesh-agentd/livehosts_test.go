package main

import (
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestLiveStartRejectsMissingFolder(t *testing.T) {
	l := newLiveHosts("http://127.0.0.1:1", "", "", &runtimeHost{}, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	raw, _ := json.Marshal(domain.LiveStart{HostID: "h", Command: "codex", CWD: t.TempDir() + "/missing"})
	err := l.start(raw)
	if err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("start with a missing folder: %v", err)
	}
}

func TestLiveStartNeedsAReadyRuntime(t *testing.T) {
	l := newLiveHosts("http://127.0.0.1:1", "", "", &runtimeHost{}, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	raw, _ := json.Marshal(domain.LiveStart{HostID: "h", Transport: "acp", Runtime: "gemini"})
	err := l.start(raw)
	if err == nil || !strings.Contains(err.Error(), "gemini is not ready") {
		t.Fatalf("start with a runtime that is not ready: %v", err)
	}
}

func TestLiveOutputSignalsConnection(t *testing.T) {
	out := &liveOutput{connected: make(chan struct{})}
	_, _ = out.Write([]byte("level=INFO msg=\"plane tunnel "))
	select {
	case <-out.connected:
		t.Fatal("signalled before the whole line arrived")
	default:
	}
	_, _ = out.Write([]byte("connected\" host=h\n"))
	select {
	case <-out.connected:
	default:
		t.Fatal("did not signal the connection")
	}
	_, _ = out.Write([]byte(liveConnectedLog)) // a second line must not close twice
}
