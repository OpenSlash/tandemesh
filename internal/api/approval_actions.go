package api

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

const approvalTTL = 24 * time.Hour

func (s *Server) approvalToken(id, decision string, exp int64) string {
	mac := hmac.New(sha256.New, []byte(s.cfg.ApprovalKey))
	fmt.Fprintf(mac, "%s|%s|%d", id, decision, exp)
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *Server) approvalURL(id, decision string) string {
	exp := time.Now().Add(approvalTTL).Unix()
	token := s.approvalToken(id, decision, exp)
	base := s.cfg.ExternalURL()
	return fmt.Sprintf("%s/api/v1/approvals/%s/decide?decision=%s&exp=%d&token=%s", base, id, decision, exp, token)
}

// notifiers returns the integrations that support capability c, with the
// default credential of each. Integrations without a stored credential are
// skipped, so connecting a new chat platform is enough to receive cards.
func (s *Server) notifiers(ctx context.Context, c integration.Capability) []notifier {
	if s.vault == nil || s.integrations == nil {
		return nil
	}
	var out []notifier
	for _, m := range s.integrations.List() {
		ad, ok := s.integrations.Get(m.ID)
		if !ok || !ad.Supported(c) {
			continue
		}
		cred, ok, err := s.vault.Ensure(ctx, m.ID, "default")
		if err != nil {
			s.log.Warn("notifier credential", "provider", m.ID, "err", err)
			continue
		}
		if !ok {
			// Connections authorized before a default copy was kept.
			cred, ok = s.chatConnectionCredential(ctx, m.ID)
		}
		if ok {
			out = append(out, notifier{ad: ad, cred: s.withConnectionChannel(ctx, cred)})
		}
	}
	return out
}

func (s *Server) chatConnectionCredential(ctx context.Context, provider string) (integration.Credential, bool) {
	if s.store == nil {
		return integration.Credential{}, false
	}
	conns, err := s.store.ListConnections(ctx, provider)
	if err != nil {
		return integration.Credential{}, false
	}
	for _, conn := range conns {
		if !conn.Enabled {
			continue
		}
		if cred, ok, err := s.vault.Ensure(ctx, provider, conn.ID); err == nil && ok && cred.AccessToken != "" {
			return cred, true
		}
	}
	return integration.Credential{}, false
}

// withConnectionChannel posts to the channel the chat connection names, so
// one chosen or changed after connecting is used.
func (s *Server) withConnectionChannel(ctx context.Context, cred integration.Credential) integration.Credential {
	if s.store == nil {
		return cred
	}
	conns, err := s.store.ListConnections(ctx, cred.Provider)
	if err != nil {
		return cred
	}
	for _, conn := range conns {
		if conn.Enabled && conn.Instance != "" {
			fields := make(map[string]string, len(cred.Fields)+1)
			for k, v := range cred.Fields {
				fields[k] = v
			}
			fields["channel"] = conn.Instance
			cred.Fields = fields
			return cred
		}
	}
	return cred
}

type notifier struct {
	ad   *integration.Integration
	cred integration.Credential
}

func (n notifier) id() string { return n.ad.Manifest.ID }

// approvalMessageRef prefixes the provider so a decision can update the card
// on the platform that posted it.
func approvalMessageRef(provider, ref string) string { return provider + "/" + ref }

func splitApprovalMessageRef(ref string) (provider, rest string, ok bool) {
	provider, rest, ok = strings.Cut(ref, "/")
	return provider, rest, ok && provider != "" && rest != ""
}

