package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/OpenSlash/tandemesh/internal/ptyhost"
)

// terminalHost is agentd's side of the resident terminal host (ADR 0008):
// shells live in the host, so they outlive agentd's restarts and upgrades.
type terminalHost struct {
	socket  string
	logPath string
	offsets *terminalOffsets
	log     *slog.Logger

	mu     sync.Mutex
	client *ptyhost.Client
	// inProcess is the fallback host when no host process starts.
	inProcess *ptyhost.Server
}

func newTerminalHost(statePath string, log *slog.Logger) *terminalHost {
	return &terminalHost{
		socket:  terminalHostSocket(statePath),
		logPath: strings.TrimSuffix(statePath, filepath.Ext(statePath)) + "-pty-host.log",
		offsets: loadTerminalOffsets(strings.TrimSuffix(statePath, filepath.Ext(statePath)) + "-terminals.json"),
		log:     log,
	}
}

// terminalHostSocket names the host's socket after agentd's state file, so
// each agentd on a machine (the desktop's, a service) has its own host and
// never reconciles another's shells. A Unix socket path is limited to about
// a hundred bytes; a longer one moves to the temporary directory.
func terminalHostSocket(statePath string) string {
	path := strings.TrimSuffix(statePath, filepath.Ext(statePath)) + "-pty.sock"
	if len(path) <= 100 {
		return path
	}
	sum := sha256.Sum256([]byte(path))
	return filepath.Join(os.TempDir(), "tandemesh-"+hex.EncodeToString(sum[:6])+".sock")
}

// running returns a client for a host that is already running, without
// starting one.
func (h *terminalHost) running() (ptyhost.Client, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.client != nil {
		return *h.client, true
	}
	c := ptyhost.Client{Path: h.socket, Version: version}
	if _, err := c.Hello(); err != nil {
		return c, false
	}
	return c, true
}

// ensure returns a client, starting the host on first use. A host left by
// an older agentd is replaced when it holds no running shell; with shells,
// it is kept, since replacing it would end them.
func (h *terminalHost) ensure() (ptyhost.Client, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.client != nil {
		// A host exits after ten idle minutes, or when stop-terminals ends
		// it; the next terminal then starts a new one.
		if h.inProcess != nil {
			return *h.client, nil
		}
		if _, err := h.client.Hello(); err == nil {
			return *h.client, nil
		}
		h.client = nil
	}
	c := ptyhost.Client{Path: h.socket, Version: version}
	if hello, err := c.Hello(); err == nil && hello.Version != version {
		if shells, err := c.List(); err == nil && runningShells(shells) == 0 {
			h.log.Info("replacing an idle terminal host from another version", "host", hello.Version)
			if err := c.Shutdown(); err != nil {
				h.log.Warn("stop old terminal host", "err", err)
			}
		}
	}
	exe, err := os.Executable()
	if err == nil {
		c, err = ptyhost.Ensure(h.socket, version, exe, "pty-host", "-socket", h.socket, "-log", h.logPath)
	}
	if err != nil {
		h.log.Warn("terminal host did not start; shells will end with agentd", "err", err)
		h.inProcess = &ptyhost.Server{Version: version, Log: h.log}
		c = ptyhost.Client{Version: version, Dial: h.inProcess.Pipe}
	}
	h.client = &c
	return c, nil
}

func runningShells(shells []ptyhost.Shell) int {
	n := 0
	for _, sh := range shells {
		if !sh.Exited {
			n++
		}
	}
	return n
}

// kept lists the shells a running host holds for terminals this agentd
// opened before it restarted. The plane keeps those terminals open.
func (h *terminalHost) kept() []ptyhost.Shell {
	c, ok := h.running()
	if !ok {
		return nil
	}
	shells, err := c.List()
	if err != nil {
		h.log.Warn("list terminal host shells", "err", err)
		return nil
	}
	return shells
}

// dropOld ends the shells of a terminal's earlier starts: it was closed and
// reopened while no agentd was there to end them.
func (h *terminalHost) dropOld(ctx context.Context, c ptyhost.Client, t terminalLease) {
	for range 30 {
		shells, err := c.List()
		if err != nil {
			h.log.Debug("list a terminal's old shells", "terminal", t.ID, "err", err)
			return
		}
		left := false
		for _, sh := range shells {
			old := leaseOf(sh.ID)
			if old.ID != t.ID || !t.newerThan(old) {
				continue
			}
			left = true
			// Ends it first, and lets go of it once it has ended.
			if err := c.Forget(sh.ID); err != nil {
				h.log.Debug("end a terminal's old shell", "terminal", sh.ID, "err", err)
			}
		}
		if !left {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(100 * time.Millisecond):
		}
	}
	h.log.Warn("a terminal's old shell does not end", "terminal", t.ID)
}

func keptIDs(shells []ptyhost.Shell) []string {
	ids := []string{}
	for _, sh := range shells {
		if !sh.Exited {
			ids = append(ids, leaseOf(sh.ID).ID)
		}
	}
	return ids
}

