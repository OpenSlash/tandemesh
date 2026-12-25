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
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/agent"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/workspace"
)

func TestLiveStartRejectsMissingFolder(t *testing.T) {
	l := newLiveHosts("http://127.0.0.1:1", "", "", &runtimeHost{}, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	raw, _ := json.Marshal(domain.LiveStart{HostID: "h", Command: "codex", CWD: t.TempDir() + "/missing"})
	err := l.start(t.Context(), raw)
	if err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("start with a missing folder: %v", err)
	}
}

func TestLiveStartNeedsAReadyRuntime(t *testing.T) {
	l := newLiveHosts("http://127.0.0.1:1", "", "", &runtimeHost{}, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	raw, _ := json.Marshal(domain.LiveStart{HostID: "h", Transport: "acp", Runtime: "gemini"})
	err := l.start(t.Context(), raw)
	if err == nil || !strings.Contains(err.Error(), "gemini is not ready") {
		t.Fatalf("start with a runtime that is not ready: %v", err)
	}
}

func TestGuestsGetNoMoreThanTheSharedFolder(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	host := &runtimeHost{launchers: map[string]agent.ACPBackendSpec{"codex": {}}}
	l := newLiveHosts("http://127.0.0.1:1", "", "", host, workspace.New(t.TempDir(), "", time.Hour, log), log)
	sub := filepath.Join(gitRepo(t, map[string]string{"a.txt": "a"}), "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(domain.LiveStart{HostID: "h", Runtime: "codex", CWD: sub, Fresh: true, Isolation: &domain.Isolation{Guest: true}})
	if _, err := l.startIsolated(t.Context(), raw); err == nil || !strings.Contains(err.Error(), "only a part") {
		t.Fatalf("a folder inside a repository: %v", err)
	}
}

func TestGuestsNeverUseASubscription(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	t.Setenv("OPENAI_API_KEY", "")
	if err := os.WriteFile(filepath.Join(home, "auth.json"), []byte(`{"auth_mode":"chatgpt","tokens":{"access_token":"x"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	host := &runtimeHost{launchers: map[string]agent.ACPBackendSpec{"codex": {}}}
	l := newLiveHosts("http://127.0.0.1:1", "", "", host, workspace.New(t.TempDir(), "", time.Hour, log), log)
	raw, _ := json.Marshal(domain.LiveStart{HostID: "h", ConversationID: "conv-1", Runtime: "codex", Fresh: true, Isolation: &domain.Isolation{Guest: true, Open: true}})
	if _, err := l.startIsolated(t.Context(), raw); err == nil || !strings.Contains(err.Error(), "subscription") {
		t.Fatalf("without a sandbox: %v", err)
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

func TestStopEndsAStartThatStillPrepares(t *testing.T) {
	l := newLiveHosts("http://127.0.0.1:1", "", "", &runtimeHost{}, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	l.starting["live-1"] = cancel
	if err := l.stop([]byte(`{"hostId":"live-1"}`)); err != nil {
		t.Fatal(err)
	}
	if ctx.Err() == nil {
		t.Fatal("the start goes on")
	}
}

func TestJobResultIsSentAgainWhenThePlaneFails(t *testing.T) {
	jobReportPause = 0
	t.Cleanup(func() { jobReportPause = 2 * time.Second })
	var bodies []string
	plane := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(raw))
		if len(bodies) < 3 {
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	defer plane.Close()
	finishMachineJob(t.Context(), plane.Client(), plane.URL, "m", machineJob{ID: "j", Kind: domain.MachineJobDirectWorktree},
		domain.DirectWorktreeResult{CWD: "/w"}, nil, &runtimeHost{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if len(bodies) != 3 || !strings.Contains(bodies[2], "/w") {
		t.Fatalf("sent %q", bodies)
	}
}
