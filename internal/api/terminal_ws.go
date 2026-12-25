package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/go-chi/chi/v5"
	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// Terminals stream over WebSockets: agentd keeps one per running terminal,
// each viewer one per open panel, and the plane relays between them. Output
// is still stored first, so a viewer that reconnects replays what it missed
// and agentd's HTTP endpoints keep working for daemons without the socket.

// terminalFrame is one message on a terminal socket, either way.
type terminalFrame struct {
	Receipt  string                  `json:"receipt,omitempty"`
	Lease    uint64                  `json:"lease,omitempty"`
	Type     string                  `json:"type"` // input, output, resize, terminal, close, closeIfIdle
	Data     string                  `json:"data,omitempty"`
	Seq      int                     `json:"seq,omitempty"`
	Cols     int                     `json:"cols,omitempty"`
	Rows     int                     `json:"rows,omitempty"`
	Terminal *domain.TerminalSession `json:"terminal,omitempty"`
	// Old marks output replayed long after it was printed: whoever asked the
	// terminal something in it is not waiting for the answer any more.
	Old bool `json:"old,omitempty"`
}

// terminalFrameLimit bounds one frame; agentd reads the PTY 32 KiB at a time.
const terminalFrameLimit = 1 << 20

// A viewer that falls this far behind is dropped; it reconnects and replays.
const terminalViewerBuffer = 256

type terminalPeer struct {
	replaying bool // protected by terminalHub.mu once attached
	managed   bool // opted in to connection-scoped control frames
	conn      *websocket.Conn
	send      chan []byte
	done      chan struct{}
	once      sync.Once
}

func newTerminalPeer(conn *websocket.Conn) *terminalPeer {
	return &terminalPeer{conn: conn, send: make(chan []byte, terminalViewerBuffer), done: make(chan struct{})}
}

func (p *terminalPeer) stop() { p.once.Do(func() { close(p.done) }) }

// offer queues a frame without blocking the relay; a peer that cannot keep
// up is stopped.
func (p *terminalPeer) offer(data []byte) {
	select {
	case p.send <- data:
	case <-p.done:
	default:
		p.stop()
	}
}

// pump writes queued frames until the peer stops or the socket fails.
func (p *terminalPeer) pump() {
	defer p.stop()
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-p.done:
			return
		case data := <-p.send:
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			err := p.conn.Write(ctx, websocket.MessageText, data)
			cancel()
			if err != nil {
				return
			}
		case <-ping.C:
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			err := p.conn.Ping(ctx)
			cancel()
			if err != nil {
				return
			}
		}
	}
}

type terminalRoom struct {
	users    int // protected by terminalHub.mu
	inputMu  sync.Mutex
	outputMu sync.Mutex    // orders persisted output, broadcast and replay handoff
	writer   *terminalPeer // protected by inputMu, as is lease
	lease    uint64
	agent    *terminalPeer
	viewers  map[*terminalPeer]struct{}
}

// terminalHub is the in-memory relay of terminal sockets.
type terminalHub struct {
	mu    sync.Mutex
	rooms map[string]*terminalRoom
}

func newTerminalHub() *terminalHub { return &terminalHub{rooms: map[string]*terminalRoom{}} }

func (h *terminalHub) room(id string) *terminalRoom {
	r := h.rooms[id]
	if r == nil {
		r = &terminalRoom{viewers: map[*terminalPeer]struct{}{}}
		h.rooms[id] = r
	}
	return r
}

func (h *terminalHub) dropIfEmpty(id string) {
	if r := h.rooms[id]; r != nil && r.agent == nil && len(r.viewers) == 0 && r.users == 0 {
		delete(h.rooms, id)
	}
}

