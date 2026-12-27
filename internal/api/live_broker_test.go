package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestBrokerLeaseTakeoverReachesHost(t *testing.T) {
	ts, st := newTestServerWithStore(t)

	hostURL := "ws" + ts.URL[4:] + "/api/v1/agentd/live/tunnel?host_id=host-test&runtime=codex"
	host, _, err := websocket.Dial(context.Background(), hostURL, machineDial(testMachineToken(t, st, "mch_live")))
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close(websocket.StatusNormalClosure, "test done")
	waitForHost(t, ts.URL, "host-test")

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

// A client that comes back in the middle of a turn missed its start.
func TestJoiningClientLearnsThatATurnRuns(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	if err := st.CreateConversation(t.Context(), &domain.Conversation{ID: "conv-turn", WorkspaceID: "ws_default", MachineID: "mch_live", Title: "n", Provider: "codex", Transport: "native", Status: "active", CreatedAt: time.Now(), UpdatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	host, _, err := websocket.Dial(t.Context(), "ws"+ts.URL[4:]+"/api/v1/agentd/live/tunnel?host_id=host-turn&runtime=codex&conversation_id=conv-turn", machineDial(testMachineToken(t, st, "mch_live")))
	if err != nil {
		t.Fatal(err)
	}
	defer host.CloseNow()
	waitForHost(t, ts.URL, "host-turn")
	attach := func() *websocket.Conn {
		conn, _, err := websocket.Dial(t.Context(), "ws"+ts.URL[4:]+"/api/v1/live/hosts/host-turn/ws?client=mobile", nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.CloseNow() })
		return conn
	}
	// Reads up to the frame of the given type and reports whether a running turn was announced.
	announced := func(conn *websocket.Conn, until string) bool {
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		seen := false
		for {
			_, data, err := conn.Read(ctx)
			if err != nil {
				t.Fatal(err)
			}
			var frame struct {
				Type    string `json:"type"`
				Payload struct {
					Action string `json:"action"`
					Active bool   `json:"active"`
				} `json:"payload"`
			}
			if json.Unmarshal(data, &frame) != nil {
				continue
			}
			seen = seen || frame.Type == "control" && frame.Payload.Action == "turn" && frame.Payload.Active
			if frame.Type == until {
				return seen
			}
		}
	}
	first := attach()
	readLease(t, first, true)
	send := func(frame string) {
		if err := host.Write(t.Context(), websocket.MessageText, []byte(frame)); err != nil {
			t.Fatal(err)
		}
	}
	send(`{"type":"turn-start","payload":{"turn_id":"t1"}}`)
	if announced(first, "turn-start") {
		t.Fatal("an idle session was announced as working")
	}
	second := attach()
	send(`{"type":"turn-end","payload":{}}`)
	if !announced(second, "turn-end") {
		t.Fatal("the running turn was not announced")
	}
}

// waitForHost returns once clients can attach to the host: its own dial
// returns before the plane has registered it.
func waitForHost(t *testing.T, planeURL, id string) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		resp, err := http.Get(planeURL + "/api/v1/live/hosts")
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(body), `"`+id+`"`) {
			return
		}
	}
	t.Fatalf("host %s never came online", id)
}

func machineDial(token string) *websocket.DialOptions {
	return &websocket.DialOptions{HTTPHeader: http.Header{machineTokenHeader: []string{token}}}
}

func TestLiveTunnelNeedsMachineToken(t *testing.T) {
	ts, _ := newTestServerWithStore(t)
	_, resp, err := websocket.Dial(context.Background(), "ws"+ts.URL[4:]+"/api/v1/agentd/live/tunnel?host_id=h", nil)
	if err == nil || resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("dial without a machine token: err=%v resp=%v", err, resp)
	}
}

