package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// Chat platforms deliver approval card presses over a long connection the
// plane opens (Slack Socket Mode, Feishu's long connection), so approving
// from chat works for a plane on this computer too.

// listenerStates reports each chat connection's long connection.
type listenerStates struct {
	mu sync.Mutex
	m  map[string]string // connection ID -> "connected" or the last error
}

func (l *listenerStates) set(connID, state string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.m == nil {
		l.m = map[string]string{}
	}
	if state == "" {
		delete(l.m, connID)
	} else {
		l.m[connID] = state
	}
}

func (l *listenerStates) get(connID string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.m[connID]
}

type chatListenTarget struct {
	conn *domain.Connection
	ad   *integration.Integration
	cred integration.Credential
}

// StartChatListeners keeps one long connection per chat app whose
// credential can hold one, reconciling as connections change.
func (s *Server) StartChatListeners(ctx context.Context) {
	running := map[string]context.CancelFunc{}
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	for {
		want := s.chatListenTargets(ctx)
		for key, cancel := range running {
			if _, ok := want[key]; !ok {
				cancel()
				delete(running, key)
			}
		}
		for key, t := range want {
			if _, ok := running[key]; ok {
				continue
			}
			lctx, cancel := context.WithCancel(ctx)
			running[key] = cancel
			go s.listenChat(lctx, t)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// chatListenTargets keys each target by connection and credential, so a
// changed credential reconnects; two connections of one app share a socket.
func (s *Server) chatListenTargets(ctx context.Context) map[string]chatListenTarget {
	out := map[string]chatListenTarget{}
	if s.store == nil || s.vault == nil || s.integrations == nil {
		return out
	}
	seen := map[string]bool{}
	for _, m := range s.integrations.List() {
		ad, ok := s.integrations.Get(m.ID)
		if !ok || ad.Listener == nil {
			continue
		}
		conns, err := s.store.ListConnections(ctx, m.ID)
		if err != nil {
			continue
		}
		for _, conn := range conns {
			cred, ok, err := s.vault.Ensure(ctx, m.ID, conn.ID)
			if !conn.Enabled || err != nil || !ok || !ad.Listener.CanListen(cred) {
				s.listeners.set(conn.ID, "")
				continue
			}
			sum := credentialHash(cred)
			if seen[sum] {
				continue
			}
			seen[sum] = true
			out[conn.ID+"|"+sum] = chatListenTarget{conn: conn, ad: ad, cred: cred}
		}
	}
	return out
}

func credentialHash(cred integration.Credential) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s\x00%s\x00%s\x00%s\x00%s", cred.Provider, cred.AccessToken, cred.Fields["appToken"], cred.Fields["appId"], cred.Fields["appSecret"])
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// listenChat reconnects with backoff until ctx ends.
func (s *Server) listenChat(ctx context.Context, t chatListenTarget) {
	defer s.listeners.set(t.conn.ID, "")
	provider := t.conn.Provider
	backoff := 5 * time.Second
	for ctx.Err() == nil {
		started := time.Now()
		s.listeners.set(t.conn.ID, "connected")
		err := t.ad.Listener.Listen(ctx, t.cred, func(ctx context.Context, a integration.ChatAction) string {
			return s.decideFromChat(ctx, provider, a)
		})
		if ctx.Err() != nil {
			return
		}
		if time.Since(started) > time.Minute {
			backoff = 5 * time.Second
		}
		if err != nil {
			s.listeners.set(t.conn.ID, err.Error())
			s.log.Warn("chat listener", "provider", provider, "connection", t.conn.ID, "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 2*time.Minute)
	}
}

// decideFromChat applies a card press and returns what replaces the card.
func (s *Server) decideFromChat(ctx context.Context, provider string, a integration.ChatAction) string {
	approval, err := s.store.GetApproval(ctx, a.ApprovalID)
	if err != nil || approval == nil {
		return "Approval not found."
	}
	by := provider
	if a.User != "" {
		by += ":" + a.User
	}
	ok, err := s.applyDecision(ctx, approval, a.Decision, by)
	if err != nil {
		s.log.Warn("chat approval", "provider", provider, "approval", approval.ID, "err", err)
		return "Could not record the decision; try again."
	}
	if !ok {
		if current, err := s.store.GetApproval(ctx, approval.ID); err == nil && current != nil {
			approval = current
		}
		return fmt.Sprintf("Already %s: %s", approval.Status, approval.Tool)
	}
	return fmt.Sprintf("%s %s by %s", strings.ToUpper(a.Decision[:1])+a.Decision[1:], approval.Tool, by)
}
