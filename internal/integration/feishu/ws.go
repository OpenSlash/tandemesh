package feishu

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/encoding/protowire"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// Feishu's long connection delivers events and card callbacks over a
// WebSocket the plane opens, so an app bot works without a public URL. The
// frames are the protobuf messages of Feishu's official SDK (pbbp2.Frame),
// encoded by hand to avoid pulling the SDK in.

const (
	frameControl = 0
	frameData    = 1
)

type header struct{ Key, Value string }

type frame struct {
	SeqID, LogID    uint64
	Service, Method int32
	Headers         []header
	PayloadEncoding string
	PayloadType     string
	Payload         []byte
	LogIDNew        string
}

func (f *frame) header(key string) string {
	for _, h := range f.Headers {
		if h.Key == key {
			return h.Value
		}
	}
	return ""
}

func (f *frame) marshal() []byte {
	var b []byte
	b = protowire.AppendTag(b, 1, protowire.VarintType)
	b = protowire.AppendVarint(b, f.SeqID)
	b = protowire.AppendTag(b, 2, protowire.VarintType)
	b = protowire.AppendVarint(b, f.LogID)
	b = protowire.AppendTag(b, 3, protowire.VarintType)
	b = protowire.AppendVarint(b, uint64(f.Service))
	b = protowire.AppendTag(b, 4, protowire.VarintType)
	b = protowire.AppendVarint(b, uint64(f.Method))
	for _, h := range f.Headers {
		var hb []byte
		hb = protowire.AppendTag(hb, 1, protowire.BytesType)
		hb = protowire.AppendString(hb, h.Key)
		hb = protowire.AppendTag(hb, 2, protowire.BytesType)
		hb = protowire.AppendString(hb, h.Value)
		b = protowire.AppendTag(b, 5, protowire.BytesType)
		b = protowire.AppendBytes(b, hb)
	}
	str := func(num protowire.Number, v string) {
		if v != "" {
			b = protowire.AppendTag(b, num, protowire.BytesType)
			b = protowire.AppendString(b, v)
		}
	}
	str(6, f.PayloadEncoding)
	str(7, f.PayloadType)
	if len(f.Payload) > 0 {
		b = protowire.AppendTag(b, 8, protowire.BytesType)
		b = protowire.AppendBytes(b, f.Payload)
	}
	str(9, f.LogIDNew)
	return b
}

var errFrame = errors.New("feishu: malformed frame")

func unmarshalFrame(b []byte) (*frame, error) {
	f := &frame{}
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return nil, errFrame
		}
		b = b[n:]
		switch {
		case typ == protowire.VarintType:
			v, n := protowire.ConsumeVarint(b)
			if n < 0 {
				return nil, errFrame
			}
			b = b[n:]
			switch num {
			case 1:
				f.SeqID = v
			case 2:
				f.LogID = v
			case 3:
				f.Service = int32(v)
			case 4:
				f.Method = int32(v)
			}
		case typ == protowire.BytesType:
			v, n := protowire.ConsumeBytes(b)
			if n < 0 {
				return nil, errFrame
			}
			b = b[n:]
			switch num {
			case 5:
				h, err := unmarshalHeader(v)
				if err != nil {
					return nil, err
				}
				f.Headers = append(f.Headers, h)
			case 6:
				f.PayloadEncoding = string(v)
			case 7:
				f.PayloadType = string(v)
			case 8:
				f.Payload = append([]byte(nil), v...)
			case 9:
				f.LogIDNew = string(v)
			}
		default:
			n := protowire.ConsumeFieldValue(num, typ, b)
			if n < 0 {
				return nil, errFrame
			}
			b = b[n:]
		}
	}
	return f, nil
}

func unmarshalHeader(b []byte) (header, error) {
	var h header
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 || typ != protowire.BytesType {
			return h, errFrame
		}
		b = b[n:]
		v, n := protowire.ConsumeBytes(b)
		if n < 0 {
			return h, errFrame
		}
		b = b[n:]
		switch num {
		case 1:
			h.Key = string(v)
		case 2:
			h.Value = string(v)
		}
	}
	return h, nil
}

// CanListen implements integration.Listener: an app bot can, a custom-bot
// webhook cannot.
func (a *Adapter) CanListen(cred integration.Credential) bool {
	return appID(cred) != "" && appSecret(cred) != ""
}

type clientConfig struct {
	PingInterval int `json:"PingInterval"`
}

