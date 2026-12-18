package api

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/OpenSlash/tandemesh/internal/brand"
)

func (s *Server) isPublicProfile() bool {
	return strings.EqualFold(s.cfg.Profile, "public")
}

func (s *Server) publicBaseURL() string { return s.cfg.ExternalURL() }

func (s *Server) oauthBaseURL() string {
	mode := strings.ToLower(s.cfg.OAuthRedirect)
	if mode == "public" || (mode != "loopback" && s.isPublicProfile()) {
		return s.publicBaseURL()
	}
	return s.cfg.LocalURL()
}

func (s *Server) publicAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.isPublicProfile() || !strings.EqualFold(s.cfg.AuthMode, "basic") {
			next.ServeHTTP(w, r)
			return
		}
		if _, ok := authenticatedMachine(r.Context()); ok {
			next.ServeHTTP(w, r)
			return
		}
		if _, ok := assistantClaims(r.Context()); ok {
			next.ServeHTTP(w, r)
			return
		}
		path := r.URL.Path
		if path == "/api/v1/machines/register" {
			next.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(path, "/webhooks/") || strings.HasPrefix(path, "/api/v1/integrations/") && strings.HasSuffix(path, "/oauth/callback") ||
			path == "/healthz" || path == "/readyz" || path == "/metrics" || path == "/api/v1/capabilities" {
			next.ServeHTTP(w, r)
			return
		}
		user, password, ok := r.BasicAuth()
		if !ok || user != "admin" || subtle.ConstantTimeCompare([]byte(password), []byte(s.cfg.AdminPassword)) != 1 {
			w.Header().Set("WWW-Authenticate", `Basic realm="`+brand.Name+`"`)
			http.Error(w, "authentication required", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) capabilities(w http.ResponseWriter, r *http.Request) {
	mode := strings.ToLower(s.cfg.OAuthRedirect)
	oauthRedirect := s.oauthBaseURL()
	writeJSON(w, http.StatusOK, map[string]any{
		"profile":       s.cfg.Profile,
		"authMode":      s.cfg.AuthMode,
		"publicUrl":     s.publicBaseURL(),
		"oauthRedirect": oauthRedirect,
		"loopbackOAuth": !s.isPublicProfile() || mode == "loopback",
		"publicOAuth":   s.isPublicProfile() || mode == "public",
		// Platforms can deliver webhooks to a public plane, or to one on a
		// laptop through Tailscale Funnel.
		"webhook": (s.isPublicProfile() && strings.HasPrefix(s.publicBaseURL(), "https://")) || s.tailnet.Load().FunnelURL() != "",
		"polling": true,
	})
}
