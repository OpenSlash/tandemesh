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
		if !scopeAllows(claims, r.URL.Path) {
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

// scopeAllows reports whether a token's scope reaches path. A task run's
// token reaches its own tools and, when its workspace has any, documents.
func scopeAllows(claims assistant.Claims, path string) bool {
	switch claims.Scope {
	case "":
		return true
	case assistant.ScopeDocs:
		return path == assistant.DocsMCPPath || strings.HasPrefix(path, "/api/v1/context/")
	case assistant.ScopeRun:
		if path == assistant.RunMCPPath || claims.RunID != "" && path == "/api/v1/runs/"+claims.RunID+"/outcome" {
			return true
		}
		return claims.Docs && strings.HasPrefix(path, "/api/v1/context/")
	}
	return false
}
