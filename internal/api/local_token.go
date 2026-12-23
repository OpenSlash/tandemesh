package api

import (
	"context"
	"net/http"
	"strings"

	"github.com/OpenSlash/tandemesh/internal/tailnet"
)

// localTokenAuth protects browser/API traffic with either the per-install
// desktop token or a paired mobile bearer token. Pairing exchange and agentd
// endpoints use their own credential flows.
func (s *Server) localTokenAuth(next http.Handler) http.Handler {
	localToken := strings.TrimSpace(s.cfg.LocalToken)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := authenticatedMachine(r.Context()); ok {
			next.ServeHTTP(w, r)
			return
		}
		if _, ok := assistantClaims(r.Context()); ok {
			next.ServeHTTP(w, r)
			return
		}
		switch {
		case r.URL.Path == "/healthz", r.URL.Path == "/readyz", r.URL.Path == "/metrics":
			next.ServeHTTP(w, r)
			return
		case r.URL.Path == "/api/v1/machines/register":
			// Registration authenticates with the join token in its body.
			next.ServeHTTP(w, r)
			return
		case strings.HasPrefix(r.URL.Path, tailnet.WebhookPrefix) && tailnet.ViaFunnel(r.Context()):
			// A platform delivering through Funnel has no console token; the
			// webhook must be signed instead, which verification enforces.
			next.ServeHTTP(w, r)
			return
		case r.URL.Path == "/api/v1/mobile/pairings/exchange":
			next.ServeHTTP(w, r)
			return
		case isOAuthReturn(r.URL.Path):
			// The platform sends the browser back here, often a browser
			// without the console's token; the signed state cookie
			// authenticates these instead.
			next.ServeHTTP(w, r)
			return
		case strings.HasPrefix(r.URL.Path, "/api/v1/acp/icons/"):
			// Public registry icons are loaded via CSS mask/img, which cannot
			// attach an Authorization header. They contain no private data.
			next.ServeHTTP(w, r)
			return
		}

		presented := bearerCredential(r)
		if presented == "" {
			if cookie, err := r.Cookie("tandemesh_local_token"); err == nil {
				presented = cookie.Value
			}
		}
		if query := strings.TrimSpace(r.URL.Query().Get("token")); query != "" {
			presented = query
		}

		if presented != "" {
			if localToken != "" && constantTimeEqual(presented, localToken) {
				if r.URL.Query().Get("token") != "" {
					http.SetCookie(w, &http.Cookie{Name: "tandemesh_local_token", Value: localToken, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode})
				}
				next.ServeHTTP(w, r)
				return
			}
			user, err := s.mobileUser(r.Context(), presented)
			if err != nil {
				// Not 401: the app takes that as its pairing having been removed.
				s.log.Warn("check mobile token", "error", err)
				writeErr(w, http.StatusServiceUnavailable, "E_UNAVAILABLE", "could not check the device token, try again")
				return
			}
			if user != "" {
				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), mobileUserContextKey{}, user)))
				return
			}
			if localToken != "" || strings.HasPrefix(presented, mobileTokenPrefix) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
		}
		if localToken == "" {
			next.ServeHTTP(w, r)
			return
		}
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	})
}

// isOAuthReturn reports the pages a platform redirects the browser to after
// sign-in or app setup.
func isOAuthReturn(path string) bool {
	if path == "/oauth/result" {
		return true
	}
	rest, ok := strings.CutPrefix(path, "/api/v1/integrations/")
	if !ok {
		return false
	}
	switch {
	case rest == "flow", rest == "github/app/callback", rest == "github/app/manifest/callback", rest == "github/app/manifest/form":
		return true
	case strings.HasSuffix(rest, "/oauth/callback") && strings.Count(rest, "/") == 2:
		return true
	}
	return false
}
