// Package live exposes a local, bidirectional agent session over WebSocket.
//
// It is the Tandemesh embedding of agent-bridge: the bridge owns one agent CLI
// or app-server process, streams its protocol messages to every connected
// client, and forwards client input back to the same process.
package live

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/OpenSlash/agent-bridge/protocol"
	remote "github.com/OpenSlash/agent-bridge/runtime"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/coder/websocket"
)

const maxHistory = 500

// Config describes the agent session a Bridge should own.
type Config struct {
	Command          string
	Transport        string
	WorkingDir       string
	SessionID        string
	RuntimeSessionID string
	Resume           bool
	Model            string
	PermissionMode   string
	SandboxMode      string
	Args             []string
	Token            string
	// SharedCodex joins a Codex conversation that is open in a terminal.
	// It must stay off in a sandbox: Codex's shared server runs outside it.
	SharedCodex bool
	// Env is added to the environment of an ACP agent.
	Env []string
	// BeforeTurn, when set, readies the agent's folder. It reports whether
	// the agent must start again to see it, which it then does in the same
	// conversation.
	BeforeTurn func() (restart bool, err error)
	// AfterTurn, when set, gets the frame that ends a turn before clients
	// do, and sends it on.
	AfterTurn func(end protocol.Message, send func(protocol.Message) error) error
}

// Bridge owns one local agent session and fans protocol messages out to
// connected clients.
type Bridge struct {
	cfg      Config
	activity activityTracker
	log      *slog.Logger

	mu        sync.Mutex
	session   remote.Session
	sessionID string
	runtimeID string
	history   []protocol.Message
	clients   map[*client]struct{}
	external  func(protocol.Message)
	started   bool
	lastErr   error
	catalog   []protocol.RuntimeCapability // native session models, listed once
}

type client struct {
	conn *websocket.Conn
	send chan []byte
}

// New creates a bridge; call Start to launch the agent.
func New(cfg Config, log *slog.Logger) *Bridge {
	if log == nil {
		log = slog.Default()
	}
	return &Bridge{cfg: cfg, log: log, clients: map[*client]struct{}{}}
}

// Start launches the agent and blocks until the process is ready.
func (b *Bridge) Start(ctx context.Context) error {
	b.mu.Lock()
	if b.started {
		b.mu.Unlock()
		return nil
	}
	b.mu.Unlock()

	var session remote.Session
	var id string
	var err error
	switch {
	case strings.EqualFold(b.cfg.Transport, "pty"):
		terminal := remote.NewPTYSession()
		id, err = terminal.Start(remote.PTYConfig{
			Command:    b.cfg.Command,
			Args:       b.cfg.Args,
			WorkingDir: b.cfg.WorkingDir,
		}, b.broadcast)
		session = terminal
	case strings.EqualFold(b.cfg.Transport, "acp"):
		client := remote.NewACPSession()
		b.observeActivity(client)
		id, err = client.Start(remote.ACPConfig{
			Command:    b.cfg.Command,
			Args:       b.cfg.Args,
			WorkingDir: b.cfg.WorkingDir,
			Env:        b.cfg.Env,
			SessionID:  b.cfg.RuntimeSessionID,
		}, b.broadcast)
		session = client
	default:
		service := remote.NewService()
		b.observeActivity(service)
		id, err = service.StartLocal(&remote.Config{
			Command:          b.cfg.Command,
			WorkingDir:       b.cfg.WorkingDir,
			SessionID:        b.cfg.SessionID,
			RuntimeSessionID: b.cfg.RuntimeSessionID,
			Resume:           b.cfg.Resume,
			Model:            b.cfg.Model,
			PermissionMode:   b.cfg.PermissionMode,
			SandboxMode:      b.cfg.SandboxMode,
			Args:             b.cfg.Args,
			SharedCodex:      b.cfg.SharedCodex,
		}, b.broadcast)
		session = service
	}
	if err != nil {
		return fmt.Errorf("start agent session: %w", err)
	}

	b.mu.Lock()
	b.session = session
	b.sessionID = id
	b.runtimeID = session.RuntimeID()
	b.started = true
	b.mu.Unlock()

	_ = b.broadcast(b.startKeepalive(session))

	go b.announceModels(session)

	b.log.Info("live session started",
		"session", id,
		"runtime", session.RuntimeID(),
		"runtimeSession", session.RuntimeSessionID())
	return nil
}

