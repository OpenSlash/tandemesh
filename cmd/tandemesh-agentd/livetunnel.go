package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/OpenSlash/agent-bridge/protocol"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/live"
	"github.com/coder/websocket"
)

type tunnel struct {
	bridge *live.Bridge
	conn   *websocket.Conn
	mu     sync.Mutex
	log    *slog.Logger
}

func (t *tunnel) write(msg protocol.Message) error {
	data, err := json.Marshal(msg)
	if err != nil {
		// Not a frame the plane could read either.
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := t.conn.Write(ctx, websocket.MessageText, data); err != nil {
		t.log.Warn("plane tunnel write", "err", err)
		return err
	}
	return nil
}

// maxBacklog caps the frames kept while the plane is unreachable.
const maxBacklog = 2000

// relay hands the session's frames to the tunnel that is up and keeps the
// ones produced while none is. A reconnect then sends only what the plane
// missed; replaying the whole history would repeat the transcript the plane
// stores.
type relay struct {
	mu      sync.Mutex
	tunnel  *tunnel
	backlog []protocol.Message
}

func (r *relay) send(msg protocol.Message) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.tunnel != nil && r.tunnel.write(msg) == nil {
		return
	}
	r.tunnel = nil
	r.backlog = append(r.backlog, msg)
	if len(r.backlog) > maxBacklog {
		r.backlog = r.backlog[len(r.backlog)-maxBacklog:]
	}
}

// attach flushes the backlog to a new tunnel and routes frames to it.
func (r *relay) attach(t *tunnel) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i, msg := range r.backlog {
		if t.write(msg) != nil {
			r.backlog = r.backlog[i:]
			return
		}
	}
	r.backlog = nil
	r.tunnel = t
}

func (r *relay) detach(t *tunnel) {
	r.mu.Lock()
	if r.tunnel == t {
		r.tunnel = nil
	}
	r.mu.Unlock()
}

// tunnelCredentials authenticate the tunnel: the machine token of the agentd
// that started this host, and the local token of a desktop-managed plane.
type tunnelCredentials struct {
	machine, local string
}

func (c tunnelCredentials) header() http.Header {
	h := http.Header{}
	if c.machine != "" {
		h.Set("X-Tandemesh-Machine-Token", c.machine)
	}
	if c.local != "" {
		h.Set("Authorization", "Bearer "+c.local)
	}
	return h
}

// liveConnectedLog is logged once the tunnel is up; agentd waits for it to
// know the host started.
const liveConnectedLog = "plane tunnel connected"

func tunnelURL(plane, hostID, hostName, runtime, runtimeSession, conversationID string) (string, error) {
	base, err := url.Parse(strings.TrimRight(plane, "/"))
	if err != nil {
		return "", err
	}
	switch base.Scheme {
	case "https":
		base.Scheme = "wss"
	case "http", "":
		base.Scheme = "ws"
	}
	base.Path = strings.TrimRight(base.Path, "/") + "/api/v1/agentd/live/tunnel"
	query := base.Query()
	query.Set("host_id", hostID)
	if hostName != "" {
		query.Set("name", hostName)
	}
	if runtime != "" {
		query.Set("runtime", runtime)
	}
	if runtimeSession != "" {
		query.Set("runtime_session", runtimeSession)
	}
	if conversationID != "" {
		query.Set("conversation_id", conversationID)
	}
	base.RawQuery = query.Encode()
	return base.String(), nil
}

// runTunnel keeps one outbound WebSocket to the Tandemesh plane and relays
// protocol frames between the local agent and plane-attached clients.
func runTunnel(ctx context.Context, bridge *live.Bridge, plane string, creds tunnelCredentials, hostID, hostName, conversationID string, log *slog.Logger) error {
	// Frames from before the first connection, such as the keepalive that
	// carries the runtime session id, go out once the tunnel is up.
	out := &relay{backlog: bridge.History()}
	bridge.SetExternalSink(out.send)
	defer bridge.SetExternalSink(nil)
	delay := time.Second
	for {
		if ctx.Err() != nil {
			return nil
		}
		target, err := tunnelURL(plane, hostID, hostName, bridge.Runtime(), "", conversationID)
		if err != nil {
			return err
		}
		conn, _, err := websocket.Dial(ctx, target, &websocket.DialOptions{HTTPHeader: creds.header()})
		if err != nil {
			log.Warn("plane tunnel dial", "url", target, "err", err)
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(delay):
			}
			if delay < 30*time.Second {
				delay *= 2
			}
			continue
		}
		delay = time.Second
		conn.SetReadLimit(domain.LiveFrameLimit)
		t := &tunnel{bridge: bridge, conn: conn, log: log}
		out.attach(t)
		log.Info(liveConnectedLog, "plane", plane, "host", hostID)
		heartbeat := make(chan struct{})
		go func() {
			ticker := time.NewTicker(5 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-heartbeat:
					return
				case <-ticker.C:
					_ = t.write(protocol.Message{
						Type:    protocol.TypeControl,
						Payload: map[string]any{"action": "heartbeat"},
					})
				}
			}
		}()

		for {
			_, data, err := conn.Read(ctx)
			if err != nil {
				log.Warn("plane tunnel read", "err", err)
				break
			}
			var msg protocol.Message
			if err := json.Unmarshal(data, &msg); err != nil {
				continue
			}
			if msg.Type == protocol.TypeControl {
				payload, _ := msg.Payload.(map[string]any)
				if action, _ := payload["action"].(string); action == "shutdown" {
					log.Info("plane requested shutdown", "host", hostID)
					_ = conn.Close(websocket.StatusNormalClosure, "shutdown")
					return nil
				}
			}
			if err := bridge.HandleMessage(msg); err != nil {
				log.Warn("plane tunnel handle", "err", err)
			}
		}
		close(heartbeat)
		out.detach(t)
		_ = conn.Close(websocket.StatusNormalClosure, "reconnect")
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(delay):
		}
	}
}