// toAgent sends a frame to the terminal's agentd and reports whether one is
// connected.
func (h *terminalHub) toAgent(id string, f terminalFrame) bool {
	data, err := json.Marshal(f)
	if err != nil {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	r := h.rooms[id]
	if r == nil || r.agent == nil {
		return false
	}
	r.agent.offer(data)
	return true
}

func (h *terminalHub) toViewers(id string, f terminalFrame) {
	data, err := json.Marshal(f)
	if err != nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if r := h.rooms[id]; r != nil {
		for v := range r.viewers {
			if f.Type == "output" && v.replaying {
				continue
			}
			v.offer(data)
		}
	}
}

// terminalInputTo delivers input to the terminal: straight to its agentd
// over the socket, or stored for an agentd that polls.
func (s *Server) terminalInputTo(ctx context.Context, id, data string) error {
	if s.terms.toAgent(id, terminalFrame{Type: "input", Data: data}) {
		return nil
	}
	return s.store.AppendTerminalInput(ctx, id, data)
}

func validTerminalReceipt(receipt string) bool {
	if receipt == "" {
		return true
	}
	id, err := ulid.ParseStrict(receipt)
	return err == nil && id.String() == receipt
}

// terminalOutputFrom stores output and passes new events to the terminal's viewers.
func (s *Server) terminalOutputFrom(ctx context.Context, id, data, receipt string) error {
	room, unpin := s.terms.pin(id)
	defer unpin()
	room.outputMu.Lock()
	defer room.outputMu.Unlock()
	seq, added, err := s.store.AppendTerminalOutputOnce(ctx, id, data, receipt)
	if err != nil {
		return err
	}
	if added {
		s.terms.toViewers(id, terminalFrame{Type: "output", Seq: seq, Data: data})
	}
	return nil
}

// A live frame ahead of the replay would advance the viewer cursor past
// unread history. Stay on persisted pages until an empty read and the switch
// to live delivery can happen together, between two output appends. Never
// wait for a slow reader while holding a room or relay lock.
func (s *Server) replayTerminal(ctx context.Context, id string, peer *terminalPeer, after int) error {
	room, unpin := s.terms.pin(id)
	defer unpin()
	for {
		room.outputMu.Lock()
		events, err := s.store.TerminalOutputPage(ctx, id, after, 64)
		if err == nil && len(events) == 0 {
			s.terms.mu.Lock()
			peer.replaying = false
			s.terms.mu.Unlock()
		}
		room.outputMu.Unlock()
		if err != nil || len(events) == 0 {
			return err
		}
		for _, e := range events {
			data, err := json.Marshal(terminalFrame{Type: "output", Seq: e.Seq, Data: e.Data, Old: time.Since(e.CreatedAt) > 5*time.Second})
			if err != nil {
				return err
			}
			select {
			case peer.send <- data:
				after = e.Seq
			case <-peer.done:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
}

// terminalChanged tells viewers the terminal's state or program status moved.
func (s *Server) terminalChanged(ctx context.Context, id string) {
	t, err := s.store.GetTerminalSession(ctx, id)
	if err != nil || t == nil {
		return
	}
	if err := s.attachProgramStatus(ctx, t); err != nil {
		return
	}
	s.terms.toViewers(id, terminalFrame{Type: "terminal", Terminal: t})
}

// viewTerminal streams a terminal to a browser: the session, output after
// ?after=, then everything new. Input and resizes come back the same way.
func (s *Server) viewTerminal(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	t, err := s.store.GetTerminalSession(ctx, chi.URLParam(r, "id"))
	if err != nil || t == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "terminal session not found")
		return
	}
	if !s.requireWorkspace(w, r, t.WorkspaceID) {
		return
	}
	// The desktop app proxies to a remote plane under another Host, so the
	// origin cannot be matched; the credential checked above is the boundary,
	// as for live hosts' sockets.
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	conn.SetReadLimit(terminalFrameLimit)
	peer := newTerminalPeer(conn)
	mode := r.URL.Query().Get("mode")
	peer.managed = mode != ""
	peer.replaying = true
	leave := s.terms.join(t.ID, peer, (mode != "" && mode != "auto") || t.Status == "closed" || t.Status == "exited")
	defer func() {
		peer.stop()
		leave()
		_ = conn.CloseNow()
	}()
	go peer.pump()

	if err := s.attachProgramStatus(ctx, t); err == nil {
		if data, err := json.Marshal(terminalFrame{Type: "terminal", Terminal: t}); err == nil {
			peer.offer(data)
		}
	}
	after, _ := strconv.Atoi(r.URL.Query().Get("after"))
	// Read the socket during long replays too, so ping replies and disconnects
	// are processed even when this viewer has many pages of history.
	go func() {
		if err := s.replayTerminal(ctx, t.ID, peer, after); err != nil {
			if ctx.Err() == nil {
				s.log.Warn("replay terminal output", "terminal", t.ID, "err", err)
			}
			peer.stop()
		}
	}()

	go func() {
		<-peer.done
		_ = conn.CloseNow()
	}()
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		var f terminalFrame
		if json.Unmarshal(data, &f) != nil {
			continue
		}
		if t.Status == "closed" || t.Status == "exited" {
			continue // a viewer attaches again once it is reopened
		}
		if err := s.terminalAction(ctx, t.ID, peer, f); err != nil && !errors.Is(err, errTerminalViewer) {
			s.log.Warn("terminal action", "terminal", t.ID, "err", err)
		}
	}
}

// agentdTerminalSocket is agentd's side of a running terminal: output in,
// input, resizes and close out.
func (s *Server) agentdTerminalSocket(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	t, err := s.store.GetTerminalSession(ctx, chi.URLParam(r, "id"))
	if err != nil || t == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "terminal session not found")
		return
	}
	if t.Status == "closed" {
		writeErr(w, http.StatusGone, "E_TERMINAL_DONE", "terminal session closed")
		return
	}
	if staleTerminal(r, t) {
		writeTerminalStale(w)
		return
	}
	// Advertise receipts in the upgrade, not by assuming a successful write persisted data.
	w.Header().Set("X-Tandemesh-Terminal-Receipts", "1")
	// Daemons are not browsers; machineAuth checked the token and that the
	// terminal is this machine's.
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	conn.SetReadLimit(terminalFrameLimit)
	peer := newTerminalPeer(conn)
	s.terms.mu.Lock()
	room := s.terms.room(t.ID)
	if room.agent != nil {
		room.agent.stop() // a reconnect replaces the old socket
	}
	room.agent = peer
	s.terms.mu.Unlock()
	defer func() {
		peer.stop()
		s.terms.mu.Lock()
		if room := s.terms.rooms[t.ID]; room != nil && room.agent == peer {
			room.agent = nil
			s.terms.dropIfEmpty(t.ID)
		}
		s.terms.mu.Unlock()
		_ = conn.CloseNow()
	}()
	go peer.pump()

	// Reopened while this was connecting: the socket is an old shell's.
	if now, err := s.store.GetTerminalSession(ctx, t.ID); err != nil || now == nil || now.Starts != t.Starts {
		return
	}
	// What was asked while it was not connected.
	if data, err := json.Marshal(terminalFrame{Type: "resize", Cols: t.Cols, Rows: t.Rows}); err == nil && t.Cols > 0 && t.Rows > 0 {
		peer.offer(data)
	}
	if pending, err := s.store.TakeTerminalInputs(ctx, t.ID); err == nil {
		for _, in := range pending {
			if data, err := json.Marshal(terminalFrame{Type: "input", Data: in.Data}); err == nil {
				peer.offer(data)
			}
		}
	}

	go func() {
		<-peer.done
		_ = conn.CloseNow()
	}()
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		var f terminalFrame
		if json.Unmarshal(data, &f) != nil || f.Type != "output" || f.Data == "" {
			continue
		}
		if !validTerminalReceipt(f.Receipt) {
			continue
		}
		if err := s.terminalOutputFrom(ctx, t.ID, f.Data, f.Receipt); err != nil {
			s.log.Warn("terminal output", "terminal", t.ID, "err", err)
			return // No receipt: the sender can retry the same event.
		}
		if f.Receipt != "" {
			ack, err := json.Marshal(terminalFrame{Type: "output-ack", Receipt: f.Receipt})
			if err != nil {
				return
			}
			peer.offer(ack)
		}
	}
}

// closeTerminalAgent tells agentd to end the shell now rather than at its
// next poll.
func (s *Server) closeTerminalAgent(id string) {
	s.terms.toAgent(id, terminalFrame{Type: "close"})
}

// closeIdleSessionTerminals asks agentd to close an archived session's side
// terminals that sit at their prompt. One running a program stays, for the
// person to close: archiving says the work is done, not that a dev server
// or a build may be killed.
func (s *Server) closeIdleSessionTerminals(ctx context.Context, sessionID string) {
	terminals, err := s.store.RunningSessionTerminals(ctx, sessionID)
	if err != nil {
		s.log.Warn("archived session terminals", "session", sessionID, "err", err)
		return
	}
	for _, t := range terminals {
		s.terms.toAgent(t.ID, terminalFrame{Type: "closeIfIdle"})
	}
}

func (s *Server) sessionArchived(ctx context.Context, sessionID string) bool {
	if sessionID == "" {
		return false
	}
	sess, err := s.store.GetAgentSession(ctx, sessionID)
	return err == nil && sess != nil && sess.Status == "archived"
}
