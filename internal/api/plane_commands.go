package api

import (
	"net/http"
	"slices"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// requireCommandAuthor guards saving shell commands that run on the plane
// host (workflow script and parallel steps, automation prechecks). They run
// with the plane's privileges, so only a workspace owner or admin may save
// them, and never an assistant run: it reads untrusted tickets and messages
// and could be talked into it.
func (s *Server) requireCommandAuthor(w http.ResponseWriter, r *http.Request, workspaceID string) bool {
	if _, ok := assistantClaims(r.Context()); ok {
		writeErr(w, http.StatusForbidden, "E_FORBIDDEN", "an assistant cannot save commands that run on the plane")
		return false
	}
	return s.requireAdmin(w, r, workspaceID)
}

// planeCommands lists the commands a workflow runs on the plane host, by
// node, so an edit that leaves them alone needs no extra rights.
func planeCommands(nodes []domain.WorkflowNode) []string {
	var out []string
	for _, n := range nodes {
		if n.Command != "" {
			out = append(out, n.ID+"\x00"+n.Command)
		}
		for _, c := range n.Commands {
			out = append(out, n.ID+"\x00"+c)
		}
	}
	slices.Sort(out)
	return out
}

// commandsAdded reports whether next runs a command on the plane that prev
// does not.
func commandsAdded(prev, next []domain.WorkflowNode) bool {
	old := planeCommands(prev)
	for _, c := range planeCommands(next) {
		if _, found := slices.BinarySearch(old, c); !found {
			return true
		}
	}
	return false
}
