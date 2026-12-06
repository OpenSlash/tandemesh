package feishu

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
		switch r.URL.Path {
		case "/open-apis/auth/v3/tenant_access_token/internal":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["app_secret"] != "sec" {
				_, _ = w.Write([]byte(`{"code":10014,"msg":"app secret invalid"}`))
				return
			}
			_, _ = w.Write([]byte(`{"code":0,"tenant_access_token":"t-1"}`))
		case "/open-apis/im/v1/messages":
			var body struct {
				ReceiveID string `json:"receive_id"`
				Content   string `json:"content"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if r.Header.Get("Authorization") != "Bearer t-1" || body.ReceiveID != "oc_1" {
				_, _ = w.Write([]byte(`{"code":230002,"msg":"bot not in chat"}`))
				return
			}
			mu.Lock()
			sent = append(sent, body.Content)
			mu.Unlock()
			_, _ = w.Write([]byte(`{"code":0,"data":{"message_id":"om_1"}}`))
		case "/callback/ws/endpoint":
			_, _ = w.Write([]byte(`{"code":0,"data":{"URL":"ws` + strings.TrimPrefix(fake.URL, "http") + `/ws?service_id=1"}}`))
		case "/ws":
			c, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			defer c.CloseNow()
			for {
				if _, _, err := c.Read(r.Context()); err != nil {
					return
				}
			}
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer fake.Close()

	plugin := New()
	adapter := plugin.Chat.(*Adapter)
	adapter.BaseURL, adapter.HTTPClient = fake.URL, fake.Client()

	app := func(fields map[string]string) integration.Credential {
		f := map[string]string{"appId": "cli_1", "appSecret": "sec"}
		for k, v := range fields {
			f[k] = v
		}
		return integration.Credential{Provider: "feishu", Fields: f}
	}
	withChat := app(map[string]string{"chatId": "oc_1"})
	conformance.RunChat(t, conformance.Chat{
		Plugin:     plugin,
		Cred:       withChat,
		BadCred:    app(map[string]string{"appSecret": "wrong", "chatId": "oc_1"}),
		NoChannel:  app(nil),
		ListenCred: withChat,
		Sent: func() []string {
			mu.Lock()
			defer mu.Unlock()
			return append([]string(nil), sent...)
		},
	})
}
