package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// previewSpare is how many connections wait at the plane for a browser. A
// page asks for several files at once, and each used one is replaced.
const previewSpare = 6

// previews carry a preview's connections from the plane to a local port.
// The machine opens them, as the plane may not be able to reach it.
type previews struct {
	c     *http.Client
	plane string
	log   *slog.Logger

	mu   sync.Mutex
	open map[string]bool
}

func newPreviews(c *http.Client, plane string, log *slog.Logger) *previews {
	return &previews{c: c, plane: plane, log: log, open: map[string]bool{}}
}

// start offers connections for a preview until the plane has closed it.
func (p *previews) start(ctx context.Context, payload json.RawMessage) error {
	var req domain.PreviewOpenRequest
	if err := json.Unmarshal(payload, &req); err != nil {
		return fmt.Errorf("decode preview: %w", err)
	}
	conn, err := dialLocal(ctx, req.Port)
	if err != nil {
		return fmt.Errorf("nothing answers on port %d", req.Port)
	}
	_ = conn.Close() // only asked whether anything is there
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.open[req.ID] {
		return nil
	}
	p.open[req.ID] = true
	go func() {
		p.serve(ctx, req)
		p.mu.Lock()
		delete(p.open, req.ID)
		p.mu.Unlock()
	}()
	return nil
}

// dialLocal connects to a port of this machine only. Node listens on just
// one of the two loopback addresses, and which one differs.
func dialLocal(ctx context.Context, port int) (net.Conn, error) {
	d := net.Dialer{Timeout: 3 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err == nil {
		return conn, nil
	}
	if conn, err6 := d.DialContext(ctx, "tcp", net.JoinHostPort("::1", strconv.Itoa(port))); err6 == nil {
		return conn, nil
	}
	return nil, err
}

func (p *previews) serve(ctx context.Context, req domain.PreviewOpenRequest) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	spare := make(chan struct{}, previewSpare)
	for {
		select {
		case <-ctx.Done():
			return
		case spare <- struct{}{}:
		}
		go func() {
			var once sync.Once
			taken := func() { once.Do(func() { <-spare }) }
			defer taken()
			ws, gone, err := p.dial(ctx, req.ID)
			if gone {
				cancel()
				return
			}
			if err == nil {
				defer ws.CloseNow() //nolint:errcheck // done with it either way
				var used bool
				if used, err = p.carry(ctx, ws, req.Port, taken); used {
					return
				}
			}
			if err != nil && ctx.Err() == nil {
				p.log.Debug("preview connection", "preview", req.ID, "err", err)
				sleepCtx(ctx, 2*time.Second)
			}
		}()
	}
}

func (p *previews) dial(ctx context.Context, id string) (ws *websocket.Conn, gone bool, err error) {
	// As for terminals: the handshake needs the client's credentials, not
	// its request timeout.
	hc := *p.c
	hc.Timeout = 0
	dctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	ws, resp, err := websocket.Dial(dctx, websocketURL(p.plane+"/api/v1/agentd/previews/"+id+"/ws"), &websocket.DialOptions{HTTPClient: &hc})
	// 403: machineAuth finds no such preview of this machine.
	gone = resp != nil && (resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusForbidden)
	return ws, gone, err
}

// carry waits until the plane uses the connection, then joins it to the port.
func (p *previews) carry(ctx context.Context, ws *websocket.Conn, port int, taken func()) (used bool, err error) {
	if _, _, err := ws.Read(ctx); err != nil {
		return false, err
	}
	taken()
	local, err := dialLocal(ctx, port)
	if err != nil {
		return true, ws.Write(ctx, websocket.MessageText, []byte(err.Error()))
	}
	defer local.Close()
	if err := ws.Write(ctx, websocket.MessageText, []byte("ok")); err != nil {
		return true, err
	}
	remote := websocket.NetConn(ctx, ws, websocket.MessageBinary)
	defer remote.Close()
	done := make(chan struct{}, 2)
	join := func(dst io.Writer, src io.Reader) {
		_, _ = io.Copy(dst, src) // either side ending ends both
		done <- struct{}{}
	}
	go join(local, remote)
	go join(remote, local)
	<-done
	return true, nil
}
