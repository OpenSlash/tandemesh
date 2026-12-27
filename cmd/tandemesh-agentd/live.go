package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/OpenSlash/tandemesh/internal/live"
)

// Credentials reach the live child through the environment, not its
// command line, so they stay out of process listings.
const (
	liveMachineTokenEnv = "TANDEMESH_LIVE_MACHINE_TOKEN"
	liveLocalTokenEnv   = "TANDEMESH_LIVE_LOCAL_TOKEN"
)

// runLive hosts one agent session, the process behind a live conversation.
// agentd starts it for the plane with -plane, and it relays the session over
// one outbound WebSocket. Without -plane it serves the session on a local
// WebSocket instead, which is handy for trying an agent by hand.
func runLive(args []string, stderr io.Writer) int {
	fs := flag.NewFlagSet("live", flag.ContinueOnError)
	fs.SetOutput(stderr)
	command := fs.String("command", "codex", "agent command: codex, claude, gemini, dsh, ...")
	transport := fs.String("transport", "auto", "transport: auto (native Codex/Claude), acp (DSH/Gemini ACP), or pty (any interactive CLI)")
	agentArgs := fs.String("args", "", "space separated agent arguments")
	cwd := fs.String("cwd", "", "working directory (defaults to current directory)")
	thread := fs.String("thread", "", "agent-native session id (Codex thread id / Claude session id)")
	resume := fs.Bool("resume", false, "resume the supplied thread")
	model := fs.String("model", "", "model override")
	permission := fs.String("permission", "default", "permission mode")
	sandbox := fs.String("sandbox", "workspace-write", "sandbox mode")
	listen := fs.String("listen", "127.0.0.1:8787", "HTTP listen address when not relaying to a plane")
	token := fs.String("token", "", "optional bearer/query token for the local listener")
	plane := fs.String("plane", "", "Tandemesh plane URL to relay the session through")
	hostID := fs.String("host-id", "", "stable live host id (defaults to the bridge session id)")
	hostName := fs.String("host-name", "", "display name shown in the plane")
	conversationID := fs.String("conversation-id", "", "Tandemesh conversation id bound to this host")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	logger := slog.New(slog.NewTextHandler(stderr, nil))
	creds := tunnelCredentials{machine: os.Getenv(liveMachineTokenEnv), local: os.Getenv(liveLocalTokenEnv)}
	isolation := os.Getenv(liveIsolationEnv)
	// The agent this process starts must not inherit the plane tokens.
	for _, name := range []string{liveMachineTokenEnv, liveLocalTokenEnv, liveIsolationEnv} {
		_ = os.Unsetenv(name)
	}
	cfg := live.Config{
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
		SharedCodex:      isolation == "",
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	var box *liveBox
	if isolation != "" {
		var err error
		if box, err = isolateLive(ctx, isolation, &cfg, logger); err != nil {
			logger.Error("isolate live session", "err", err)
			return 1
		}
	}
	bridge := live.New(cfg, logger)

	if err := bridge.Start(ctx); err != nil {
		logger.Error("start live session", "err", err)
		box.close()
		return 1
	}
	if box != nil && box.notice != "" {
		bridge.Warn(box.notice)
	}
	defer func() {
		box.close()
		_ = bridge.Stop()
		// The bridge signals only the agent it started; Codex's node launcher
		// leaves its app-server behind, which would keep the thread locked.
		endProcessGroup()
	}()

	if strings.TrimSpace(*plane) != "" {
		id := strings.TrimSpace(*hostID)
		if id == "" {
			id = bridge.SessionID()
		}
		name := strings.TrimSpace(*hostName)
		if name == "" {
			name = bridge.Runtime() + " live"
		}
		if err := runTunnel(ctx, bridge, *plane, creds, id, name, *conversationID, logger); err != nil {
			logger.Error("plane relay", "err", err)
			return 1
		}
		return 0
	}

	server := &http.Server{Addr: *listen, Handler: bridge.Handler(), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer shutdownCancel()
		_ = server.Shutdown(shutdownCtx)
	}()
	fmt.Fprintf(stderr, "live session %s (%s) on ws://%s/ws\n", bridge.SessionID(), bridge.Runtime(), *listen)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Error("serve", "err", err)
		return 1
	}
	return 0
}