// notifyApproval fans out approval cards to every connected integration that
// can carry one.
func (s *Server) notifyApproval(ctx context.Context, approval *domain.Approval) {
	// The approval card below is the chat message, so the notification
	// posts nothing itself.
	if run, err := s.store.GetRun(ctx, approval.RunID); err == nil && run != nil {
		s.openAttention(ctx, &domain.Notification{
			WorkspaceID: run.WorkspaceID, Type: "approval.requested", UserID: s.ownerOf(ctx, run),
			Title: "需要审批：" + approval.Tool, Body: approval.Command, Link: "/runs?scope=all&filter=attention",
			DedupeKey: "approval:" + approval.ID,
		}, "")
	}
	card := integration.ApprovalCard{
		ApprovalID: approval.ID,
		RunID:      approval.RunID,
		Tool:       approval.Tool,
		Command:    approval.Command,
		Risk:       approval.Risk,
		ApproveURL: s.approvalURL(approval.ID, "approved"),
		DenyURL:    s.approvalURL(approval.ID, "denied"),
	}
	for _, n := range s.notifiers(ctx, integration.CapApprove) {
		ref, err := n.ad.Approver.RequestApproval(ctx, n.cred, card)
		if errors.Is(err, integration.ErrNotConfigured) {
			continue
		}
		if err != nil {
			s.log.Warn("approval card", "provider", n.id(), "approval", approval.ID, "err", err)
			continue
		}
		// One card is updated after the decision; the first editable one wins.
		if ref != "" && approval.MessageRef == "" {
			approval.MessageRef = approvalMessageRef(n.id(), ref)
			if err := s.store.SetApprovalMessageRef(ctx, approval.ID, approval.MessageRef); err != nil {
				s.log.Warn("store approval message ref", "approval", approval.ID, "err", err)
			}
		}
	}
}

// updateApprovalCard edits the posted card after a decision.
func (s *Server) updateApprovalCard(ctx context.Context, approval *domain.Approval, by, decision string) {
	provider, ref, ok := splitApprovalMessageRef(approval.MessageRef)
	if !ok || s.vault == nil {
		return
	}
	ad, ok := s.integrations.Get(provider)
	if !ok || ad.Chat == nil {
		return
	}
	cred, ok, err := s.vault.Ensure(ctx, provider, "default")
	if err != nil {
		return
	}
	if !ok {
		if cred, ok = s.chatConnectionCredential(ctx, provider); !ok {
			return
		}
	}
	text := fmt.Sprintf("%s approval %s by %s", strings.Title(decision), approval.Tool, by)
	err = ad.Chat.Update(ctx, cred, ref, integration.ChatMessage{Text: text})
	if err != nil && !errors.Is(err, integration.ErrUnsupported) {
		s.log.Warn("approval card update", "provider", provider, "approval", approval.ID, "err", err)
	}
}

// approvalCallback handles the signed links embedded in approval cards.
func (s *Server) approvalCallback(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	decision := r.URL.Query().Get("decision")
	expRaw := r.URL.Query().Get("exp")
	token := r.URL.Query().Get("token")

	if decision != domain.ApprovalApproved && decision != domain.ApprovalDenied {
		http.Error(w, "invalid decision", http.StatusBadRequest)
		return
	}
	exp, err := strconv.ParseInt(expRaw, 10, 64)
	if err != nil || time.Now().Unix() > exp {
		http.Error(w, "link expired", http.StatusGone)
		return
	}
	want := s.approvalToken(id, decision, exp)
	if !hmac.Equal([]byte(want), []byte(token)) {
		http.Error(w, "invalid token", http.StatusUnauthorized)
		return
	}

	approval, err := s.store.GetApproval(r.Context(), id)
	if err != nil || approval == nil {
		http.Error(w, "approval not found", http.StatusNotFound)
		return
	}
	if approval.Status != domain.ApprovalPending {
		writeApprovalPage(w, "Already decided", "This approval is "+approval.Status+".")
		return
	}

	if ok, err := s.applyDecision(r.Context(), approval, decision, "link"); err != nil || !ok {
		http.Error(w, "could not record decision", http.StatusConflict)
		return
	}
	writeApprovalPage(w, strings.Title(decision), "Run "+approval.RunID+" will continue.")
}

func writeApprovalPage(w http.ResponseWriter, title, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, `<!doctype html><html><head><meta charset="utf-8"><title>%s</title>
<style>body{font-family:system-ui;background:#08090a;color:#e8e8e8;display:flex;align-items:center;justify-content:center;height:100vh;margin:0}
main{border:1px solid #2a2d31;padding:32px 40px;border-radius:12px;background:#0e0f11}h1{font-size:18px;margin:0 0 8px}p{color:#8a8f98;margin:0}</style>
</head><body><main><h1>%s</h1><p>%s</p></main></body></html>`, title, title, body)
}
