package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/OpenSlash/agent-bridge/protocol"
	"github.com/OpenSlash/tandemesh/internal/live"
	"github.com/coder/websocket"
)

type tunnel struct {
	bridge *live.Bridge
	conn   *websocket.Conn
	mu     sync.Mutex
	log    *slog.Logger
}

func (t *tunnel) write(msg protocol.Message) {
	data, err := json.Marshal(msg)
	if err != nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := t.conn.Write(ctx, websocket.MessageText, data); err != nil {
		t.log.Warn("plane tunnel write", "err", err)
	}
}

func tunnelURL(plane, token, hostID, hostName, runtime, runtimeSession, conversationID string) (string, error) {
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
	base.Path = strings.TrimRight(base.Path, "/") + "/api/v1/live/tunnel"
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
	if token != "" {
		query.Set("token", token)
	}
	base.RawQuery = query.Encode()
	return base.String(), nil
}

// runTunnel keeps one outbound WebSocket to the Tandemesh plane and relays
// protocol frames between the local agent and plane-attached clients.
func runTunnel(ctx context.Context, bridge *live.Bridge, plane, token, hostID, hostName, conversationID string, log *slog.Logger) error {
	delay := time.Second
	for {
		if ctx.Err() != nil {
			return nil
		}
		target, err := tunnelURL(plane, token, hostID, hostName, bridge.Runtime(), "", conversationID)
		if err != nil {
			return err
		}
		conn, _, err := websocket.Dial(ctx, target, nil)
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
		t := &tunnel{bridge: bridge, conn: conn, log: log}
		bridge.SetExternalSink(t.write)
		// Replay history so a plane that attached later still receives the
		// initial keepalive (runtime session id).
		for _, message := range bridge.History() {
			t.write(message)
		}
		log.Info("plane tunnel connected", "plane", plane, "host", hostID)
		heartbeat := make(chan struct{})
		go func() {
			ticker := time.NewTicker(5 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-heartbeat:
					return
				case <-ticker.C:
					t.write(protocol.Message{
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
		bridge.SetExternalSink(nil)
		_ = conn.Close(websocket.StatusNormalClosure, "reconnect")
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(delay):
		}
	}
}