// Listen implements integration.Listener.
func (a *Adapter) Listen(ctx context.Context, cred integration.Credential, handle func(context.Context, integration.ChatAction) string) error {
	endpoint, conf, err := a.wsEndpoint(ctx, cred)
	if err != nil {
		return err
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return fmt.Errorf("feishu ws: %w", err)
	}
	service, _ := strconv.ParseInt(u.Query().Get("service_id"), 10, 32)
	conn, _, err := websocket.Dial(ctx, endpoint, nil)
	if err != nil {
		return fmt.Errorf("feishu ws: %w", err)
	}
	defer conn.CloseNow()
	conn.SetReadLimit(4 << 20)
	ping := 2 * time.Minute
	if conf.PingInterval > 0 {
		ping = time.Duration(conf.PingInterval) * time.Second
	}
	parent := ctx
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	write := make(chan []byte, 8)
	go func() {
		tick := time.NewTicker(ping)
		defer tick.Stop()
		send := func(b []byte) bool {
			wctx, done := context.WithTimeout(ctx, 10*time.Second)
			defer done()
			return conn.Write(wctx, websocket.MessageBinary, b) == nil
		}
		pingFrame := func() []byte {
			f := frame{Service: int32(service), Method: frameControl, Headers: []header{{"type", "ping"}}}
			return f.marshal()
		}
		if !send(pingFrame()) {
			cancel()
			return
		}
		for {
			select {
			case <-ctx.Done():
				return
			case b := <-write:
				if !send(b) {
					cancel()
					return
				}
			case <-tick.C:
				if !send(pingFrame()) {
					cancel()
					return
				}
			}
		}
	}()
	parts := map[string][][]byte{}
	for {
		// The server answers every ping, so a silent connection is dead.
		rctx, done := context.WithTimeout(ctx, 3*ping)
		typ, data, err := conn.Read(rctx)
		done()
		if err != nil {
			if parent.Err() != nil {
				return parent.Err()
			}
			return fmt.Errorf("feishu ws: %w", err)
		}
		if typ != websocket.MessageBinary {
			continue
		}
		f, err := unmarshalFrame(data)
		if err != nil {
			continue
		}
		if f.Method == frameControl {
			continue
		}
		payload := f.Payload
		if sum, _ := strconv.Atoi(f.header("sum")); sum > 1 {
			if payload = combine(parts, f.header("message_id"), sum, f.header("seq"), payload); payload == nil {
				continue
			}
		}
		go func(f *frame, payload []byte) {
			started := time.Now()
			data := a.handleEvent(ctx, payload, handle)
			f.Headers = append(f.Headers, header{"biz_rt", strconv.FormatInt(time.Since(started).Milliseconds(), 10)})
			f.Payload, _ = json.Marshal(struct {
				Code    int               `json:"code"`
				Headers map[string]string `json:"headers"`
				Data    []byte            `json:"data,omitempty"`
			}{http.StatusOK, map[string]string{}, data})
			select {
			case write <- f.marshal():
			case <-ctx.Done():
			}
		}(f, payload)
	}
}

// combine joins a message Feishu split into sum frames; it returns nil
// until every part has arrived.
func combine(parts map[string][][]byte, id string, sum int, seqRaw string, b []byte) []byte {
	seq, err := strconv.Atoi(seqRaw)
	if err != nil || seq < 0 || seq >= sum || sum > 64 {
		return nil
	}
	buf := parts[id]
	if len(buf) != sum {
		buf = make([][]byte, sum)
		parts[id] = buf
	}
	buf[seq] = b
	for _, p := range buf {
		if p == nil {
			return nil
		}
	}
	delete(parts, id)
	return bytes.Join(buf, nil)
}

type cardAction struct {
	Header struct {
		EventType string `json:"event_type"`
	} `json:"header"`
	Event struct {
		Operator struct {
			OpenID string `json:"open_id"`
		} `json:"operator"`
		Action struct {
			Value struct {
				Action   string `json:"action"`
				Approval string `json:"approval"`
			} `json:"value"`
		} `json:"action"`
	} `json:"event"`
}

// handleEvent answers a card press with a toast and the card replaced by
// the outcome; other events are only acknowledged.
func (a *Adapter) handleEvent(ctx context.Context, payload []byte, handle func(context.Context, integration.ChatAction) string) []byte {
	var ev cardAction
	if json.Unmarshal(payload, &ev) != nil || ev.Header.EventType != "card.action.trigger" {
		return nil
	}
	decision := ""
	switch ev.Event.Action.Value.Action {
	case integration.ActionApprove:
		decision = "approved"
	case integration.ActionDeny:
		decision = "denied"
	default:
		return nil
	}
	text := handle(ctx, integration.ChatAction{ApprovalID: ev.Event.Action.Value.Approval, Decision: decision, User: ev.Event.Operator.OpenID})
	if text == "" {
		return nil
	}
	out, _ := json.Marshal(map[string]any{
		"toast": map[string]string{"type": "info", "content": text},
		"card":  map[string]any{"type": "raw", "data": textCard(text)},
	})
	return out
}

func (a *Adapter) wsEndpoint(ctx context.Context, cred integration.Credential) (string, clientConfig, error) {
	body, _ := json.Marshal(map[string]string{"AppID": appID(cred), "AppSecret": appSecret(cred)})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.base()+"/callback/ws/endpoint", bytes.NewReader(body))
	if err != nil {
		return "", clientConfig{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("locale", "zh")
	resp, err := a.client().Do(req)
	if err != nil {
		return "", clientConfig{}, err
	}
	defer resp.Body.Close()
	var out struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		Data struct {
			URL          string       `json:"URL"`
			ClientConfig clientConfig `json:"ClientConfig"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", clientConfig{}, fmt.Errorf("feishu ws endpoint: status %d: %w", resp.StatusCode, err)
	}
	if out.Code != 0 || out.Data.URL == "" {
		return "", clientConfig{}, fmt.Errorf("feishu ws endpoint: %d %s", out.Code, strings.TrimSpace(out.Msg))
	}
	return out.Data.URL, out.Data.ClientConfig, nil
}
