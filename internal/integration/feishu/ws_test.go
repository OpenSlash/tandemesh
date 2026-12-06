package feishu

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func TestFrameRoundTrip(t *testing.T) {
	in := frame{SeqID: 7, LogID: 9, Service: 3, Method: frameData, Headers: []header{{"type", "event"}, {"sum", "1"}}, Payload: []byte(`{"a":1}`), LogIDNew: "x"}
	out, err := unmarshalFrame(in.marshal())
	if err != nil {
		t.Fatal(err)
	}
	if out.SeqID != 7 || out.LogID != 9 || out.Service != 3 || out.Method != frameData ||
		out.header("type") != "event" || string(out.Payload) != `{"a":1}` || out.LogIDNew != "x" {
		t.Fatalf("frame = %+v", out)
	}
}

func TestCombineJoinsSplitMessages(t *testing.T) {
	parts := map[string][][]byte{}
	if got := combine(parts, "m", 2, "1", []byte("lo")); got != nil {
		t.Fatalf("partial = %q", got)
	}
	if got := combine(parts, "m", 2, "0", []byte("hel")); string(got) != "hello" {
		t.Fatalf("joined = %q", got)
	}
}

func TestLongConnectionAnswersACardPress(t *testing.T) {
	reply := make(chan *frame, 1)
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/callback/ws/endpoint":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["AppID"] != "cli_1" || body["AppSecret"] != "sec" {
				t.Errorf("bootstrap = %v", body)
			}
			_, _ = w.Write([]byte(`{"code":0,"data":{"URL":"ws` + strings.TrimPrefix(srv.URL, "http") + `/ws?service_id=5","ClientConfig":{"PingInterval":60}}}`))
		case "/ws":
			c, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			defer c.CloseNow()
			ctx := r.Context()
			event := `{"schema":"2.0","header":{"event_type":"card.action.trigger"},"event":{"operator":{"open_id":"ou_1"},"action":{"value":{"action":"tandemesh_approve","approval":"apr_1"}}}}`
			push := frame{SeqID: 1, Service: 5, Method: frameData, Headers: []header{{"type", "event"}, {"message_id", "m1"}, {"sum", "1"}, {"seq", "0"}}, Payload: []byte(event)}
			_ = c.Write(ctx, websocket.MessageBinary, push.marshal())
			for {
				_, data, err := c.Read(ctx)
				if err != nil {
					return
				}
				f, err := unmarshalFrame(data)
				if err == nil && f.Method == frameData {
					reply <- f
					return
				}
			}
		}
	}))
	defer srv.Close()
	a := &Adapter{BaseURL: srv.URL, HTTPClient: srv.Client()}
	cred := integration.Credential{Fields: map[string]string{"appId": "cli_1", "appSecret": "sec"}}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var got integration.ChatAction
	go func() {
		_ = a.Listen(ctx, cred, func(_ context.Context, act integration.ChatAction) string {
			got = act
			return "Approved bash by feishu:ou_1"
		})
	}()
	var f *frame
	select {
	case f = <-reply:
	case <-ctx.Done():
		t.Fatal("no reply to the card press")
	}
	cancel()
	if got != (integration.ChatAction{ApprovalID: "apr_1", Decision: "approved", User: "ou_1"}) {
		t.Fatalf("action = %+v", got)
	}
	if f.header("message_id") != "m1" || f.header("biz_rt") == "" {
		t.Fatalf("reply headers = %+v", f.Headers)
	}
	var resp struct {
		Code int    `json:"code"`
		Data []byte `json:"data"`
	}
	if err := json.Unmarshal(f.Payload, &resp); err != nil || resp.Code != 200 {
		t.Fatalf("reply = %s", f.Payload)
	}
	if !strings.Contains(string(resp.Data), `"toast"`) || !strings.Contains(string(resp.Data), "Approved bash") {
		t.Fatalf("callback answer = %s", resp.Data)
	}
}
