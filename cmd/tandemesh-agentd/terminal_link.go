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
	"github.com/oklog/ulid/v2"
)

// A terminal streams over a WebSocket to the plane when it can: output goes
// out and input comes in as it happens. Without one (an older plane, or the
// socket dropped) it falls back to posting output and polling input, and
// keeps trying to get the socket back.

type terminalLinkFrame struct {
	Type    string `json:"type"` // output out; input, resize, close, output-ack in
	Receipt string `json:"receipt,omitempty"`
	Data    string `json:"data,omitempty"`
	Cols    int    `json:"cols,omitempty"`
	Rows    int    `json:"rows,omitempty"`
}

type terminalLink struct {
	c     *http.Client
	plane string
	id    string
	log   *slog.Logger

	mu       sync.Mutex
	conn     *websocket.Conn
	receipts bool
	ack      chan string
}

func newTerminalLink(c *http.Client, plane, id string, log *slog.Logger) *terminalLink {
	return &terminalLink{c: c, plane: plane, id: id, log: log, ack: make(chan string, 1)}
}

// stopGrace is how long output already on its way may still be confirmed
// once agentd stops.
const stopGrace = 2 * time.Second

// outlast is ctx for work that may finish within d after ctx ends.
func outlast(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	out, cancel := context.WithCancel(context.WithoutCancel(ctx))
	stop := context.AfterFunc(ctx, func() { time.AfterFunc(d, cancel) })
	return out, func() {
		stop()
		cancel()
	}
}

// sendOutput advances only after the plane has stored the chunk. Until
// then the PTY host can keep running in its bounded buffer. A failed socket
// receipt and HTTP retries all use the same id, even across a plane restart.
// Output on its way when ctx ends is still settled, within stopGrace: left
// open, the next agentd would send what the plane already has.
func (l *terminalLink) sendOutput(ctx context.Context, data string) error {
	frame := terminalLinkFrame{Type: "output", Data: data, Receipt: ulid.Make().String()}
	backoff := 250 * time.Millisecond
	settle, done := outlast(ctx, stopGrace)
	defer done()
	for ctx.Err() == nil {
		l.mu.Lock()
		conn, receipts := l.conn, l.receipts
		l.mu.Unlock()
		if conn != nil && receipts {
			if err := l.sendAndWait(ctx, conn, frame); err == nil {
				return nil
			}
			l.drop(conn)
		}
		// Old planes support the HTTP response but not deduplication or socket
		// receipts. Do not mistake a successful socket write for storage.
		// When ctx ended the socket went with it, and this asks again.
		err := terminalOutput(settle, l.c, l.plane, l.id, frame)
		if err == nil || errors.Is(err, errTerminalClosed) {
			return err
		}
		l.log.Debug("retry terminal output", "terminal", l.id, "err", err)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(backoff):
			backoff = min(backoff*2, 5*time.Second)
		}
	}
	return ctx.Err()
}

func (l *terminalLink) sendAndWait(ctx context.Context, conn *websocket.Conn, frame terminalLinkFrame) error {
	raw, err := json.Marshal(frame)
	if err != nil {
		return err
	}
	wctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := conn.Write(wctx, websocket.MessageText, raw); err != nil {
		return err
	}
	for {
		select {
		case <-wctx.Done():
			return wctx.Err()
		case id := <-l.ack:
			if id == frame.Receipt {
				return nil
			}
		}
	}
}

func (l *terminalLink) drop(conn *websocket.Conn) {
	l.mu.Lock()
	if l.conn == conn {
		l.conn = nil
		l.receipts = false
	}
	l.mu.Unlock()
	_ = conn.CloseNow()
}

var errTerminalClosed = errors.New("terminal closed")

func terminalSocketURL(plane, id string) string {
	return websocketURL(terminalURL(plane, id, "ws"))
}

func websocketURL(u string) string {
	if rest, ok := strings.CutPrefix(u, "https://"); ok {
		return "wss://" + rest
	}
	if rest, ok := strings.CutPrefix(u, "http://"); ok {
		return "ws://" + rest
	}
	return u
}

func (l *terminalLink) dial(ctx context.Context) (*websocket.Conn, bool, error) {
	// The handshake goes through the plane client for its credentials; the
	// socket outlives any request timeout, so that one is dropped.
	hc := *l.c
	hc.Timeout = 0
	dctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	conn, resp, err := websocket.Dial(dctx, terminalSocketURL(l.plane, l.id), &websocket.DialOptions{HTTPClient: &hc})
	if resp != nil && resp.StatusCode == http.StatusGone {
		return nil, false, errTerminalClosed
	}
	if err != nil {
		return nil, false, err
	}
	conn.SetReadLimit(1 << 20)
	return conn, resp.Header.Get("X-Tandemesh-Terminal-Receipts") == "1", nil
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
		conn, receipts, err := l.dial(ctx)
		if errors.Is(err, errTerminalClosed) {
			_ = sess.Close()
			return
		}
		if err == nil {
			backoff = 2 * time.Second
			l.mu.Lock()
			l.conn = conn
			l.receipts = receipts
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
		case "output-ack":
			select {
			case l.ack <- f.Receipt:
			default:
			}
		case "input":
			if err := write([]byte(f.Data)); err != nil {
				// The local output follower can be replaced during replay. Never
				// resend ambiguous input or close the shell because it was cut off.
				l.log.Debug("terminal input not confirmed", "terminal", l.id, "err", err)
				return false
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
					l.log.Debug("terminal input not confirmed", "terminal", l.id, "err", err)
					return false
				}
			}
		}
	}
}