// startKeepalive is the first frame a session sends. Only a native session
// takes a permission and a sandbox mode; an ACP or terminal session names
// none, so clients offer no switch for them.
func (b *Bridge) startKeepalive(session remote.Session) protocol.Message {
	payload := protocol.KeepalivePayload{
		Mode:             "live",
		RuntimeSessionID: session.RuntimeSessionID(),
		Cwd:              b.cfg.WorkingDir,
	}
	if native, ok := session.(*remote.Service); ok {
		// The session's own, not the configured ones: a conversation joined
		// in a terminal keeps the modes it has there.
		payload.PermissionMode = native.CurrentPermissionMode()
		payload.SandboxMode = native.CurrentSandboxMode()
	}
	return protocol.Message{Type: protocol.TypeKeepalive, Payload: payload}
}

func (b *Bridge) broadcast(msg protocol.Message) error {
	b.nativeActivity(msg)
	if msg.Type == protocol.TypeTurnEnd && b.cfg.AfterTurn != nil {
		return b.cfg.AfterTurn(msg, b.relay)
	}
	return b.relay(msg)
}

func (b *Bridge) relay(msg protocol.Message) error {
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}

	b.mu.Lock()
	b.history = append(b.history, msg)
	if len(b.history) > maxHistory {
		b.history = b.history[len(b.history)-maxHistory:]
	}
	for c := range b.clients {
		select {
		case c.send <- data:
		default:
			// Slow client: drop this frame rather than blocking the agent.
		}
	}
	external := b.external
	b.mu.Unlock()
	if external != nil {
		external(msg)
	}
	return nil
}

// Warn tells the conversation about something that went wrong.
func (b *Bridge) Warn(text string) {
	_ = b.relay(protocol.Message{Type: protocol.TypeError, Payload: protocol.ErrorPayload{Code: "E_LIVE", Message: text}})
}

// History returns a copy of the recent protocol frames, for relay replay.
func (b *Bridge) History() []protocol.Message {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]protocol.Message(nil), b.history...)
}

// SetExternalSink receives every protocol frame in addition to local
// WebSocket clients. The plane tunnel uses it to relay the session.
func (b *Bridge) SetExternalSink(sink func(protocol.Message)) {
	b.mu.Lock()
	b.external = sink
	b.mu.Unlock()
}

// HandleMessage processes one client frame (for relay transports).
func (b *Bridge) HandleMessage(msg protocol.Message) error {
	return b.handleClientMessage(msg)
}

// Input forwards a user turn to the agent.
func (b *Bridge) Input(text string) error {
	b.mu.Lock()
	session := b.session
	b.mu.Unlock()
	if session == nil {
		return fmt.Errorf("session not started")
	}
	if b.cfg.BeforeTurn != nil {
		var err error
		if session, err = b.ready(session); err != nil {
			// The person waits for an answer; agentd's log is not one.
			b.Warn(err.Error())
			return err
		}
	}
	return session.SendInput(text)
}

// ready prepares the folder for a turn and starts the agent again when that
// needs it.
func (b *Bridge) ready(session remote.Session) (remote.Session, error) {
	restart, err := b.cfg.BeforeTurn()
	if err != nil || !restart {
		return session, err
	}
	thread := session.RuntimeSessionID()
	_ = session.Stop() // it may have ended already
	b.mu.Lock()
	b.started = false
	b.cfg.RuntimeSessionID = thread
	b.mu.Unlock()
	if err := b.Start(context.Background()); err != nil {
		b.mu.Lock()
		b.session = nil
		b.mu.Unlock()
		return nil, err
	}
	return b.currentSession(), nil
}

// Interrupt stops the current turn.
func (b *Bridge) Interrupt() error {
	b.mu.Lock()
	session := b.session
	b.mu.Unlock()
	if session == nil {
		return fmt.Errorf("session not started")
	}
	return session.Interrupt()
}

// RespondPermission resolves a permission request.
func (b *Bridge) RespondPermission(resp protocol.PermissionResponsePayload) error {
	b.mu.Lock()
	session := b.session
	b.mu.Unlock()
	if session == nil {
		return fmt.Errorf("session not started")
	}
	return session.RespondPermission(resp)
}

// Stop terminates the agent process.
func (b *Bridge) Stop() error {
	b.mu.Lock()
	session := b.session
	b.session = nil
	clients := b.clients
	b.clients = map[*client]struct{}{}
	b.mu.Unlock()
	for c := range clients {
		close(c.send)
	}
	if session == nil {
		return nil
	}
	return session.Stop()
}

