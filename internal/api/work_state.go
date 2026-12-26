package api

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// Work is a current observation, never a command or durable execution record.
type workState struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	MachineID   string    `json:"machineId"`
	Folder      string    `json:"folder"`
	Title       string    `json:"title"`
	Kind        string    `json:"kind"`
	Online      bool      `json:"online"`
	State       string    `json:"state"`
	Source      string    `json:"source"`
	UpdatedAt   time.Time `json:"updatedAt"`
	Stale       bool      `json:"stale"`
}

type attentionSnapshot struct {
	Items []*domain.AttentionItem `json:"items"`
	Work  []workState             `json:"work"`
}

func (s *Server) workSnapshot(ctx context.Context, scope []string, items []*domain.AttentionItem) (attentionSnapshot, error) {
	out := attentionSnapshot{Items: items, Work: []workState{}}
	chats, paused, err := s.store.WorkConversations(ctx, scope)
	if err != nil {
		return out, err
	}
	now := time.Now().UTC()
	// The legacy endpoint keeps its original behavior. Expired program hints
	// are not active requests in the current-work view.
	out.Items = slices.DeleteFunc(out.Items, func(item *domain.AttentionItem) bool {
		return item.Reason == "terminal" && now.Sub(item.Since) > programHintTTL
	})
	for _, c := range chats {
		w := workState{ID: c.ID, WorkspaceID: c.WorkspaceID, MachineID: c.MachineID, Folder: c.CWD, Title: c.Title, Kind: "conversation", Source: c.Transport, State: "unknown", UpdatedAt: c.UpdatedAt}
		if w.Source == "" {
			w.Source = "plane"
		}
		if c.Status == "active" {
			s.live.observe(&w, c.HostID, now)
		}
		if pause, ok := paused[c.ID]; ok {
			out.Items = append(out.Items, directItem(w, "paused", fmt.Sprintf("queue:%d", pause.Seq), pause.Since))
			if w.State != "waiting" {
				w.State = "paused"
				w.Source = "queue"
				w.UpdatedAt = pause.Since
			}
		}
		if w.State == "waiting" {
			out.Items = append(out.Items, directItem(w, "direct", "direct:"+w.ID, w.UpdatedAt))
		}
		out.Work = append(out.Work, w)
	}
	terminals, err := s.store.WorkTerminals(ctx, scope)
	if err != nil {
		return out, err
	}
	if err := s.attachProgramStatus(ctx, terminals...); err != nil {
		return out, err
	}
	for _, t := range terminals {
		s.terms.mu.Lock()
		room := s.terms.rooms[t.ID]
		online := room != nil && room.agent != nil
		s.terms.mu.Unlock()
		out.Work = append(out.Work, terminalWork(t, online, now))
	}
	// Work to review stays last: it can wait, a blocked agent cannot.
	slices.SortStableFunc(out.Items, func(a, b *domain.AttentionItem) int {
		if review := a.Reason == domain.AttentionReview; review != (b.Reason == domain.AttentionReview) {
			if review {
				return 1
			}
			return -1
		}
		return a.Since.Compare(b.Since)
	})
	slices.SortStableFunc(out.Work, func(a, b workState) int {
		if a.MachineID != b.MachineID {
			return strings.Compare(a.MachineID, b.MachineID)
		}
		if a.WorkspaceID != b.WorkspaceID {
			return strings.Compare(a.WorkspaceID, b.WorkspaceID)
		}
		return strings.Compare(a.Folder, b.Folder)
	})
	return out, nil
}

func directItem(w workState, reason, ref string, since time.Time) *domain.AttentionItem {
	return &domain.AttentionItem{Attention: domain.Attention{Reason: reason, Since: since, Ref: ref}, WorkspaceID: w.WorkspaceID, Title: w.Title, ConversationID: w.ID}
}

func (h *liveHub) observe(w *workState, hostID string, now time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	host := h.hosts[hostID]
	if host == nil || host.conversationID != w.ID {
		return
	}
	w.UpdatedAt = host.lastSeen
	if now.Sub(host.lastSeen) > 20*time.Second {
		w.Stale = true
		return
	}
	w.Online = true
	switch {
	case len(h.asks[hostID]) > 0:
		w.State = "waiting"
		for _, ask := range h.asks[hostID] {
			if ask.at.Before(w.UpdatedAt) {
				w.UpdatedAt = ask.at
			}
		}
	case h.turns[hostID] != "" || h.dispatching[hostID]:
		w.State = "working"
	case host.outcome != "":
		w.State = host.outcome
		w.UpdatedAt = host.finished
	default:
		w.State = "idle"
	}
}

const programHintTTL = 5 * time.Minute

func terminalWork(t *domain.TerminalSession, online bool, now time.Time) workState {
	w := workState{ID: t.ID, WorkspaceID: t.WorkspaceID, MachineID: t.MachineID, Folder: t.Cwd, Title: t.Shell, Kind: "terminal", Online: online, State: "unknown", Source: "plane", UpdatedAt: t.CreatedAt}
	if t.LastSeenAt != nil {
		w.UpdatedAt = *t.LastSeenAt
	}
	if t.Status == "pending" {
		w.State = "starting"
		return w
	}
	// An OSC report is a hint, not proof that a process or permission is still live.
	var best int
	for _, r := range t.ProgramStatus {
		rank := map[string]int{"blocked": 5, "error": 4, "working": 3, "done": 2, "idle": 1}[r.State]
		stale := now.Sub(r.UpdatedAt) > programHintTTL
		if !stale {
			rank += 10
		}
		if rank < best || rank == best && !r.UpdatedAt.After(w.UpdatedAt) {
			continue
		}
		best = rank
		w.UpdatedAt = r.UpdatedAt
		w.Source = "osc7501"
		w.Stale = stale
		w.State = map[string]string{"blocked": "input", "error": "failed", "working": "working", "done": "completed", "idle": "idle"}[r.State]
		if stale || w.State == "" {
			w.State = "unknown"
		}
	}
	return w
}
