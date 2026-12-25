package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/store"
)

const (
	guestInvitePrefix = "tmi_"
	guestTokenPrefix  = "tmg_"
	guestInviteTTL    = 7 * 24 * time.Hour
	guestDefaultDays  = 30
	guestMaxDays      = 365
)

// requireGuestManager guards inviting and removing people. An assistant may
// not, even for an owner: it reads untrusted content and could be talked
// into letting someone in.
func (s *Server) requireGuestManager(w http.ResponseWriter, r *http.Request, workspaceID string) bool {
	if _, ok := assistantClaims(r.Context()); ok {
		writeErr(w, http.StatusForbidden, "E_FORBIDDEN", "an assistant cannot manage guests")
		return false
	}
	return s.requireAdmin(w, r, workspaceID)
}

func (s *Server) listGuests(w http.ResponseWriter, r *http.Request) {
	workspaceID := chi.URLParam(r, "id")
	if !s.requireGuestManager(w, r, workspaceID) {
		return
	}
	guests, err := s.store.ListGuests(r.Context(), workspaceID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": guests})
}

type inviteGuestRequest struct {
	Name string `json:"name"`
	Role string `json:"role"`
	// ExpiresInDays is how long the access lasts, not the invitation.
	ExpiresInDays *int `json:"expiresInDays"`
	// Isolate is on when left out.
	Isolate *bool `json:"isolate"`
}

func (s *Server) inviteGuest(w http.ResponseWriter, r *http.Request) {
	workspaceID := chi.URLParam(r, "id")
	if !s.requireGuestManager(w, r, workspaceID) {
		return
	}
	var req inviteGuestRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BAD_REQUEST", "invalid JSON body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || len([]rune(req.Name)) > 80 {
		writeErr(w, http.StatusBadRequest, "E_BAD_REQUEST", "name must be 1 to 80 characters")
		return
	}
	if req.Role == "" {
		req.Role = domain.GuestViewer
	}
	if req.Role != domain.GuestViewer && req.Role != domain.GuestCollaborator {
		writeErr(w, http.StatusBadRequest, "E_BAD_REQUEST", "role must be viewer or collaborator")
		return
	}
	unisolated := req.Isolate != nil && !*req.Isolate
	if unisolated && req.Role != domain.GuestCollaborator {
		writeErr(w, http.StatusBadRequest, "E_BAD_REQUEST", "isolate is for collaborators")
		return
	}
	days := guestDefaultDays
	if req.ExpiresInDays != nil {
		days = *req.ExpiresInDays
	}
	if days < 1 || days > guestMaxDays {
		writeErr(w, http.StatusBadRequest, "E_BAD_REQUEST", "expiresInDays must be 1 to 365")
		return
	}
	workspace, err := s.store.GetWorkspace(r.Context(), workspaceID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if workspace == nil || workspace.DisabledAt != nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "workspace not found")
		return
	}
	secret, err := randomHex(32)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_INTERNAL", "generate invitation")
		return
	}
	invite := guestInvitePrefix + secret
	now := time.Now().UTC()
	guest := &domain.Guest{
		ID: "gst_" + ulid.Make().String(), WorkspaceID: workspaceID, Name: req.Name, Role: req.Role, Unisolated: unisolated,
		CreatedBy: s.actingUser(r), InviteExpiresAt: now.Add(guestInviteTTL),
		ExpiresAt: now.AddDate(0, 0, days), CreatedAt: now,
	}
	if err := s.store.CreateGuest(r.Context(), guest, hashCredential(invite)); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	action := "guest.invite"
	if unisolated {
		action = "guest.invite_unisolated"
	}
	s.auditGuest(r, guest, guest.CreatedBy, action)
	// The only time the secret leaves the plane; the store has its hash.
	writeJSON(w, http.StatusCreated, map[string]any{"guest": guest, "invite": invite, "hosts": s.guestHosts(r)})
}

// guestHosts is where a guest can reach this plane: also over the internet
// when that is open to guests, though not to phones.
func (s *Server) guestHosts(r *http.Request) []mobileHost {
	hosts := s.safeMobileHosts(r)
	public := s.tailnet.Load().GuestURL()
	if public == "" {
		return hosts
	}
	return append([]mobileHost{{URL: public, Host: strings.TrimPrefix(public, "https://"), Kind: "funnel", Name: "Tailscale Funnel"}}, hosts...)
}

func (s *Server) revokeGuest(w http.ResponseWriter, r *http.Request) {
	workspaceID, id := chi.URLParam(r, "id"), chi.URLParam(r, "guest")
	if !s.requireGuestManager(w, r, workspaceID) {
		return
	}
	ended := s.store.RevokeGuest(r.Context(), workspaceID, id, time.Now())
	if ended != nil && !errors.Is(ended, store.ErrNotFound) {
		writeErr(w, http.StatusInternalServerError, "E_DB", ended.Error())
		return
	}
	if ended == nil {
		s.auditGuest(r, &domain.Guest{ID: id, WorkspaceID: workspaceID}, s.actingUser(r), "guest.revoke")
	}
	// Also for a guest who was removed before: a run may have failed to stop then.
	stopped, err := s.stopGuestRuns(r, workspaceID, id)
	if err != nil {
		s.log.Warn("stop the guest's runs", "guest", id, "err", err)
		writeErr(w, http.StatusInternalServerError, "E_GUEST_RUNS", "the access has ended, but an agent the guest started could not be stopped; try again")
		return
	}
	chats, err := s.stopGuestChats(r.Context(), workspaceID, id)
	if err != nil {
		s.log.Warn("stop the guest's conversations", "guest", id, "err", err)
		writeErr(w, http.StatusInternalServerError, "E_GUEST_RUNS", "the access has ended, but an agent the guest started could not be stopped; try again")
		return
	}
	if ended != nil && stopped+chats == 0 {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "guest not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// stopGuestRuns cancels what a guest of the workspace still has running.
func (s *Server) stopGuestRuns(r *http.Request, workspaceID, id string) (int, error) {
	ids, err := s.store.ActiveRunsBy(r.Context(), domain.GuestActor(id))
	if err != nil {
		return 0, err
	}
	stopped := 0
	var failed error
	for _, runID := range ids {
		run, err := s.store.GetRun(r.Context(), runID)
		if err == nil && (run == nil || run.WorkspaceID != workspaceID) {
			continue
		}
		if err == nil {
			_, err = s.cancelRunNow(r.Context(), runID, s.actingUser(r))
		}
		if err != nil {
			failed = errors.Join(failed, fmt.Errorf("run %s: %w", runID, err))
			continue
		}
		stopped++
	}
	return stopped, failed
}

func (s *Server) auditGuest(r *http.Request, guest *domain.Guest, actor, action string) {
	entry := &domain.AuditLog{ID: "aud_" + ulid.Make().String(), WorkspaceID: guest.WorkspaceID,
		Actor: actor, Action: action, Resource: guest.ID, Detail: guest.Name}
	if err := s.store.CreateAuditLog(r.Context(), entry); err != nil {
		s.log.Warn("audit log", "err", err)
	}
}