// SessionID returns the stable proxy session id.
func (b *Bridge) SessionID() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.sessionID
}

// Runtime returns the detected runtime id.
func (b *Bridge) Runtime() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.runtimeID
}

// Handler returns the HTTP handler serving /ws and /healthz.
func (b *Bridge) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		b.mu.Lock()
		started, lastErr := b.started, b.lastErr
		b.mu.Unlock()
		if !started || lastErr != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("not ready"))
			return
		}
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/ws", b.handleWS)
	return mux
}

func (b *Bridge) authorized(r *http.Request) bool {
	if b.cfg.Token == "" {
		return true
	}
	if r.URL.Query().Get("token") == b.cfg.Token {
		return true
	}
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	return strings.TrimPrefix(header, "Bearer ") == b.cfg.Token
}

func (b *Bridge) handleWS(w http.ResponseWriter, r *http.Request) {
	if !b.authorized(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		InsecureSkipVerify: true, // local/Tailscale embedding; callers may serve behind TLS.
	})
	if err != nil {
		return
	}
	conn.SetReadLimit(domain.LiveFrameLimit)
	c := &client{conn: conn, send: make(chan []byte, 256)}

	b.mu.Lock()
	if !b.started {
		b.mu.Unlock()
		_ = conn.Close(websocket.StatusTryAgainLater, "session not started")
		return
	}
	history := append([]protocol.Message(nil), b.history...)
	b.clients[c] = struct{}{}
	b.mu.Unlock()

	go b.writeLoop(c)
	for _, msg := range history {
		if data, err := json.Marshal(msg); err == nil {
			select {
			case c.send <- data:
			default:
			}
		}
	}
	b.readLoop(c)
}

func (b *Bridge) writeLoop(c *client) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	for data := range c.send {
		wctx, wcancel := context.WithTimeout(ctx, 10*time.Second)
		err := c.conn.Write(wctx, websocket.MessageText, data)
		wcancel()
		if err != nil {
			return
		}
	}
	_ = c.conn.Close(websocket.StatusNormalClosure, "")
}

func (b *Bridge) readLoop(c *client) {
	defer func() {
		b.mu.Lock()
		delete(b.clients, c)
		b.mu.Unlock()
		_ = c.conn.Close(websocket.StatusNormalClosure, "")
	}()

	for {
		_, data, err := c.conn.Read(context.Background())
		if err != nil {
			return
		}
		var msg protocol.Message
		if err := json.Unmarshal(data, &msg); err != nil {
			b.sendError(c, "invalid message: "+err.Error())
			continue
		}
		if err := b.handleClientMessage(msg); err != nil {
			b.sendError(c, err.Error())
		}
	}
}

func (b *Bridge) sendError(c *client, text string) {
	data, _ := json.Marshal(protocol.Message{
		Type:    protocol.TypeError,
		Payload: protocol.ErrorPayload{Code: "E_BRIDGE", Message: text},
	})
	select {
	case c.send <- data:
	default:
	}
}

func (b *Bridge) handleClientMessage(msg protocol.Message) error {
	raw, err := json.Marshal(msg.Payload)
	if err != nil {
		return err
	}
	switch msg.Type {
	case protocol.TypeInput:
		var payload protocol.InputPayload
		if err := json.Unmarshal(raw, &payload); err != nil {
			return err
		}
		return b.Input(payload.Data)
	case protocol.TypePermissionResponse:
		var payload protocol.PermissionResponsePayload
		if err := json.Unmarshal(raw, &payload); err != nil {
			return err
		}
		return b.RespondPermission(payload)
	case protocol.TypeControl:
		var payload protocol.ControlPayload
		if err := json.Unmarshal(raw, &payload); err != nil {
			return err
		}
		switch payload.Action {
		case "interrupt", "stop":
			return b.Interrupt()
		}
		return nil
	case protocol.TypeListCommands:
		var payload protocol.ListCommandsPayload
		if err := json.Unmarshal(raw, &payload); err != nil {
			return err
		}
		b.reply(protocol.Message{Type: protocol.TypeListCommandsResponse, Payload: b.listCommands(payload)})
		return nil
	case protocol.TypeListDir:
		var payload protocol.ListDirPayload
		if err := json.Unmarshal(raw, &payload); err != nil {
			return err
		}
		b.reply(protocol.Message{Type: protocol.TypeListDirResponse, Payload: b.listDir(payload)})
		return nil
	case protocol.TypeSessionConfig:
		return b.sessionConfig(raw)
	default:
		return nil
	}
}
