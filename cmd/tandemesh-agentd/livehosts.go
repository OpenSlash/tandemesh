package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// liveStartTimeout bounds how long a live-start job waits for the session
// to reach the plane. Codex can take over 20 seconds to start a thread. It
// stays well under the plane's 60-second wait, which also covers a late
// claim, so this error and its log arrive first.
const liveStartTimeout = 40 * time.Second

// liveHosts runs the sessions behind live conversations on this machine.
// Each is a child `tandemesh-agentd live` process, so closing one can take
// its whole process tree down and a crash stays contained.
type liveHosts struct {
	plane        string
	localToken   string
	machineToken string
	runtimes     *runtimeHost
	log          *slog.Logger

	mu    sync.Mutex
	procs map[string]*liveProc
}

type liveProc struct {
	cmd  *exec.Cmd
	done chan struct{}
}

func newLiveHosts(plane, localToken, machineToken string, runtimes *runtimeHost, log *slog.Logger) *liveHosts {
	return &liveHosts{plane: plane, localToken: localToken, machineToken: machineToken, runtimes: runtimes, log: log, procs: map[string]*liveProc{}}
}

// start launches a session and waits until it reaches the plane, so a
// failure comes back with the agent's own output.
func (l *liveHosts) start(raw json.RawMessage) error {
	var req domain.LiveStart
	if err := json.Unmarshal(raw, &req); err != nil {
		return fmt.Errorf("decode live start: %w", err)
	}
	var launcherEnv []string
	if strings.TrimSpace(req.Command) == "" && req.Runtime != "" {
		spec, ok := l.runtimes.launcher(req.Runtime)
		if !ok {
			return fmt.Errorf("%s is not ready on this machine", req.Runtime)
		}
		req.Command, req.Args, launcherEnv = spec.Command, spec.Args, spec.Env
	}
	if req.HostID == "" || strings.TrimSpace(req.Command) == "" {
		return errors.New("live start needs a host id and a command or runtime")
	}
	if req.CWD == "" {
		// ACP agents need an absolute folder; the plane cannot know this
		// machine's home.
		if home, err := os.UserHomeDir(); err == nil {
			req.CWD = home
		}
	}
	if req.CWD != "" {
		if info, err := os.Stat(req.CWD); err != nil || !info.IsDir() {
			return fmt.Errorf("folder %s does not exist on this machine", req.CWD)
		}
	}
	self, err := os.Executable()
	if err != nil {
		return fmt.Errorf("find agentd: %w", err)
	}
	args := []string{"live",
		"-plane", l.plane,
		"-host-id", req.HostID,
		"-host-name", strings.TrimSpace(req.Name),
		"-conversation-id", req.ConversationID,
		"-transport", strings.TrimSpace(req.Transport),
		"-command", strings.TrimSpace(req.Command),
		"-cwd", req.CWD,
	}
	if len(req.Args) > 0 {
		args = append(args, "-args", strings.Join(req.Args, " "))
	}
	if req.SandboxMode != "" {
		args = append(args, "-sandbox", req.SandboxMode)
	}
	if req.Thread != "" {
		args = append(args, "-thread", req.Thread, "-resume")
	}
	cmd := exec.Command(self, args...)
	// Managed conversations start a fresh Codex thread rather than adopt one
	// an interactive CLI may still own.
	cmd.Env = append(environmentForAgent(),
		"AGENT_BRIDGE_CODEX_NO_ADOPT=1",
		liveMachineTokenEnv+"="+l.machineToken,
		liveLocalTokenEnv+"="+l.localToken,
	)
	cmd.Env = append(cmd.Env, launcherEnv...)
	if req.SandboxMode != "" {
		// DSH ACP reads its sandbox policy from the environment during boot.
		cmd.Env = append(cmd.Env, "DSH_PERMISSION_MODE="+req.SandboxMode)
	}
	cmd.Dir = req.CWD
	isolateProcess(cmd)
	out := &liveOutput{connected: make(chan struct{})}
	cmd.Stdout = io.MultiWriter(os.Stderr, out)
	cmd.Stderr = io.MultiWriter(os.Stderr, out)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start live session: %w", err)
	}
	proc := &liveProc{cmd: cmd, done: make(chan struct{})}
	l.mu.Lock()
	l.procs[req.HostID] = proc
	l.mu.Unlock()
	go func() {
		_ = cmd.Wait()
		close(proc.done)
		l.mu.Lock()
		if l.procs[req.HostID] == proc {
			delete(l.procs, req.HostID)
		}
		l.mu.Unlock()
	}()

	select {
	case <-out.connected:
		l.log.Info("live session started", "host", req.HostID, "command", req.Command)
		return nil
	case <-proc.done:
		return fmt.Errorf("live session exited: %s", out.tail(800))
	case <-time.After(liveStartTimeout):
		l.kill(proc)
		return fmt.Errorf("live session did not reach the plane: %s", out.tail(800))
	}
}

// stop ends a session. The plane has already asked it to shut down over the
// tunnel; this is the fallback for one that does not exit.
func (l *liveHosts) stop(raw json.RawMessage) error {
	var req domain.LiveStop
	if err := json.Unmarshal(raw, &req); err != nil {
		return fmt.Errorf("decode live stop: %w", err)
	}
	l.mu.Lock()
	proc := l.procs[req.HostID]
	l.mu.Unlock()
	if proc == nil {
		return nil
	}
	// Waiting would hold up the other machine jobs.
	go func() {
		select {
		case <-proc.done:
		case <-time.After(5 * time.Second):
			l.kill(proc)
		}
	}()
	return nil
}

// stopAll ends every session when agentd stops. Each runs in its own process
// group, so the signal agentd got never reaches it: left alone, it would keep
// redialing the plane and keep its Codex thread locked, and the conversation
// could not resume on the next launch.
func (l *liveHosts) stopAll() {
	l.mu.Lock()
	procs := make([]*liveProc, 0, len(l.procs))
	for _, proc := range l.procs {
		procs = append(procs, proc)
	}
	l.mu.Unlock()
	var wg sync.WaitGroup
	for _, proc := range procs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			l.kill(proc)
		}()
	}
	wg.Wait()
}

func (l *liveHosts) kill(proc *liveProc) {
	killProcessTree(proc.cmd)
	select {
	case <-proc.done:
	case <-time.After(5 * time.Second):
	}
}

// liveOutput keeps a session's output for error reports and signals once
// the session says it reached the plane.
type liveOutput struct {
	mu        sync.Mutex
	buf       strings.Builder
	connected chan struct{}
	seen      bool
}

func (o *liveOutput) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.buf.Write(p)
	if !o.seen && strings.Contains(o.buf.String(), liveConnectedLog) {
		o.seen = true
		close(o.connected)
	}
	// Only the tail is ever reported; a long session must not grow it.
	if o.buf.Len() > 64<<10 {
		rest := o.buf.String()[o.buf.Len()-16<<10:]
		o.buf.Reset()
		o.buf.WriteString(rest)
	}
	return len(p), nil
}

func (o *liveOutput) tail(limit int) string {
	o.mu.Lock()
	defer o.mu.Unlock()
	text := strings.TrimSpace(o.buf.String())
	if len(text) > limit {
		text = text[len(text)-limit:]
	}
	if text == "" {
		return "no output"
	}
	return text
}
