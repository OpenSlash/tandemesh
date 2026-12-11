package api

import "net/http"

// requireCommandAuthor guards saving shell commands that run on the plane
// host (automation prechecks). They run with the plane's privileges, so only a workspace owner or admin may save
// them, and never an assistant run: it reads untrusted tickets and messages
// and could be talked into it.
func (s *Server) requireCommandAuthor(w http.ResponseWriter, r *http.Request, workspaceID string) bool {
	if _, ok := assistantClaims(r.Context()); ok {
		writeErr(w, http.StatusForbidden, "E_FORBIDDEN", "an assistant cannot save commands that run on the plane")
		return false
	}
	return s.requireAdmin(w, r, workspaceID)
}
