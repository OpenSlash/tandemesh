package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/assistant"
)

type assistantContextKey struct{}

// assistantTokenAuth accepts the tokens assistant runs get for the plane's MCP
// server. A token acts for the user who opened the assistant session, and
// only on the REST API: not on agentd routes or the browser's WebSocket.
func (s *Server) assistantTokenAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := bearerCredential(r)
		if !strings.HasPrefix(token, assistant.TokenPrefix) {
			next.ServeHTTP(w, r)
			return
		}
		claims, err := assistant.Verify([]byte(s.cfg.SessionKey), token, time.Now())
		if err != nil || !strings.HasPrefix(r.URL.Path, "/api/v1/") || isMachineOnlyPath(r.URL.Path) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		// A task run's token reads documents and nothing else.
		if claims.Scope == assistant.ScopeDocs && r.URL.Path != assistant.DocsMCPPath && !strings.HasPrefix(r.URL.Path, "/api/v1/context/") {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), assistantContextKey{}, claims)))
	})
}

func assistantClaims(ctx context.Context) (assistant.Claims, bool) {
	c, ok := ctx.Value(assistantContextKey{}).(assistant.Claims)
	return c, ok
}
