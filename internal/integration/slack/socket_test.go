package slack

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func TestSocketModeDeliversACardPress(t *testing.T) {
	acked := make(chan string, 1)
	updated := make(chan struct{})
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/apps.connections.open":
			if r.Header.Get("Authorization") != "Bearer xapp-1" {
				t.Errorf("auth = %q", r.Header.Get("Authorization"))
			}
			_, _ = w.Write([]byte(`{"ok":true,"url":"ws` + strings.TrimPrefix(srv.URL, "http") + `/socket"}`))
		case "/chat.update":
			raw, _ := io.ReadAll(r.Body)
			var p map[string]any
			_ = json.Unmarshal(raw, &p)
			if p["channel"] != "C1" || p["ts"] != "1.2" || !strings.Contains(string(raw), "Denied bash") {
				t.Errorf("update = %s", raw)
			}
			_, _ = w.Write([]byte(`{"ok":true}`))
			close(updated)
		case "/socket":
			c, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			defer c.CloseNow()
			ctx := r.Context()
			_ = c.Write(ctx, websocket.MessageText, []byte(`{"type":"hello"}`))
			_ = c.Write(ctx, websocket.MessageText, []byte(`{"type":"interactive","envelope_id":"env-1","payload":{"type":"block_actions","user":{"id":"U1","username":"alice"},"container":{"channel_id":"C1","message_ts":"1.2"},"actions":[{"action_id":"tandemesh_deny","value":"apr_1"}]}}`))
			_, ack, err := c.Read(ctx)
			if err == nil {
				acked <- string(ack)
			}
			// The card is replaced before Slack asks for a reconnect.
			<-updated
			_ = c.Write(ctx, websocket.MessageText, []byte(`{"type":"disconnect","reason":"refresh_requested"}`))
			_, _, _ = c.Read(ctx)
		}
	}))
	defer srv.Close()
	a := &Adapter{BaseURL: srv.URL, HTTPClient: srv.Client()}
	cred := integration.Credential{AccessToken: "xoxb-1", Fields: map[string]string{"appToken": "xapp-1"}}
	if !a.CanListen(cred) {
		t.Fatal("cannot listen with an app token")
	}
	var got integration.ChatAction
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	err := a.Listen(ctx, cred, func(_ context.Context, act integration.ChatAction) string {
		got = act
		return "Denied bash by slack:alice"
	})
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	if ack := <-acked; ack != `{"envelope_id":"env-1"}` {
		t.Fatalf("ack = %s", ack)
	}
	if got != (integration.ChatAction{ApprovalID: "apr_1", Decision: "denied", User: "alice"}) {
		t.Fatalf("action = %+v", got)
	}
}

func TestCardButtonsCallBackOnlyWithSocketMode(t *testing.T) {
	a := &Adapter{}
	link := a.button(integration.Credential{AccessToken: "xoxb"}, "Approve", "primary", integration.ActionApprove, "apr_1", "https://plane/decide")
	if link["url"] != "https://plane/decide" || link["action_id"] != nil {
		t.Fatalf("link button = %v", link)
	}
	press := a.button(integration.Credential{AccessToken: "xoxb", Fields: map[string]string{"appToken": "xapp-1"}}, "Approve", "primary", integration.ActionApprove, "apr_1", "https://plane/decide")
	if press["url"] != nil || press["action_id"] != integration.ActionApprove || press["value"] != "apr_1" {
		t.Fatalf("press button = %v", press)
	}
}
