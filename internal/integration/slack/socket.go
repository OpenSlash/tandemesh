package slack

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// Socket Mode delivers card presses over a WebSocket the plane opens, so a
// plane without a public URL still receives them. It needs an app-level
// token (xapp-…) with connections:write, which Slack only issues by hand.

func appToken(cred integration.Credential) string {
	return strings.TrimSpace(cred.Fields["appToken"])
}

// CanListen implements integration.Listener.
func (a *Adapter) CanListen(cred integration.Credential) bool {
	return strings.HasPrefix(appToken(cred), "xapp-") && cred.AccessToken != ""
}

type socketEnvelope struct {
	Type       string          `json:"type"`
	EnvelopeID string          `json:"envelope_id"`
	Reason     string          `json:"reason"`
	Payload    json.RawMessage `json:"payload"`
}

type blockActions struct {
	Type string `json:"type"`
	User struct {
		ID       string `json:"id"`
		Username string `json:"username"`
		Name     string `json:"name"`
	} `json:"user"`
	Container struct {
		ChannelID string `json:"channel_id"`
		MessageTS string `json:"message_ts"`
	} `json:"container"`
	Actions []struct {
		ActionID string `json:"action_id"`
		Value    string `json:"value"`
	} `json:"actions"`
}

// Listen implements integration.Listener. It returns when Slack asks for a
// reconnect, the connection drops or ctx ends.
func (a *Adapter) Listen(ctx context.Context, cred integration.Credential, handle func(context.Context, integration.ChatAction) string) error {
	endpoint, err := a.openConnection(ctx, appToken(cred))
	if err != nil {
		return err
	}
	conn, _, err := websocket.Dial(ctx, endpoint, nil)
	if err != nil {
		return fmt.Errorf("slack socket: %w", err)
	}
	defer conn.CloseNow()
	conn.SetReadLimit(1 << 20)
	parent := ctx
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// A silent peer (sleep, network change) would otherwise block reads forever.
	go func() {
		tick := time.NewTicker(30 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				pingCtx, done := context.WithTimeout(ctx, 10*time.Second)
				err := conn.Ping(pingCtx)
				done()
				if err != nil {
					cancel()
					return
				}
			}
		}
	}()
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			if parent.Err() != nil {
				return parent.Err()
			}
			return fmt.Errorf("slack socket: %w", err)
		}
		var env socketEnvelope
		if err := json.Unmarshal(data, &env); err != nil {
			continue
		}
		if env.Type == "disconnect" {
			_ = conn.Close(websocket.StatusNormalClosure, "")
			return nil
		}
		if env.EnvelopeID == "" {
			continue
		}
		// Slack retries an envelope that is not acknowledged within 3s.
		ack, _ := json.Marshal(map[string]string{"envelope_id": env.EnvelopeID})
		if err := conn.Write(ctx, websocket.MessageText, ack); err != nil {
			return fmt.Errorf("slack socket ack: %w", err)
		}
		if env.Type == "interactive" {
			go a.handlePress(ctx, cred, env.Payload, handle)
		}
	}
}

func (a *Adapter) handlePress(ctx context.Context, cred integration.Credential, raw json.RawMessage, handle func(context.Context, integration.ChatAction) string) {
	var p blockActions
	if err := json.Unmarshal(raw, &p); err != nil || p.Type != "block_actions" {
		return
	}
	user := p.User.Username
	if user == "" {
		user = p.User.Name
	}
	if user == "" {
		user = p.User.ID
	}
	for _, act := range p.Actions {
		decision := ""
		switch act.ActionID {
		case integration.ActionApprove:
			decision = "approved"
		case integration.ActionDeny:
			decision = "denied"
		default:
			continue
		}
		text := handle(ctx, integration.ChatAction{ApprovalID: act.Value, Decision: decision, User: user})
		if text != "" && p.Container.ChannelID != "" && p.Container.MessageTS != "" {
			_ = a.Update(ctx, cred, p.Container.ChannelID+":"+p.Container.MessageTS, integration.ChatMessage{Text: text})
		}
		return
	}
}

func (a *Adapter) openConnection(ctx context.Context, token string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL()+"/apps.connections.open", bytes.NewReader(nil))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := a.client().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var out struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
		URL   string `json:"url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("slack apps.connections.open: %w", err)
	}
	if !out.OK || out.URL == "" {
		return "", fmt.Errorf("slack apps.connections.open: %s", out.Error)
	}
	return out.URL, nil
}
