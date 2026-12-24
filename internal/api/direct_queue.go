package api

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/store"
)

var directInputID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,80}$`)

type directQueueRequest struct {
	Action string `json:"operation"`
	State  string `json:"state"`
	ID     string `json:"id"`
	Text   string `json:"text"`
}

type directSnapshot struct {
	Items    []store.DirectInput `json:"items"`
	Dispatch string              `json:"dispatch,omitempty"`
	Ack      string              `json:"ack,omitempty"`
}

// Scope to the stored binding, not a caller-supplied conversation id or a
// runtime session match. Standalone bridge tunnels retain legacy behavior.
func (s *Server) startDirectQueue(h *liveHost) error {
	ctx := context.Background()
	c, err := s.store.GetConversationByHostID(ctx, h.id)
	if err != nil {
		return err
	}
	if c == nil || c.MachineID == "" || c.MachineID != h.machineID || c.ID != s.live.conversationFor(h.id) || c.Status == "closed" {
		return nil
	}
	h.queueID = c.ID
	s.live.mu.Lock()
	h.isolated = c.Isolated
	h.guest = domain.GuestIDOf(c.CreatedBy)
	s.live.mu.Unlock()
	if err := s.store.RecoverDirectQueue(ctx, c.ID); err != nil {
		return err
	}
	s.live.idle(h.id)
	s.live.answer(h.id, "")
	return s.updateDirectQueue(h, "", "", nil)
}

func (s *Server) queueClient(h *liveHost, client *liveConn, data []byte) {
	h.queueMu.Lock()
	defer h.queueMu.Unlock()
	if h.queueID == "" {
		if data != nil {
			s.queueError(client)
		}
		return
	}
	if data == nil {
		if err := s.updateDirectQueue(h, "attach", "", client); err != nil {
			s.queueError(client)
		}
		return
	}
	var frame struct {
		Payload directQueueRequest `json:"payload"`
	}
	s.live.mu.Lock()
	allowed := s.live.hosts[h.id] == h && h.controller == client
	s.live.mu.Unlock()
	if !allowed || json.Unmarshal(data, &frame) != nil || !directInputID.MatchString(frame.Payload.ID) {
		s.queueError(client)
		return
	}
	q := frame.Payload
	ctx := context.Background()
	var err error
	switch q.Action {
	case "add":
		if strings.TrimSpace(q.Text) == "" || len(q.Text) > 64<<10 {
			s.queueError(client)
			return
		}
		err = s.store.EnqueueDirect(ctx, h.queueID, q.ID, q.Text)
	case "cancel":
		err = s.store.MoveDirectInput(ctx, h.queueID, q.ID, "queued", "cancelled")
	case "dismiss":
		// Explicitly skip a stopped head; never retry it on behalf of the user.
		if q.State != "failed" && q.State != "uncertain" {
			s.queueError(client)
			return
		}
		err = s.store.MoveDirectInput(ctx, h.queueID, q.ID, q.State, "cancelled")
	default:
		s.queueError(client)
		return
	}
	if err == nil {
		err = s.updateDirectQueue(h, "", q.ID, nil)
	}
	if err != nil {
		s.log.Warn("update Direct queue", "error", err)
		s.queueError(client)
	}
}

func (s *Server) queueError(c *liveConn) {
	if err := c.write(errorFrame("E_QUEUE", "Queue update not confirmed; check the session before resending.")); err != nil {
		s.log.Debug("queue client left", "error", err)
	}
}

func (s *Server) queueTurn(h *liveHost, event string, data []byte) error {
	if h.queueID == "" {
		return nil
	}
	if event == "turn-end" {
		var end struct {
			Payload struct {
				Status string `json:"status"`
			} `json:"payload"`
		}
		if err := json.Unmarshal(data, &end); err != nil {
			return err
		}
		if end.Payload.Status != "completed" && end.Payload.Status != "success" {
			event = "failed"
		}
	}
	return s.updateDirectQueue(h, event, "", nil)
}

// queueMu orders durable claims, notifications and writes per host. A write
// is not a receipt: only the bridge's turn-start moves sending to running.
func (s *Server) updateDirectQueue(h *liveHost, event, ack string, only *liveConn) error {
	ctx := context.Background()
	s.live.mu.Lock()
	current := s.live.hosts[h.id] == h
	s.live.mu.Unlock()
	if !current {
		return errors.New("replaced Direct host")
	}
	items, err := s.store.DirectQueue(ctx, h.queueID)
	if err != nil {
		return err
	}
	var send string
	if only == nil && len(items) > 0 {
		head := &items[0]
		next := ""
		switch {
		case event == "turn-start" && head.State == "sending":
			next = "running"
		case event == "turn-end" && head.State == "running":
			next = "done"
		case event == "failed" && head.State == "running":
			next = "failed"
		case (event == "timeout" || event == "failed" || event == "error") && head.State == "sending":
			next = "uncertain"
		}
		if next != "" {
			if err := s.store.MoveDirectInput(ctx, h.queueID, head.ID, head.State, next); err != nil {
				return err
			}
			head.State = next
			if next == "done" {
				items = items[1:]
			}
			if next == "uncertain" {
				s.live.idle(h.id)
			}
		}
		if len(items) > 0 && items[0].State == "queued" && s.live.activity(h.id) == "" {
			c, err := s.store.GetConversation(ctx, h.queueID)
			if err != nil {
				return err
			}
			if c == nil || c.HostID != h.id || c.Status != "active" || c.MachineID != h.machineID {
				return errors.New("inactive Direct binding")
			}
			if err := s.store.MoveDirectInput(ctx, h.queueID, items[0].ID, "queued", "sending"); err != nil {
				return err
			}
			items[0].State = "sending"
			send = items[0].Text
			s.live.markDispatching(h.id)
		}
	}
	payload := directSnapshot{Items: items, Ack: ack}
	if send != "" {
		payload.Dispatch = items[0].ID
	}
	snapshot := mustJSON(struct {
		Type    string         `json:"type"`
		Payload directSnapshot `json:"payload"`
	}{"direct-queue", payload})
	if only != nil {
		return only.write(snapshot)
	}
	s.live.broadcast(h, snapshot)
	if send == "" {
		return nil
	}
	data := mustJSON(map[string]any{"type": "input", "payload": map[string]string{"data": send}})
	s.persistLiveFrame(h.id, data)
	if err := h.tunnel.write(data); err != nil {
		return s.updateDirectQueue(h, "timeout", "", nil)
	}
	id := items[0].ID
	time.AfterFunc(30*time.Second, func() {
		h.queueMu.Lock()
		defer h.queueMu.Unlock()
		pending, err := s.store.DirectQueue(ctx, h.queueID)
		if err == nil && len(pending) > 0 && pending[0].ID == id && pending[0].State == "sending" {
			err = s.updateDirectQueue(h, "timeout", "", nil)
		}
		if err != nil {
			s.log.Warn("check Direct receipt", "error", err)
		}
	})
	return nil
}
