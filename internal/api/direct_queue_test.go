package api

import (
	"context"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/coder/websocket"
	"strings"
	"testing"
	"time"
)

func TestDirectQueueAfterDetach(t *testing.T) {
	ts, db := newTestServerWithStore(t)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(db.CreateConversation(ctx, &domain.Conversation{ID: "c", HostID: "h", MachineID: "mch_q", Status: "active"}))
	dial := func(path string, opts *websocket.DialOptions) *websocket.Conn {
		c, _, err := websocket.Dial(ctx, "ws"+ts.URL[4:]+"/api/v1/"+path, opts)
		check(err)
		t.Cleanup(func() { c.CloseNow() })
		return c
	}
	send := func(c *websocket.Conn, data string) { check(c.Write(ctx, websocket.MessageText, []byte(data))) }
	wait := func(c *websocket.Conn, part string) {
		t.Helper()
		for {
			_, data, err := c.Read(ctx)
			check(err)
			if strings.Contains(string(data), part) {
				return
			}
		}
	}
	host := dial("agentd/live/tunnel?host_id=h", machineDial(testMachineToken(t, db, "mch_q")))
	waitForHost(t, ts.URL, "h")
	a := dial("live/hosts/h/ws", nil)
	wait(a, `"items":[]`)
	readLease(t, a, true)
	b := dial("live/hosts/h/ws", nil)
	readLease(t, b, false)
	add := `{"type":"control","payload":{"action":"queue","operation":"add","id":"1","text":"first"}}`
	send(b, add)
	readType(t, b, "error")
	send(a, add)
	wait(host, `"data":"first"`)
	wait(b, `"state":"sending"`)
	send(host, `{"type":"turn-start","payload":{"turn_id":"t1"}}`)
	wait(b, `"state":"running"`)
	send(a, add)
	send(a, `{"type":"control","payload":{"action":"queue","operation":"add","id":"2","text":"second"}}`)
	wait(b, `"ack":"2"`)
	a.CloseNow()
	b.CloseNow()
	send(host, `{"type":"turn-end","payload":{"status":"completed"}}`)
	wait(host, `"data":"second"`)
	send(host, `{"type":"turn-start","payload":{"turn_id":"t2"}}`)
	send(host, `{"type":"turn-end","payload":{"status":"failed"}}`)
	c := dial("live/hosts/h/ws", nil)
	wait(c, `"state":"failed"`)
	send(c, `{"type":"control","payload":{"action":"queue","operation":"dismiss","id":"2","state":"failed"}}`)
	wait(c, `"items":[]`)
}
