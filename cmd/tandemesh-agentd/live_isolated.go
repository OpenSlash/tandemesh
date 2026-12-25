package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/OpenSlash/agent-bridge/protocol"
	"github.com/OpenSlash/tandemesh/internal/agent"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/live"
	"github.com/OpenSlash/tandemesh/internal/sandbox"
	"github.com/OpenSlash/tandemesh/internal/workspace"
)

// liveIsolationEnv carries a liveIsolation to the live child.
const liveIsolationEnv = "TANDEMESH_LIVE_ISOLATION"

type liveIsolation struct {
	Root      string           `json:"root"`
	Git       string           `json:"git"`
	Backend   string           `json:"backend"`
	Env       []string         `json:"env,omitempty"` // the launcher's own
	Isolation domain.Isolation `json:"isolation"`
}

// gitTop returns the checkout dir is in, or "".
func gitTop(dir string) string {
	for {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// liveBox is the sandbox around one live session. Where the agent works in a
// copy, each turn's work goes back when the turn ends.
type liveBox struct {
	mgr   *workspace.Manager
	top   string // the worktree; the folder itself outside Git
	repo  bool
	rules domain.Isolation
	log   *slog.Logger
	stop  func() // ends what serves the agent from outside
	quit  chan struct{}
	// notice is for the person, once the session is up.
	notice string

	mu    sync.Mutex
	walls *walls
	// out: the agent works, or its work has not come back.
	out bool
}

// isolateLive prepares the sandbox and changes cfg to start the agent in it.
func isolateLive(ctx context.Context, raw string, cfg *live.Config, log *slog.Logger) (*liveBox, error) {
	var in liveIsolation
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		return nil, fmt.Errorf("read the isolation settings: %w", err)
	}
	dir, err := filepath.EvalSymlinks(cfg.WorkingDir)
	if err != nil {
		return nil, err
	}
	b := &liveBox{mgr: workspace.New(in.Root, in.Git, 0, log), top: gitTop(dir), rules: in.Isolation, log: log, quit: make(chan struct{})}
	b.repo = b.top != ""
	if !b.repo {
		b.top = dir
	}
	rel, err := filepath.Rel(b.top, dir)
	if err != nil {
		return nil, err
	}
	if b.walls, err = raiseWalls(ctx, &b.rules, b.repo, b.top, b.mgr); err != nil {
		return nil, err
	}
	// Between turns others may work in a folder that is shared.
	defer b.walls.box.Release()
	if kept := b.walls.box.Kept; kept != "" {
		b.notice = "an interrupted turn's work did not fit the changed folder and is kept in " + kept + " for you to copy from; do not run git or programs in there"
	}
	// An interrupted turn's work stays marked: the next turn brings it back, or
	// keeps it aside when the folder has changed by then.
	if b.walls.box.Copy != "" && !b.walls.box.Pending {
		if err := b.walls.box.Idle(); err != nil {
			return nil, err
		}
	}
	env := map[string]string{}
	for _, kv := range in.Env {
		if name, value, ok := strings.Cut(kv, "="); ok {
			env[name] = value
		}
	}
	b.walls.agent.Settings = b.walls.box.Settings("live")
	b.walls.agent.Rules.Dir = filepath.Join(b.walls.box.Work, rel)
	argv, inside, stop, err := b.walls.agent.Command(in.Backend, cfg.Command, cfg.Args, agent.Spec{Env: env, Model: cfg.Model})
	if err != nil {
		return nil, err
	}
	b.stop = stop
	cfg.Command, cfg.Args, cfg.Env = argv[0], argv[1:], inside
	if runtime.GOOS != "windows" { // where the sandbox passes none of them on
		cfg.Command, cfg.Args = "/usr/bin/env", append(unsetOthers(inside), argv...)
	}
	cfg.WorkingDir = filepath.Join(b.walls.box.Work, rel)
	if b.walls.box.Copy != "" {
		cfg.BeforeTurn, cfg.AfterTurn = b.beforeTurn, b.afterTurn
	}
	go b.keep()
	return b, nil
}

// unsetOthers are the env arguments that take this process's variables away
// from the agent, which would inherit them: they may hold the user's keys.
func unsetOthers(env []string) []string {
	var args []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if name != "" && !slices.ContainsFunc(env, func(kept string) bool { return strings.HasPrefix(kept, name+"=") }) {
			args = append(args, "-u", name)
		}
	}
	return args
}

// beforeTurn takes a new copy when the worktree changed since the last turn,
// say by the user. An agent started in the old one has to start again.
func (b *liveBox) beforeTurn() (bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.walls.box.Release() // of a turn that never ended
	next, err := raiseWalls(context.Background(), &b.rules, b.repo, b.top, b.mgr)
	if err != nil {
		return false, err
	}
	if next.box.Kept != "" && b.out {
		b.log.Warn("kept work that never came back", "path", next.box.Kept)
	}
	restart := next.box.Copy != b.walls.box.Copy
	if restart {
		sandbox.EndChildren()
	}
	b.walls, b.out = next, true
	return restart, nil
}

// afterTurn brings the turn's work back before anyone hears it ended, so
// what they then look at is there.
func (b *liveBox) afterTurn(end protocol.Message, send func(protocol.Message) error) error {
	if err := b.bringBack(); err != nil {
		b.log.Error("bring back isolated work", "err", err)
		_ = send(protocol.Message{Type: protocol.TypeError, Payload: protocol.ErrorPayload{Code: agent.CodeIsolation, Message: err.Error()}})
		end.Payload = protocol.TurnEndPayload{Status: "failed"}
	}
	return send(end)
}

func (b *liveBox) bringBack() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.out {
		return nil
	}
	if err := b.walls.bringBack(context.Background(), b.mgr); err != nil {
		return err
	}
	b.out = false
	return nil
}

// keep marks the box as in use, so it is not cleaned up under a session that
// stays open for days.
func (b *liveBox) keep() {
	ticker := time.NewTicker(6 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-b.quit:
			return
		case <-ticker.C:
			b.mu.Lock()
			err := b.walls.box.Touch()
			b.mu.Unlock()
			if err != nil {
				b.log.Warn("mark the isolated folder as in use", "err", err)
			}
		}
	}
}

// close ends the agent and takes back what a turn it cut short did.
func (b *liveBox) close() {
	if b == nil {
		return
	}
	close(b.quit)
	sandbox.EndChildren()
	if err := b.bringBack(); err != nil {
		b.log.Error("bring back isolated work", "err", err)
	}
	b.stop()
}
