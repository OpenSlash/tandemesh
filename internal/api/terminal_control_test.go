package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/coder/websocket"
)

func TestTerminalHandover(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if err := st.UpsertMachine(ctx, &domain.Machine{ID: "m", Name: "host", Status: "online"}); err != nil {
		t.Fatal(err)
	}
	term := postJSON[domain.TerminalSession](t, ts.URL+"/api/v1/terminal-sessions", map[string]any{"workspaceId": "ws_default", "machineId": "m", "cols": 120, "rows": 32})
	url := ts.URL + "/api/v1/terminal-sessions/" + term.ID
	dial := func(mode string) *websocket.Conn {
		t.Helper()
		conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(url, "http")+"/ws?mode="+mode, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.CloseNow() })
		return conn
	}
	send := func(c *websocket.Conn, frame terminalFrame) {
		t.Helper()
		raw, err := json.Marshal(frame)
		if err != nil {
			t.Fatal(err)
		}
		if err := c.Write(ctx, websocket.MessageText, raw); err != nil {
			t.Fatal(err)
		}
	}
	control := func(c *websocket.Conn, owns bool) uint64 {
		t.Helper()
		frame := readTerminalFrame(t, ctx, c, "control")
		if (frame.Lease > 0) != owns {
			t.Fatalf("control %v: %+v", owns, frame)
		}
		return frame.Lease
	}
	desktop := dial("auto")
	first := control(desktop, true)
	phone := dial("watch")
	control(phone, false)
	// Possession of the lease number on a different socket grants nothing.
	send(phone, terminalFrame{Type: "resize", Lease: first, Cols: 42, Rows: 12})
	send(phone, terminalFrame{Type: "input", Lease: first, Data: "viewer"})
	send(phone, terminalFrame{Type: "takeover"})
	second := control(phone, true)
	control(desktop, false)
	for path, body := range map[string]string{"resize": `{"cols":32,"rows":10}`, "input": `{"data":"fallback"}`} {
		res, err := http.Post(url+"/"+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusConflict {
			t.Fatalf("%s: %s", path, res.Status)
		}
	}
	send(phone, terminalFrame{Type: "input", Lease: second, Data: "phone"})
	send(phone, terminalFrame{Type: "release", Lease: second})
	control(phone, false)
	send(desktop, terminalFrame{Type: "input", Lease: first, Data: "revoked"})
	send(desktop, terminalFrame{Type: "takeover"})
	third := control(desktop, true)
	send(desktop, terminalFrame{Type: "resize", Lease: first, Cols: 60, Rows: 10})
	send(desktop, terminalFrame{Type: "input", Lease: first, Data: "stale"})
	send(desktop, terminalFrame{Type: "input", Lease: third, Data: "desktop"})
	send(desktop, terminalFrame{Type: "release", Lease: third})
	control(desktop, false)
	got, err := st.GetTerminalSession(ctx, term.ID)
	if err != nil || got.Cols != 120 || got.Rows != 32 {
		t.Fatalf("unexpected resize: %+v, %v", got, err)
	}
	inputs, err := st.TakeTerminalInputs(ctx, term.ID)
	if err != nil || len(inputs) != 2 || inputs[0].Data != "phone" || inputs[1].Data != "desktop" {
		t.Fatalf("unexpected input: %+v %v", inputs, err)
	}
}

func TestTerminalDisconnectReleasesControl(t *testing.T) {
	hub := newTerminalHub()
	peer := &terminalPeer{managed: true, send: make(chan []byte, 10)}
	leave := hub.join("a", peer, false)
	viewer := &terminalPeer{managed: true, send: make(chan []byte, 10)}
	detach := hub.join("a", viewer, false)
	if hub.rooms["a"].writer != peer {
		t.Fatal("an auto viewer took control")
	}
	leave()
	if hub.rooms["a"].writer != nil {
		t.Fatal("unexpected promotion on disconnect")
	}
	rejoin := hub.join("a", peer, true)
	if hub.rooms["a"].writer != nil {
		t.Fatal("a watch-only reconnect acquired control")
	}
	detach()
	rejoin()
	if len(hub.rooms) != 0 {
		t.Fatal("room leaked after disconnect")
	}
}
