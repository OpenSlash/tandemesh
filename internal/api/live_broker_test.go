package api

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestBrokerLeaseTakeoverReachesHost(t *testing.T) {
	ts, _ := newTestServerWithStore(t)

	hostURL := "ws" + ts.URL[4:] + "/api/v1/live/tunnel?host_id=host-test&conversation_id=conv-test&runtime=codex"
	host, _, err := websocket.Dial(context.Background(), hostURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close(websocket.StatusNormalClosure, "test done")

	attach := "ws" + ts.URL[4:] + "/api/v1/live/hosts/host-test/ws?client=mobile"
	first, _, err := websocket.Dial(context.Background(), attach, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close(websocket.StatusNormalClosure, "test done")
	readLease(t, first, true)

	second, _, err := websocket.Dial(context.Background(), attach, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close(websocket.StatusNormalClosure, "test done")
	readLease(t, second, false)
	readLease(t, first, true)

	if err := second.Write(context.Background(), websocket.MessageText, []byte(`{"type":"control","payload":{"action":"takeover"}}`)); err != nil {
		t.Fatal(err)
	}

	readLease(t, second, true)
	readLease(t, first, false)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, data, err := host.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var frame struct {
		Type    string `json:"type"`
		Payload struct {
			Action string `json:"action"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(data, &frame); err != nil {
		t.Fatal(err)
	}
	if frame.Type != "control" || frame.Payload.Action != "interrupt" {
		t.Fatalf("host frame = %s", string(data))
	}
}

func readLease(t *testing.T, conn *websocket.Conn, wantController bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var frame struct {
			Type    string `json:"type"`
			Payload struct {
				Action     string `json:"action"`
				Controller bool   `json:"controller"`
			} `json:"payload"`
		}
		if json.Unmarshal(data, &frame) != nil || frame.Type != "control" || frame.Payload.Action != "lease" {
			continue
		}
		if frame.Payload.Controller != wantController {
			t.Fatalf("controller = %v, want %v", frame.Payload.Controller, wantController)
		}
		return
	}
}
