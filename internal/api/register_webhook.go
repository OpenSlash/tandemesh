package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// connectionHookURL is where a platform delivers events for a connection.
// Events are routed to workspaces through the connection's bindings.
func (s *Server) connectionHookURL(conn *domain.Connection) string {
	return strings.TrimRight(s.webhookBaseURL(), "/") + "/webhooks/" + conn.Provider + "/" + conn.ID
}

// registrationHookURL names the hook inside the connection URL. Platforms that
// generate one signing secret per hook (Plane) use it to select that hook's
// secret during verification.
func (s *Server) registrationHookURL(conn *domain.Connection, scope string) string {
	base := s.connectionHookURL(conn)
	if scope == "" {
		return base
	}
	return base + "?hook=" + url.QueryEscape(scope)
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

// registerConnWebhook registers a webhook and persists a platform-generated
// signing secret when the provider returns one (Plane does, Jira does not).
func (s *Server) registerConnWebhook(ctx context.Context, ad *integration.Integration, conn *domain.Connection, cred integration.Credential, scope, url, secret string) (string, error) {
	if registrar, ok := integration.As[integration.WebhookSecretRegistrar](ad.Registrar); ok {
		id, generated, err := registrar.RegisterWebhookWithSecret(ctx, cred, scope, url, secret)
		if err != nil {
			return "", err
		}
		if generated != "" {
			if s.vault == nil {
				return id, fmt.Errorf("webhook %s was created but no vault is configured to store its signing secret", id)
			}
			if scope == "" {
				return id, fmt.Errorf("webhook %s was created but its generated signing secret has no scope", id)
			}
			if err := s.vault.Put(ctx, integration.Credential{
				Provider: conn.Provider, Subject: "webhook-hooks:" + conn.ID, AccessToken: "1",
			}); err != nil {
				return id, fmt.Errorf("webhook %s was created but recording its hook scope failed: %w", id, err)
			}
			if err := s.vault.Put(ctx, integration.Credential{
				Provider: conn.Provider, Subject: "webhook:" + conn.ID + ":" + scope, AccessToken: generated,
			}); err != nil {
				return id, fmt.Errorf("webhook %s was created but storing its per-hook signing secret failed: %w", id, err)
			}
		}
		return id, nil
	}
	return ad.Registrar.RegisterWebhook(ctx, cred, scope, url, secret)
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
	baseURL, secret := s.connectionHookURL(conn), s.webhookSecret(r.Context(), conn)
	cred := s.providerCredential(r.Context(), conn.Provider, conn.ID)
	var ids []string
	for _, scope := range scopes {
		id, err := s.registerConnWebhook(r.Context(), ad, conn, cred, scope, s.registrationHookURL(conn, scope), secret)
		if err != nil {
			writeErr(w, http.StatusBadGateway, "E_WEBHOOK", err.Error())
			return
		}
		ids = append(ids, id)
	}
	writeJSON(w, http.StatusOK, map[string]any{"webhookIds": ids, "url": baseURL})
}

// webhookBaseURL is where platforms deliver webhooks: the configured public
// address, else the Tailscale Funnel address of a plane on a laptop.
func (s *Server) webhookBaseURL() string {
	if s.cfg.PublicURL == "" {
		if funnel := s.tailnet.Load().FunnelURL(); funnel != "" {
			return funnel
		}
	}
	return s.publicBaseURL()
}
