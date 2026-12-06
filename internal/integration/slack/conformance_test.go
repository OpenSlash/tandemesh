package slack

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/coder/websocket"

	"github.com/OpenSlash/tandemesh/pkg/integration"
	"github.com/OpenSlash/tandemesh/pkg/integration/conformance"
)

func TestConformance(t *testing.T) {
	var mu sync.Mutex
	var sent []string
	var fake *httptest.Server
	fake = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/socket" {
			c, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			defer c.CloseNow()
			_ = c.Write(r.Context(), websocket.MessageText, []byte(`{"type":"hello"}`))
			_, _, _ = c.Read(r.Context())
			return
		}
		switch auth := r.Header.Get("Authorization"); {
		case r.URL.Path == "/apps.connections.open" && auth == "Bearer xapp-1":
			_, _ = w.Write([]byte(`{"ok":true,"url":"ws` + strings.TrimPrefix(fake.URL, "http") + `/socket"}`))
			return
		case auth != "Bearer xoxb-1":
			_, _ = w.Write([]byte(`{"ok":false,"error":"invalid_auth"}`))
			return
		}
		switch r.URL.Path {
		case "/auth.test":
			_, _ = w.Write([]byte(`{"ok":true}`))
		case "/chat.postMessage":
			var p struct {
				Channel string `json:"channel"`
				Text    string `json:"text"`
			}
			_ = json.NewDecoder(r.Body).Decode(&p)
			if p.Channel != "C1" {
				_, _ = w.Write([]byte(`{"ok":false,"error":"channel_not_found"}`))
				return
			}
			mu.Lock()
			sent = append(sent, p.Text)
			mu.Unlock()
			_, _ = w.Write([]byte(`{"ok":true,"channel":"C1","ts":"1.2"}`))
		default:
			t.Errorf("unexpected %s", r.URL.Path)
		}
	}))
	defer fake.Close()

	plugin := New()
	adapter := plugin.Chat.(*Adapter)
	adapter.BaseURL, adapter.HTTPClient = fake.URL, fake.Client()

	bot := integration.Credential{Provider: "slack", AccessToken: "xoxb-1"}
	withChannel := bot
	withChannel.Fields = map[string]string{"channel": "C1"}
	listen := bot
	listen.Fields = map[string]string{"channel": "C1", "appToken": "xapp-1"}
	// The same suite runs across the plugin protocol, as an out-of-process
	// plugin would be seen by the plane.
	for name, p := range map[string]*integration.Integration{"in-tree": plugin, "remote": conformance.OutOfProcess(t, plugin)} {
		t.Run(name, func(t *testing.T) {
			conformance.RunChat(t, conformance.Chat{
				Plugin:     p,
				Cred:       withChannel,
				BadCred:    integration.Credential{Provider: "slack", AccessToken: "xoxb-revoked"},
				NoChannel:  bot,
				ListenCred: listen,
				Sent: func() []string {
					mu.Lock()
					defer mu.Unlock()
					return append([]string(nil), sent...)
				},
			})
		})
	}
}
