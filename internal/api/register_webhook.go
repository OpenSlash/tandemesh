package api

import (
	"context"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// connectionHookURL is where a platform delivers events for a connection.
// Events are routed to workspaces through the connection's bindings.
func (s *Server) connectionHookURL(conn *domain.Connection) string {
	return strings.TrimRight(s.publicBaseURL(), "/") + "/webhooks/" + conn.Provider + "/" + conn.ID
}

func (s *Server) webhookSecret(ctx context.Context, conn *domain.Connection) string {
	if s.vault == nil {
		return ""
	}
	if stored, ok, err := s.vault.Ensure(ctx, conn.Provider, "webhook:"+conn.ID); err == nil && ok {
		return stored.AccessToken
	}
	return ""
}

func (s *Server) connectionWebhookURL(w http.ResponseWriter, r *http.Request) {
	conn, err := s.store.GetConnection(r.Context(), chi.URLParam(r, "id"))
	if err != nil || conn == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "connection not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"url": s.connectionHookURL(conn)})
}

// registerConnectionWebhook registers the connection's webhook for its own
// instance, or for every bound resource when it has none.
func (s *Server) registerConnectionWebhook(w http.ResponseWriter, r *http.Request) {
	conn, err := s.store.GetConnection(r.Context(), chi.URLParam(r, "id"))
	if err != nil || conn == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "connection not found")
		return
	}
	ad, ok := s.integrations.Get(conn.Provider)
	if !ok || ad.Registrar == nil {
		writeErr(w, http.StatusBadRequest, "E_UNSUPPORTED", "provider does not support automatic webhook registration")
		return
	}
	scopes := []string{conn.Instance}
	if conn.Instance == "" {
		scopes = nil
		bindings, _ := s.store.ListConnectionBindings(r.Context(), conn.ID)
		for _, b := range bindings {
			scopes = append(scopes, b.ExternalID)
		}
	}
	if len(scopes) == 0 {
		writeErr(w, http.StatusBadRequest, "E_UNBOUND", "bind a project before registering its webhook")
		return
	}
	url, secret := s.connectionHookURL(conn), s.webhookSecret(r.Context(), conn)
	cred := s.providerCredential(r.Context(), conn.Provider, conn.ID)
	var ids []string
	for _, scope := range scopes {
		id, err := ad.Registrar.RegisterWebhook(r.Context(), cred, scope, url, secret)
		if err != nil {
			writeErr(w, http.StatusBadGateway, "E_WEBHOOK", err.Error())
			return
		}
		ids = append(ids, id)
	}
	writeJSON(w, http.StatusOK, map[string]any{"webhookIds": ids, "url": url})
}
