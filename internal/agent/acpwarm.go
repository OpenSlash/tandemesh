package agent

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/OpenSlash/agent-bridge/acp"

	"github.com/OpenSlash/tandemesh/internal/sandbox"
)

// A chat session's agent process is kept between its turns, so the next
// message does not pay for a new process, initialize, session/load and MCP
// startup. Each turn is still its own run with its own events and result.
const (
	warmIdle   = 10 * time.Minute
	warmMaxAge = time.Hour // well inside the assistant token's lifetime
	warmMax    = 4
)

// acpConn is one agent process with its session open.
type acpConn struct {
	gate       *codexGate // nil unless the agent asks through a hook
	cmd        *exec.Cmd
	isolated   bool
	cancel     context.CancelFunc
	client     *acp.Client
	stderr     *syncBuffer
	negotiated int
	caps       acp.Capabilities
	sessionID  string
	workdir    string
	print      string
	started    time.Time
	models     sessionModels
	stopOnce   sync.Once
}

func (c *acpConn) stop() {
	c.stopOnce.Do(func() {
		if c.isolated {
			_ = sandbox.KillTree(c.cmd) // fails only when it already ended
		}
		c.cancel()
		_ = c.cmd.Process.Kill()
		_ = c.cmd.Wait()
	})
}

func (c *acpConn) exited() bool {
	select {
	case <-c.client.Done():
		return true
	default:
		return false
	}
}

// warmKey names the chat a run belongs to, and print what the process was
// started with. A run outside a chat, or one resuming an interrupted
// attempt, gets a process of its own.
func (a *ACP) warmKey(spec Spec) (key, print string) {
	if spec.ChatID == "" || spec.Resume {
		return "", ""
	}
	env := make([]string, 0, len(spec.Env))
	for k, v := range spec.Env {
		env = append(env, k+"="+v)
	}
	sort.Strings(env)
	// Headers carry a token reissued every lease; the server is the same.
	mcp := make([]string, 0, len(spec.MCPServers))
	for _, s := range spec.MCPServers {
		mcp = append(mcp, s.Name+" "+s.URL+" "+s.Command)
	}
	sort.Strings(mcp)
	key = a.cfg.Command + "\x00" + strings.Join(a.cfg.Args, "\x00") + "\x00" + spec.ChatID
	model := "" // a session changes it in place
	if spec.Isolation != nil {
		model = spec.Model // part of what the process was started with
	}
	asks := "" // the hook is part of what the process was started with
	if asksThroughHook(spec) {
		asks = fmt.Sprint("asks ", shellStandsFor(spec.AskTools))
	}
	print = strings.Join([]string{asks, spec.Workdir, spec.Backend, model, spec.Reasoning, strings.Join(env, "\x01"), strings.Join(mcp, "\x01"), spec.Isolation.print()}, "\x00")
	return key, print
}

type warmEntry struct {
	conn  *acpConn
	timer *time.Timer
}

type warmPool struct {
	mu    sync.Mutex
	conns map[string]*warmEntry
}

var warm = &warmPool{conns: map[string]*warmEntry{}}

// take hands out the chat's process when it still fits the run: started the
// same way, on the backend session the plane asks for, and alive.
func (p *warmPool) take(key, print, sessionID string) *acpConn {
	if key == "" {
		return nil
	}
	p.mu.Lock()
	e := p.conns[key]
	delete(p.conns, key)
	p.mu.Unlock()
	if e == nil {
		return nil
	}
	e.timer.Stop()
	c := e.conn
	if c.print != print || (sessionID != "" && sessionID != c.sessionID) || c.exited() || time.Since(c.started) > warmMaxAge {
		go c.stop()
		return nil
	}
	return c
}

func (p *warmPool) put(key string, c *acpConn) {
	if key == "" || c.exited() || time.Since(c.started) > warmMaxAge {
		c.stop()
		return
	}
	var drop []*acpConn
	p.mu.Lock()
	if old := p.conns[key]; old != nil {
		old.timer.Stop()
		drop = append(drop, old.conn)
	}
	e := &warmEntry{conn: c}
	e.timer = time.AfterFunc(warmIdle, func() {
		p.mu.Lock()
		if p.conns[key] == e {
			delete(p.conns, key)
		}
		p.mu.Unlock()
		c.stop()
	})
	p.conns[key] = e
	for len(p.conns) > warmMax {
		oldest := ""
		for k, v := range p.conns {
			if oldest == "" || v.conn.started.Before(p.conns[oldest].conn.started) {
				oldest = k
			}
		}
		p.conns[oldest].timer.Stop()
		drop = append(drop, p.conns[oldest].conn)
		delete(p.conns, oldest)
	}
	p.mu.Unlock()
	for _, c := range drop {
		go c.stop()
	}
}

// CloseWarm stops every kept process; agentd calls it on the way out.
func CloseWarm() {
	warm.mu.Lock()
	conns := warm.conns
	warm.conns = map[string]*warmEntry{}
	warm.mu.Unlock()
	var wg sync.WaitGroup
	for _, e := range conns {
		e.timer.Stop()
		wg.Add(1)
		go func(c *acpConn) { defer wg.Done(); c.stop() }(e.conn)
	}
	wg.Wait()
}

// syncBuffer collects a process's stderr while a run may read it.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.buf.Len() > 64<<10 {
		b.buf.Reset()
	}
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func (b *syncBuffer) Reset() {
	b.mu.Lock()
	b.buf.Reset()
	b.mu.Unlock()
}
