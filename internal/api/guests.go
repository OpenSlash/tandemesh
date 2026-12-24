package api

import (
	"errors"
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
		ID: "gst_" + ulid.Make().String(), WorkspaceID: workspaceID, Name: req.Name, Role: req.Role,
		CreatedBy: s.actingUser(r), InviteExpiresAt: now.Add(guestInviteTTL),
		ExpiresAt: now.AddDate(0, 0, days), CreatedAt: now,
	}
	if err := s.store.CreateGuest(r.Context(), guest, hashCredential(invite)); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	s.auditGuest(r, guest, guest.CreatedBy, "guest.invite")
	// The only time the secret leaves the plane; the store has its hash.
	writeJSON(w, http.StatusCreated, map[string]any{"guest": guest, "invite": invite, "hosts": s.safeMobileHosts(r)})
}

func (s *Server) revokeGuest(w http.ResponseWriter, r *http.Request) {
	workspaceID, id := chi.URLParam(r, "id"), chi.URLParam(r, "guest")
	if !s.requireGuestManager(w, r, workspaceID) {
		return
	}
	err := s.store.RevokeGuest(r.Context(), workspaceID, id, time.Now())
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "guest not found")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	s.auditGuest(r, &domain.Guest{ID: id, WorkspaceID: workspaceID}, s.actingUser(r), "guest.revoke")
	// The access is gone already; one that fails to stop must not say otherwise.
	runs, err := s.store.ActiveRunsBy(r.Context(), domain.GuestActor(id))
	if err != nil {
		s.log.Warn("list the guest's runs", "guest", id, "err", err)
	}
	for _, run := range runs {
		if _, err := s.cancelRunNow(r.Context(), run, s.actingUser(r)); err != nil {
			s.log.Warn("stop the guest's run", "run", run, "err", err)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) auditGuest(r *http.Request, guest *domain.Guest, actor, action string) {
	entry := &domain.AuditLog{ID: "aud_" + ulid.Make().String(), WorkspaceID: guest.WorkspaceID,
		Actor: actor, Action: action, Resource: guest.ID, Detail: guest.Name}
	if err := s.store.CreateAuditLog(r.Context(), entry); err != nil {
		s.log.Warn("audit log", "err", err)
	}
}
