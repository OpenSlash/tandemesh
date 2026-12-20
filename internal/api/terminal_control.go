package api

import (
	"context"
	"errors"
	"fmt"
)

// Pin the room before waiting on either stream lock. A room without viewers or
// agentd must survive concurrent HTTP input and a new controller attaching.
// Never wait for this lock or SQLite while holding the hub's relay lock.
func (h *terminalHub) pin(id string) (*terminalRoom, func()) {
	h.mu.Lock()
	room := h.room(id)
	room.users++
	h.mu.Unlock()
	return room, func() {
		h.mu.Lock()
		room.users--
		h.dropIfEmpty(id)
		h.mu.Unlock()
	}
}

func (h *terminalHub) lockInput(id string) (*terminalRoom, func()) {
	room, unpin := h.pin(id)
	room.inputMu.Lock()
	return room, func() {
		room.inputMu.Unlock()
		unpin()
	}
}

// Control belongs to a single connection. A new lease on the same connection
// also invalidates input buffered before a release and subsequent takeover.
func (room *terminalRoom) grant(next *terminalPeer) {
	if prev := room.writer; prev != nil && prev != next {
		prev.offer([]byte(`{"type":"control"}`))
	}
	room.writer = next
	if next == nil {
		return
	}
	room.lease++
	if next.managed {
		next.offer([]byte(fmt.Sprintf(`{"type":"control","lease":%d}`, room.lease)))
	}
}

func (h *terminalHub) join(id string, peer *terminalPeer, watch bool) func() {
	room, unlock := h.lockInput(id)
	h.mu.Lock()
	room.viewers[peer] = struct{}{}
	h.mu.Unlock()
	if !watch && room.writer == nil {
		room.grant(peer)
	} else if peer.managed {
		peer.offer([]byte(`{"type":"control"}`))
	}
	unlock()
	return func() {
		room, unlock := h.lockInput(id)
		defer unlock()
		if room.writer == peer {
			room.grant(nil)
		}
		h.mu.Lock()
		delete(room.viewers, peer)
		h.mu.Unlock()
	}
}

var errTerminalViewer = errors.New("terminal input requires control of the attached socket")

// Legacy HTTP input is available only with no attached viewers. Checking the
// grant and forwarding the action share one ordering with handover, including
// the polling fallback when agentd is not connected to the relay.
func (s *Server) terminalAction(ctx context.Context, id string, peer *terminalPeer, f terminalFrame) error {
	room, unlock := s.terms.lockInput(id)
	defer unlock()
	if peer == nil {
		if len(room.viewers) > 0 {
			return errTerminalViewer
		}
	} else {
		if peer.managed && f.Type == "takeover" {
			room.grant(peer)
			return nil
		}
		if room.writer != peer || (peer.managed && f.Lease != room.lease) {
			return errTerminalViewer
		}
		if f.Type == "release" {
			room.grant(nil)
			return nil
		}
	}
	switch f.Type {
	case "input":
		if f.Data != "" {
			return s.terminalInputTo(ctx, id, f.Data)
		}
	case "resize":
		if f.Cols < 2 || f.Cols > 500 || f.Rows < 1 || f.Rows > 200 {
			return nil
		}
		if err := s.store.SetTerminalSize(ctx, id, f.Cols, f.Rows); err != nil {
			return fmt.Errorf("set terminal size: %w", err)
		}
		s.terms.toAgent(id, terminalFrame{Type: "resize", Cols: f.Cols, Rows: f.Rows})
	}
	return nil
}