// terminalOffsets remembers, per terminal, the offset of the last output
// relayed to the plane, so a restarted agentd resumes where it stopped.
// It is saved at most twice a second; a crash in between repeats at most
// that much output.
type terminalOffsets struct {
	path  string
	mu    sync.Mutex
	m     map[string]int64
	dirty bool
}

func loadTerminalOffsets(path string) *terminalOffsets {
	o := &terminalOffsets{path: path, m: map[string]int64{}}
	if raw, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(raw, &o.m); err != nil {
			o.m = map[string]int64{}
		}
	}
	return o
}

func (o *terminalOffsets) get(id string) (int64, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	v, ok := o.m[id]
	return v, ok
}

func (o *terminalOffsets) set(id string, offset int64) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.m[id] != offset {
		o.m[id] = offset
		o.dirty = true
	}
}

func (o *terminalOffsets) forget(id string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if _, ok := o.m[id]; ok {
		delete(o.m, id)
		o.dirty = true
	}
}

// keepOnly drops offsets of shells the host no longer holds.
func (o *terminalOffsets) keepOnly(shells []ptyhost.Shell) {
	held := map[string]bool{}
	for _, sh := range shells {
		held[sh.ID] = true
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	for id := range o.m {
		if !held[id] {
			delete(o.m, id)
			o.dirty = true
		}
	}
}

func (o *terminalOffsets) save() error {
	o.mu.Lock()
	if !o.dirty || o.path == "" {
		o.mu.Unlock()
		return nil
	}
	raw, err := json.Marshal(o.m)
	o.dirty = false
	o.mu.Unlock()
	if err != nil {
		return err
	}
	tmp := o.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, o.path)
}

// saveLoop saves offsets until done, and once more after.
func (o *terminalOffsets) saveLoop(done <-chan struct{}, log *slog.Logger) {
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-done:
			if err := o.save(); err != nil {
				log.Warn("save terminal offsets", "err", err)
			}
			return
		case <-tick.C:
			if err := o.save(); err != nil {
				log.Warn("save terminal offsets", "err", err)
			}
		}
	}
}

// runPTYHost is "tandemesh-agentd pty-host": the host process itself.
func runPTYHost(args []string, stderr io.Writer) int {
	fs := flag.NewFlagSet("pty-host", flag.ContinueOnError)
	fs.SetOutput(stderr)
	socket := fs.String("socket", "", "socket to listen on")
	logPath := fs.String("log", "", "log file")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *socket == "" {
		fmt.Fprintln(stderr, "pty-host: -socket is required")
		return 2
	}
	var out io.Writer = io.Discard
	if *logPath != "" {
		if f, err := os.OpenFile(*logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600); err == nil {
			defer f.Close()
			out = f
		}
	}
	log := slog.New(slog.NewTextHandler(out, nil))
	ln, err := ptyhost.Listen(*socket)
	if err != nil {
		log.Error("listen", "err", err)
		return 1
	}
	log.Info("terminal host started", "version", version, "socket", *socket, "pid", os.Getpid())
	if err := (&ptyhost.Server{Version: version, Log: log}).Serve(ln); err != nil {
		log.Error("serve", "err", err)
		return 1
	}
	log.Info("terminal host stopped")
	return 0
}

// runTerminals is "tandemesh-agentd terminals": how many shells the host
// holds and in how many a program runs, for the desktop app to ask about
// before it quits. A shell that cannot tell counts as running one.
func runTerminals(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("terminals", flag.ContinueOnError)
	fs.SetOutput(stderr)
	statePath := fs.String("state", env("TANDEMESH_AGENTD_STATE", defaultStatePath()), "agentd's state file")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	shells, err := ptyhost.Client{Path: terminalHostSocket(*statePath), Version: version}.List()
	if err != nil && !errors.Is(err, ptyhost.ErrNoHost) {
		fmt.Fprintln(stderr, "terminals:", err)
		return 1
	}
	busy := 0
	for _, sh := range shells {
		if !sh.Exited && (sh.Busy == nil || *sh.Busy) {
			busy++
		}
	}
	if err := json.NewEncoder(stdout).Encode(map[string]int{"open": runningShells(shells), "busy": busy}); err != nil {
		fmt.Fprintln(stderr, "terminals:", err)
		return 1
	}
	return 0
}

// runStopTerminals is "tandemesh-agentd stop-terminals": it ends every
// shell, as quitting the desktop app does. A restart or an upgrade leaves
// them running.
func runStopTerminals(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("stop-terminals", flag.ContinueOnError)
	fs.SetOutput(stderr)
	statePath := fs.String("state", env("TANDEMESH_AGENTD_STATE", defaultStatePath()), "agentd's state file")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	c := ptyhost.Client{Path: terminalHostSocket(*statePath), Version: version}
	if err := c.Shutdown(); err != nil {
		if errors.Is(err, ptyhost.ErrNoHost) {
			fmt.Fprintln(stdout, "no terminals are running")
			return 0
		}
		fmt.Fprintln(stderr, "stop terminals:", err)
		return 1
	}
	fmt.Fprintln(stdout, "terminals stopped")
	return 0
}
