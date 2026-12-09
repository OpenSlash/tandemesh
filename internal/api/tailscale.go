package api

import (
	"net/http"

	"github.com/OpenSlash/tandemesh/internal/tailnet"
)

// SetTailnet hands the server the embedded node once it has started. The
// node serves this server's handler, so it is stored atomically: requests
// can arrive on it before this returns.
func (s *Server) SetTailnet(node *tailnet.Node) {
	s.tailnet.Store(node)
}

func (s *Server) tailnetStatus(r *http.Request) tailnet.Status {
	return s.tailnet.Load().Status(r.Context())
}

// getTailscale reports the embedded node. The login URL would join the node
// to whoever opens it, so only owners and admins see the status.
func (s *Server) getTailscale(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "ws_default") {
		return
	}
	writeJSON(w, http.StatusOK, s.tailnetStatus(r))
}

// logoutTailscale signs the embedded node out so it can join another
// account; the status then carries a new login URL.
func (s *Server) logoutTailscale(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "ws_default") {
		return
	}
	if err := s.tailnet.Load().Logout(r.Context()); err != nil {
		writeErr(w, http.StatusConflict, "E_TAILNET", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.tailnetStatus(r))
}
