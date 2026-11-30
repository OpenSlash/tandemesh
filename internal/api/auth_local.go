package api

import (
	"context"
	"net/http"
)

func (s *Server) identityUser(r *http.Request) string {
	if user := r.Header.Get("X-Tandemesh-User"); user != "" {
		return user
	}
	if s.cfg.User != "" {
		return s.cfg.User
	}
	return "me"
}

func userOfContext(ctx context.Context) string {
	user, _ := ctx.Value(userContextKey{}).(string)
	return user
}

func (s *Server) authMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"name": userOf(r), "local": true})
}

func (s *Server) authLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: "tandemesh_session", Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
	w.WriteHeader(http.StatusNoContent)
}