func TestLiveTunnelRejectsAnotherMachinesConversation(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx := context.Background()
	testMachineToken(t, st, "mch_owner")
	if err := st.CreateConversation(ctx, &domain.Conversation{ID: "conv-owned", WorkspaceID: "ws_default", MachineID: "mch_owner", HostID: "h", Status: "active", CreatedAt: time.Now(), UpdatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	other := testMachineToken(t, st, "mch_other")
	_, resp, err := websocket.Dial(ctx, "ws"+ts.URL[4:]+"/api/v1/agentd/live/tunnel?host_id=h&conversation_id=conv-owned", machineDial(other))
	if err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("dial for another machine's conversation: err=%v resp=%v", err, resp)
	}
}

// An agent's tool output easily passes the WebSocket library's 32 KiB
// default; such a frame must not drop the tunnel.
func TestLiveTunnelTakesLargeFrames(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	host, _, err := websocket.Dial(ctx, "ws"+ts.URL[4:]+"/api/v1/agentd/live/tunnel?host_id=h-large", machineDial(testMachineToken(t, st, "mch_large")))
	if err != nil {
		t.Fatal(err)
	}
	defer host.CloseNow()
	go func() {
		for {
			if _, _, err := host.Read(ctx); err != nil {
				return
			}
		}
	}()
	frame := `{"type":"text","payload":{"data":"` + strings.Repeat("x", 200<<10) + `"}}`
	if err := host.Write(ctx, websocket.MessageText, []byte(frame)); err != nil {
		t.Fatal(err)
	}
	if err := host.Ping(ctx); err != nil {
		t.Fatalf("tunnel dropped after a large frame: %v", err)
	}
}

func TestLiveCompletionsAndModelsReachEveryClient(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	host, _, err := websocket.Dial(ctx, "ws"+ts.URL[4:]+"/api/v1/agentd/live/tunnel?host_id=h-complete", machineDial(testMachineToken(t, st, "mch_complete")))
	if err != nil {
		t.Fatal(err)
	}
	defer host.CloseNow()
	models := `{"type":"keepalive","payload":{"model":"m1","runtime_catalog":[{"id":"codex","models":[{"id":"m1"}]}]}}`
	if err := host.Write(ctx, websocket.MessageText, []byte(models)); err != nil {
		t.Fatal(err)
	}

	waitForHost(t, ts.URL, "h-complete")
	attach := "ws" + ts.URL[4:] + "/api/v1/live/hosts/h-complete/ws?client=web"
	first, _, err := websocket.Dial(ctx, attach, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer first.CloseNow()
	readType(t, first, "keepalive")
	second, _, err := websocket.Dial(ctx, attach, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer second.CloseNow()
	readType(t, second, "keepalive")

	// The second client does not hold the lease, yet its question is not
	// queued behind the first client's turns.
	if err := second.Write(ctx, websocket.MessageText, []byte(`{"type":"list-commands","payload":{"request_id":"r1"}}`)); err != nil {
		t.Fatal(err)
	}
	readType(t, host, "list-commands")
}

func readType(t *testing.T, conn *websocket.Conn, want string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			t.Fatalf("waiting for %s: %v", want, err)
		}
		var frame struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(data, &frame) == nil && frame.Type == want {
			return
		}
	}
}

func TestACPSettingFollowsController(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	base := "ws" + ts.URL[4:] + "/api/v1/"
	host, _, err := websocket.Dial(ctx, base+"agentd/live/tunnel?host_id=acp-picker", machineDial(testMachineToken(t, st, "mch_picker")))
	if err != nil {
		t.Fatal(err)
	}
	defer host.CloseNow()
	waitForHost(t, ts.URL, "acp-picker")
	attach := func() *websocket.Conn {
		t.Helper()
		c, _, err := websocket.Dial(ctx, base+"live/hosts/acp-picker/ws", nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.CloseNow() })
		return c
	}
	send := func(c *websocket.Conn, data string) {
		t.Helper()
		if err := c.Write(ctx, websocket.MessageText, []byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	first := attach()
	readLease(t, first, true)
	second := attach()
	readLease(t, second, false)
	readLease(t, first, true)
	const before = `{"type":"session-config","payload":{"acp_setting":{"kind":"mode","id":"mode","value":"ask"}}}`
	const after = `{"type":"session-config","payload":{"acp_setting":{"kind":"mode","id":"mode","value":"plan"}}}`
	send(first, before)
	send(first, `{"type":"control","payload":{"action":"release"}}`)
	readLease(t, first, false)
	readLease(t, second, false)
	send(first, before)
	readType(t, first, "error")
	send(second, `{"type":"control","payload":{"action":"take"}}`)
	readLease(t, second, true)
	readLease(t, first, false)
	send(first, before)
	readType(t, first, "error")
	send(second, after)
	for _, want := range []string{before, after} {
		_, got, err := host.Read(ctx)
		if err != nil || string(got) != want {
			t.Fatalf("got %s, err=%v want %s", got, err, want)
		}
	}
}
