package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func readTerminalFrame(t *testing.T, ctx context.Context, conn *websocket.Conn, want string) terminalFrame {
	t.Helper()
	for {
		_, raw, err := conn.Read(ctx)
		if err != nil {
			t.Fatalf("waiting for %s: %v", want, err)
		}
		var f terminalFrame
		if err := json.Unmarshal(raw, &f); err != nil {
			t.Fatal(err)
		}
		if f.Type == want {
			return f
		}
	}
}

func TestTerminalSocketsRelayBothWays(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := st.UpsertMachine(ctx, &domain.Machine{ID: "mch_term", Name: "terminal host", Status: "online", Concurrency: 1}); err != nil {
		t.Fatal(err)
	}
	mtk := testMachineToken(t, st, "mch_term")
	term := postJSON[domain.TerminalSession](t, ts.URL+"/api/v1/terminal-sessions", map[string]any{"workspaceId": "ws_default", "machineId": "mch_term", "cols": 100, "rows": 30})
	machineDo[map[string]string](t, http.MethodPost, ts.URL+"/api/v1/agentd/terminals/"+term.ID+"/state", mtk, map[string]any{"status": "running"})
	// Output from before anyone watched, posted the old way.
	machineDo[map[string]string](t, http.MethodPost, ts.URL+"/api/v1/agentd/terminals/"+term.ID+"/output", mtk, map[string]any{"data": "welcome\r\n"})

	base := "ws" + strings.TrimPrefix(ts.URL, "http")
	agent, _, err := websocket.Dial(ctx, base+"/api/v1/agentd/terminals/"+term.ID+"/ws",
		&websocket.DialOptions{HTTPHeader: http.Header{machineTokenHeader: {mtk}}})
	if err != nil {
		t.Fatal(err)
	}
	defer agent.CloseNow()
	if f := readTerminalFrame(t, ctx, agent, "resize"); f.Cols != 100 || f.Rows != 30 {
		t.Fatalf("agentd starts at %dx%d", f.Cols, f.Rows)
	}

	viewer, _, err := websocket.Dial(ctx, base+"/api/v1/terminal-sessions/"+term.ID+"/ws?after=0", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer viewer.CloseNow()
	if f := readTerminalFrame(t, ctx, viewer, "terminal"); f.Terminal == nil || f.Terminal.ID != term.ID {
		t.Fatalf("first frame = %+v", f)
	}
	if f := readTerminalFrame(t, ctx, viewer, "output"); f.Data != "welcome\r\n" || f.Seq != 1 {
		t.Fatalf("replay = %+v", f)
	}

	send := func(conn *websocket.Conn, f terminalFrame) {
		raw, _ := json.Marshal(f)
		if err := conn.Write(ctx, websocket.MessageText, raw); err != nil {
			t.Fatal(err)
		}
	}
	send(viewer, terminalFrame{Type: "input", Data: "ls\r"})
	if f := readTerminalFrame(t, ctx, agent, "input"); f.Data != "ls\r" {
		t.Fatalf("agentd got %+v", f)
	}
	send(viewer, terminalFrame{Type: "resize", Cols: 80, Rows: 24})
	if f := readTerminalFrame(t, ctx, agent, "resize"); f.Cols != 80 || f.Rows != 24 {
		t.Fatalf("agentd resize %+v", f)
	}
	send(agent, terminalFrame{Type: "output", Data: "file.txt\r\n"})
	if f := readTerminalFrame(t, ctx, viewer, "output"); f.Data != "file.txt\r\n" || f.Seq != 2 {
		t.Fatalf("viewer got %+v", f)
	}

	postJSON[map[string]string](t, ts.URL+"/api/v1/terminal-sessions/"+term.ID+"/close", nil)
	readTerminalFrame(t, ctx, agent, "close")
	if f := readTerminalFrame(t, ctx, viewer, "terminal"); f.Terminal.Status != "closed" {
		t.Fatalf("viewer sees status %q", f.Terminal.Status)
	}
}

// Archiving a session asks agentd to close its side terminal if idle, over
// the socket and, for an agentd without one, in the input poll.
func TestArchivingASessionAsksToCloseItsIdleTerminal(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := st.UpsertMachine(ctx, &domain.Machine{ID: "mch_term", Name: "terminal host", Status: "online", Concurrency: 1}); err != nil {
		t.Fatal(err)
	}
	mtk := testMachineToken(t, st, "mch_term")
	sess := postJSON[domain.AgentSession](t, ts.URL+"/api/v1/sessions", map[string]any{
		"workspaceId": "ws_default", "mode": "chat", "agentId": "claude",
	})
	term := postJSON[domain.TerminalSession](t, ts.URL+"/api/v1/terminal-sessions", map[string]any{
		"workspaceId": "ws_default", "machineId": "mch_term", "agentSessionId": sess.ID,
	})
	machineDo[map[string]string](t, http.MethodPost, ts.URL+"/api/v1/agentd/terminals/"+term.ID+"/state", mtk, map[string]any{"status": "running"})
	poll := func() bool {
		return machineDo[struct {
			CloseIfIdle bool `json:"closeIfIdle"`
		}](t, http.MethodGet, ts.URL+"/api/v1/agentd/terminals/"+term.ID+"/input", mtk, nil).CloseIfIdle
	}
	if poll() {
		t.Fatal("a terminal of an active session was asked to close")
	}

	base := "ws" + strings.TrimPrefix(ts.URL, "http")
	agent, _, err := websocket.Dial(ctx, base+"/api/v1/agentd/terminals/"+term.ID+"/ws",
		&websocket.DialOptions{HTTPHeader: http.Header{machineTokenHeader: {mtk}}})
	if err != nil {
		t.Fatal(err)
	}
	defer agent.CloseNow()
	readTerminalFrame(t, ctx, agent, "resize")
	postJSON[domain.AgentSession](t, ts.URL+"/api/v1/sessions/"+sess.ID+"/archive", map[string]any{})
	readTerminalFrame(t, ctx, agent, "closeIfIdle")
	if !poll() {
		t.Fatal("the input poll did not carry the request")
	}
	if got, _ := st.GetTerminalSession(ctx, term.ID); got.Status != "running" {
		t.Fatalf("the plane closed the terminal itself: %s", got.Status)
	}
	// A terminal a program kept open is listed as its archived session's.
	list := getJSON[struct {
		Items []domain.TerminalSession `json:"items"`
	}](t, ts.URL+"/api/v1/terminal-sessions?workspace=ws_default")
	if len(list.Items) != 1 || !list.Items[0].SessionArchived {
		t.Fatalf("listed terminals = %+v", list.Items)
	}
}

func TestTerminalReplayPrecedesLiveOutput(t *testing.T) {
	_, st := newTestServerWithStore(t)
	s := &Server{store: st, terms: newTerminalHub()}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if err := st.UpsertMachine(ctx, &domain.Machine{ID: "m", Name: "host", Status: "online"}); err != nil {
		t.Fatal(err)
	}
	term := &domain.TerminalSession{MachineID: "m", WorkspaceID: "ws_default", Status: "running"}
	if err := st.CreateTerminalSession(ctx, term); err != nil {
		t.Fatal(err)
	}
	appendOutput := func(data string) {
		t.Helper()
		if err := s.terminalOutputFrom(ctx, term.ID, data, ""); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 135; i++ {
		appendOutput("history")
	}
	// An unbuffered viewer lets us suspend the replay in the middle of a
	// page. A second, live viewer must still receive the new output now.
	slow := &terminalPeer{replaying: true, send: make(chan []byte), done: make(chan struct{})}
	defer s.terms.join(term.ID, slow, true)()
	defer slow.stop()
	live := newTerminalPeer(nil)
	defer s.terms.join(term.ID, live, true)()
	result := make(chan error, 1)
	go func() { result <- s.replayTerminal(ctx, term.ID, slow, 3) }()
	check := func(p *terminalPeer, seq int) {
		t.Helper()
		select {
		case raw := <-p.send:
			var frame terminalFrame
			if err := json.Unmarshal(raw, &frame); err != nil || frame.Seq != seq {
				t.Fatalf("want seq %d, got %s (%v)", seq, raw, err)
			}
		case <-ctx.Done():
			t.Fatalf("missing seq %d", seq)
		case <-p.done:
			t.Fatalf("viewer dropped before seq %d", seq)
		}
	}
	check(slow, 4)
	appendOutput("during replay")
	check(live, 136)
	for seq := 5; seq <= 136; seq++ {
		check(slow, seq)
	}
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	// Deliver a broadcast after the atomic handoff, with a normal buffer.
	slow.send = make(chan []byte, 1)
	appendOutput("live")
	check(slow, 137)
	check(live, 137)
}

func TestTerminalOutputReceiptAcrossTransports(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if err := st.UpsertMachine(ctx, &domain.Machine{ID: "mch_receipt", Name: "terminal host", Status: "online"}); err != nil {
		t.Fatal(err)
	}
	token := testMachineToken(t, st, "mch_receipt")
	term := postJSON[domain.TerminalSession](t, ts.URL+"/api/v1/terminal-sessions", map[string]any{"workspaceId": "ws_default", "machineId": "mch_receipt"})
	agentURL := "/api/v1/agentd/terminals/" + term.ID
	machineDo[map[string]string](t, http.MethodPost, ts.URL+agentURL+"/state", token, map[string]string{"status": "running"})
	agent, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(ts.URL, "http")+agentURL+"/ws", machineDial(token))
	if err != nil {
		t.Fatal(err)
	}
	defer agent.CloseNow()
	if resp.Header.Get("X-Tandemesh-Terminal-Receipts") != "1" {
		t.Fatal("missing output receipt capability")
	}
	receipt := "01ARZ3NDEKTSV4RRFFQ69G5FAV"
	frame, _ := json.Marshal(terminalFrame{Type: "output", Data: "one", Receipt: receipt})
	if err := agent.Write(ctx, websocket.MessageText, frame); err != nil {
		t.Fatal(err)
	}
	if ack := readTerminalFrame(t, ctx, agent, "output-ack"); ack.Receipt != receipt {
		t.Fatalf("ack %+v", ack)
	}
	// The sender may have missed an acknowledgment even though storage succeeded.
	machineDo[map[string]string](t, http.MethodPost, ts.URL+agentURL+"/output", token, map[string]string{"data": "one", "receipt": receipt})
	machineDo[map[string]string](t, http.MethodPost, ts.URL+agentURL+"/output", token, map[string]string{"data": "one", "receipt": "01ARZ3NDEKTSV4RRFFQ69G5FAW"})
	out, err := st.TerminalOutputSince(ctx, term.ID, 0)
	if err != nil || len(out) != 2 || out[0].Seq != 1 || out[1].Seq != 2 || out[0].Data != "one" || out[1].Data != "one" {
		t.Fatalf("output %+v: %v", out, err)
	}
}
