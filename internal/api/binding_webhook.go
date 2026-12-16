package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// registerBindingWebhook registers the connection's webhook for one binding.
func (s *Server) registerBindingWebhook(w http.ResponseWriter, r *http.Request) {
	conn, err := s.store.GetConnection(r.Context(), chi.URLParam(r, "id"))
	if err != nil || conn == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "connection not found")
		return
	}
	binding, err := s.store.GetBinding(r.Context(), chi.URLParam(r, "bindingId"))
	if err != nil || binding == nil || binding.ConnectionID != conn.ID {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "binding not found")
		return
	}
	if !s.requireWorkspace(w, r, binding.WorkspaceID) {
		return
	}
	ad, ok := s.integrations.Get(conn.Provider)
	if !ok || ad.Registrar == nil {
		writeErr(w, http.StatusBadRequest, "E_UNSUPPORTED", "provider does not support webhook registration")
		return
	}
	url := s.registrationHookURL(conn, binding.ExternalID)
	webhookID, err := s.registerConnWebhook(r.Context(), ad, conn, s.providerCredential(r.Context(), conn.Provider, conn.ID), binding.ExternalID, url, s.webhookSecret(r.Context(), conn))
	if err != nil {
		writeErr(w, http.StatusBadGateway, "E_WEBHOOK", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"webhookId": webhookID, "url": s.connectionHookURL(conn), "bindingId": binding.ID})
}
