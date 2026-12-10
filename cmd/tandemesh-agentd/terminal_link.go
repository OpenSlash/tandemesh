package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// A terminal streams over a WebSocket to the plane when it can: output goes
// out and input comes in as it happens. Without one (an older plane, or the
// socket dropped) it falls back to posting output and polling input, and
// keeps trying to get the socket back.

type terminalLinkFrame struct {
	Type string `json:"type"` // output out; input, resize, close in
	Data string `json:"data,omitempty"`
	Cols int    `json:"cols,omitempty"`
	Rows int    `json:"rows,omitempty"`
}

type terminalLink struct {
	c     *http.Client
	plane string
	id    string
	log   *slog.Logger

	mu   sync.Mutex
	conn *websocket.Conn
}

func newTerminalLink(c *http.Client, plane, id string, log *slog.Logger) *terminalLink {
	return &terminalLink{c: c, plane: plane, id: id, log: log}
}

// sendOutput passes PTY output to the plane, over the socket when it is up.
func (l *terminalLink) sendOutput(ctx context.Context, data string) {
	l.mu.Lock()
	conn := l.conn
	l.mu.Unlock()
	if conn != nil {
		raw, err := json.Marshal(terminalLinkFrame{Type: "output", Data: data})
		if err == nil {
			wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err = conn.Write(wctx, websocket.MessageText, raw)
			cancel()
			if err == nil {
				return
			}
		}
		l.log.Debug("terminal socket write", "terminal", l.id, "err", err)
		l.drop(conn)
	}
	terminalOutput(ctx, l.c, l.plane, l.id, data)
}

func (l *terminalLink) drop(conn *websocket.Conn) {
	l.mu.Lock()
	if l.conn == conn {
		l.conn = nil
	}
	l.mu.Unlock()
	_ = conn.CloseNow()
}

var errTerminalClosed = errors.New("terminal closed")

func terminalSocketURL(plane, id string) string {
	u := strings.TrimRight(plane, "/") + "/api/v1/agentd/terminals/" + id + "/ws"
	if rest, ok := strings.CutPrefix(u, "https://"); ok {
		return "wss://" + rest
	}
	if rest, ok := strings.CutPrefix(u, "http://"); ok {
		return "ws://" + rest
	}
	return u
}

func (l *terminalLink) dial(ctx context.Context) (*websocket.Conn, error) {
	// The handshake goes through the plane client for its credentials; the
	// socket outlives any request timeout, so that one is dropped.
	hc := *l.c
	hc.Timeout = 0
	dctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	conn, resp, err := websocket.Dial(dctx, terminalSocketURL(l.plane, l.id), &websocket.DialOptions{HTTPClient: &hc})
	if resp != nil && resp.StatusCode == http.StatusGone {
		return nil, errTerminalClosed
	}
	if err != nil {
		return nil, err
	}
	conn.SetReadLimit(1 << 20)
	return conn, nil
}

// serveInput feeds the PTY until ctx ends or the plane closes the terminal:
// from the socket while it is up, from polling while it is not.
// terminalShell is what the plane can do to a terminal's shell.
type terminalShell interface {
	Resize(cols, rows uint16) error
	Close() error
	CloseIfIdle() error
}

func (l *terminalLink) serveInput(ctx context.Context, sess terminalShell, size terminalSize, write func([]byte) error) {
	resize := func(cols, rows int) {
		if cols <= 0 || rows <= 0 || (cols == size.cols && rows == size.rows) {
			return
		}
		if err := sess.Resize(uint16(cols), uint16(rows)); err != nil {
			l.log.Debug("terminal resize", "terminal", l.id, "err", err)
			return
		}
		size = terminalSize{cols, rows}
	}
	// The plane asks once, when the terminal's session is archived; a
	// program running then keeps the shell, and it stays until closed.
	asked := false
	idle := func() {
		if asked {
			return
		}
		asked = true
		if err := sess.CloseIfIdle(); err != nil {
			l.log.Debug("terminal close if idle", "terminal", l.id, "err", err)
		}
	}
	backoff := 2 * time.Second
	for ctx.Err() == nil {
		conn, err := l.dial(ctx)
		if errors.Is(err, errTerminalClosed) {
			_ = sess.Close()
			return
		}
		if err == nil {
			backoff = 2 * time.Second
			l.mu.Lock()
			l.conn = conn
			l.mu.Unlock()
			closed := l.readSocket(ctx, conn, resize, idle, write)
			l.drop(conn)
			if closed {
				_ = sess.Close()
				return
			}
			continue
		}
		l.log.Debug("terminal socket dial", "terminal", l.id, "err", err)
		// Poll until it is time to try the socket again.
		if l.pollFor(ctx, backoff, resize, idle, write) {
			_ = sess.Close()
			return
		}
		backoff = min(backoff*2, 30*time.Second)
	}
}

// readSocket applies frames from the plane and reports whether the plane
// closed the terminal.
func (l *terminalLink) readSocket(ctx context.Context, conn *websocket.Conn, resize func(int, int), idle func(), write func([]byte) error) bool {
	for {
		_, raw, err := conn.Read(ctx)
		if err != nil {
			return false
		}
		var f terminalLinkFrame
		if json.Unmarshal(raw, &f) != nil {
			continue
		}
		switch f.Type {
		case "input":
			if err := write([]byte(f.Data)); err != nil {
				return true
			}
		case "resize":
			resize(f.Cols, f.Rows)
		case "closeIfIdle":
			idle()
		case "close":
			return true
		}
	}
}

// pollFor polls input over HTTP for d and reports whether the plane closed
// the terminal.
func (l *terminalLink) pollFor(ctx context.Context, d time.Duration, resize func(int, int), idle func(), write func([]byte) error) bool {
	until := time.NewTimer(d)
	defer until.Stop()
	tick := time.NewTicker(300 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-until.C:
			return false
		case <-tick.C:
			poll, closed, err := terminalInputs(ctx, l.c, l.plane, l.id)
			if closed {
				return true
			}
			if err != nil {
				continue
			}
			resize(poll.Cols, poll.Rows)
			if poll.CloseIfIdle {
				idle()
			}
			for _, in := range poll.Inputs {
				if err := write([]byte(in.Data)); err != nil {
					return true
				}
			}
		}
	}
}
