// Command tandemesh-live hosts one agent session over a local WebSocket.
//
// It is the first Tandemesh client of agent-bridge: a symmetric proxy for
// Codex app-server threads and Claude Code stream-json sessions. Desktop,
// mobile, or any third-party client can attach, send input, and answer
// permission requests against the same running session.
package main

import (
	"context"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/OpenSlash/tandemesh/internal/live"
)

func env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func main() {
	command := flag.String("command", env("TANDEMESH_LIVE_COMMAND", "codex"), "agent command: codex, claude, gemini, dsh, ...")
	transport := flag.String("transport", env("TANDEMESH_LIVE_TRANSPORT", "auto"), "transport: auto (native Codex/Claude), acp (DSH/Gemini ACP), or pty (any interactive CLI)")
	agentArgs := flag.String("args", env("TANDEMESH_LIVE_ARGS", ""), "space separated agent arguments")
	cwd := flag.String("cwd", env("TANDEMESH_LIVE_CWD", ""), "working directory (defaults to current directory)")
	thread := flag.String("thread", env("TANDEMESH_LIVE_THREAD", ""), "agent-native session id (Codex thread id / Claude session id)")
	resume := flag.Bool("resume", os.Getenv("TANDEMESH_LIVE_RESUME") == "1", "resume the supplied thread")
	model := flag.String("model", env("TANDEMESH_LIVE_MODEL", ""), "model override")
	permission := flag.String("permission", env("TANDEMESH_LIVE_PERMISSION", "default"), "permission mode")
	sandbox := flag.String("sandbox", env("TANDEMESH_LIVE_SANDBOX", "workspace-write"), "sandbox mode")
	listen := flag.String("listen", env("TANDEMESH_LIVE_LISTEN", "127.0.0.1:8787"), "HTTP listen address")
	token := flag.String("token", env("TANDEMESH_LIVE_TOKEN", ""), "optional bearer/query token")
	plane := flag.String("plane", env("TANDEMESH_LIVE_PLANE", ""), "Tandemesh plane URL for relay mode")
	hostID := flag.String("host-id", env("TANDEMESH_LIVE_HOST_ID", ""), "stable live host id (defaults to bridge session id)")
	hostName := flag.String("host-name", env("TANDEMESH_LIVE_HOST_NAME", ""), "display name shown in the plane")
	conversationID := flag.String("conversation-id", env("TANDEMESH_LIVE_CONVERSATION_ID", ""), "Tandemesh conversation id bound to this host")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	bridge := live.New(live.Config{
		Command:          *command,
		Transport:        *transport,
		WorkingDir:       *cwd,
		SessionID:        *thread,
		RuntimeSessionID: *thread,
		Resume:           *resume,
		Model:            *model,
		PermissionMode:   *permission,
		SandboxMode:      *sandbox,
		Args:             strings.Fields(*agentArgs),
		Token:            *token,
	}, logger)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	if err := bridge.Start(ctx); err != nil {
		logger.Error("start live session", "err", err)
		os.Exit(1)
	}
	defer func() { _ = bridge.Stop() }()

	if strings.TrimSpace(*plane) != "" {
		id := strings.TrimSpace(*hostID)
		if id == "" {
			id = bridge.SessionID()
		}
		name := strings.TrimSpace(*hostName)
		if name == "" {
			name = bridge.Runtime() + " live"
		}
		logger.Info("starting plane relay", "plane", *plane, "host", id)
		if err := runTunnel(ctx, bridge, *plane, *token, id, name, *conversationID, logger); err != nil {
			logger.Error("plane relay", "err", err)
			os.Exit(1)
		}
		return
	}

	server := &http.Server{
		Addr:              *listen,
		Handler:           bridge.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer shutdownCancel()
		_ = server.Shutdown(shutdownCtx)
	}()

	logger.Info("live bridge listening",
		"addr", "http://"+*listen,
		"session", bridge.SessionID(),
		"runtime", bridge.Runtime(),
		"ws", "ws://"+*listen+"/ws")
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Error("serve", "err", err)
		os.Exit(1)
	}
}
