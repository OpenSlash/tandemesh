package api

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/store"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

const (
	reminderAfter  = 5 * time.Minute
	reminderRepeat = 10 * time.Minute
)

// StartReminders nudges chat channels about approvals that nobody handled.
func (s *Server) StartReminders(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.RemindOnce(ctx, time.Now().UTC())
		}
	}
}

// RemindOnce sends at most one reminder per approval per interval.
func (s *Server) RemindOnce(ctx context.Context, now time.Time) {
	items, _, err := s.store.ListApprovals(ctx, store.ApprovalFilter{Status: domain.ApprovalPending}, store.Page{Limit: 500})
	if err != nil {
		s.log.Warn("list approvals for reminders", "err", err)
		return
	}
	s.remindersMu.Lock()
	defer s.remindersMu.Unlock()
	if s.reminded == nil {
		s.reminded = map[string]time.Time{}
	}
	for _, a := range items {
		if now.Sub(a.RequestedAt) < reminderAfter {
			continue
		}
		if last, ok := s.reminded[a.ID]; ok && now.Sub(last) < reminderRepeat {
			continue
		}
		if s.sendReminder(ctx, a) {
			s.reminded[a.ID] = now
		}
	}
}

func (s *Server) sendReminder(ctx context.Context, a *domain.Approval) bool {
	text := fmt.Sprintf(
		"Reminder: approval `%s` for run `%s` is still pending.\nApprove: %s\nDeny: %s",
		a.Tool, a.RunID, s.approvalURL(a.ID, "approved"), s.approvalURL(a.ID, "denied"),
	)
	sent := false
	for _, n := range s.notifiers(ctx, integration.CapSend) {
		_, err := n.ad.Chat.Send(ctx, n.cred, integration.ChatMessage{Text: text})
		if errors.Is(err, integration.ErrNotConfigured) {
			continue
		}
		if err != nil {
			s.log.Warn("approval reminder", "provider", n.id(), "approval", a.ID, "err", err)
			continue
		}
		sent = true
	}
	return sent
}

// reminderState is embedded in Server.
type reminderState struct {
	remindersMu sync.Mutex
	reminded    map[string]time.Time
}
