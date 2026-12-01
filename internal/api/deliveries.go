package api

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// requireHookTarget checks access to a webhook target: an automation belongs to
// a workspace, a connection to none.
func (s *Server) requireHookTarget(w http.ResponseWriter, r *http.Request, target string) bool {
	if strings.HasPrefix(target, "conn_") {
		if conn, err := s.store.GetConnection(r.Context(), target); err != nil || conn == nil {
			writeErr(w, http.StatusNotFound, "E_CONNECTION", "connection not found")
			return false
		}
		return true
	}
	automation, err := s.store.GetAutomation(r.Context(), target)
	if err != nil || automation == nil {
		writeErr(w, http.StatusNotFound, "E_AUTOMATION", "automation not found")
		return false
	}
	return s.requireWorkspace(w, r, automation.WorkspaceID)
}

func (s *Server) listWebhookDeliveries(w http.ResponseWriter, r *http.Request) {
	automationID := chi.URLParam(r, "automation")
	if automationID != "" && !s.requireHookTarget(w, r, automationID) {
		return
	}
	items, err := s.store.ListWebhookDeliveries(r.Context(), automationID, 50)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if items == nil {
		items = []*domain.WebhookDelivery{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
