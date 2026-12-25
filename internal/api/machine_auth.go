package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
)

// machineTokenHeader carries the credential a machine receives at
// registration. It is separate from Authorization, which a desktop agent
// already uses for the plane's local token.
const machineTokenHeader = "X-Tandemesh-Machine-Token"

type machineContextKey struct{}

func hashMachineToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// issueMachineToken creates a fresh credential for a machine; registering
// again rotates it.
func (s *Server) issueMachineToken(ctx context.Context, machineID string) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := "mtk_" + hex.EncodeToString(raw)
	if err := s.store.SetMachineTokenHash(ctx, machineID, hashMachineToken(token)); err != nil {
		return "", err
	}
	return token, nil
}

func (s *Server) machineForToken(ctx context.Context, token string) (string, bool) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", false
	}
	id, ok, err := s.store.MachineByTokenHash(ctx, hashMachineToken(token))
	return id, err == nil && ok
}

// authenticatedMachine reports the machine a request was authenticated as.
func authenticatedMachine(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(machineContextKey{}).(string)
	return id, ok && id != ""
}

func isMachineOnlyPath(path string) bool {
	return strings.HasPrefix(path, "/api/v1/agentd/") || path == "/ws"
}

// machineAuth authenticates daemon traffic. Daemon-only routes require a
// machine token for the machine they act on; a few shared routes (heartbeat,
// approvals) also accept one so remote machines need no browser credential.
func (s *Server) machineAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := r.Header.Get(machineTokenHeader)
		if r.URL.Path == "/ws" {
			token = r.URL.Query().Get("token")
		}
		machineOnly := isMachineOnlyPath(r.URL.Path)
		if !machineOnly && (token == "" || !machineSharedPath(r)) {
			next.ServeHTTP(w, r)
			return
		}
		id, ok := s.machineForToken(r.Context(), token)
		if !ok {
			writeErr(w, http.StatusUnauthorized, "E_MACHINE_TOKEN", "invalid machine credentials")
			return
		}
		if !s.machineOwns(r, id) {
			writeErr(w, http.StatusForbidden, "E_MACHINE_SCOPE", "request is outside this machine")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), machineContextKey{}, id)))
	})
}

// machineSharedPath lists non-daemon routes a machine token may call.
func machineSharedPath(r *http.Request) bool {
	path := r.URL.Path
	switch {
	case r.Method == http.MethodPost && path == "/api/v1/approvals":
		return true
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/approvals/") && strings.Count(path, "/") == 4:
		return true
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/machines/") && strings.HasSuffix(path, "/heartbeat"):
		return true
	}
	return false
}

// machineOwns rejects requests that name another machine or its runs.
func (s *Server) machineOwns(r *http.Request, id string) bool {
	if named := r.URL.Query().Get("machineId"); named != "" && named != id {
		return false
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	// parts: api v1 <group> <id> ...
	if len(parts) < 4 {
		return true
	}
	switch {
	case parts[2] == "machines":
		return parts[3] == id
	case parts[2] != "agentd":
		return true
	}
	if len(parts) < 5 {
		return true
	}
	ctx, ref := r.Context(), parts[4]
	switch parts[3] {
	case "machine-jobs", "history-scans":
		return ref == id
	case "runs":
		return s.runOwnedBy(r, ref, id)
	case "questions":
		q, err := s.store.GetAgentQuestion(ctx, ref)
		return err == nil && q != nil && s.runOwnedBy(r, q.RunID, id)
	case "terminals":
		t, err := s.store.GetTerminalSession(ctx, ref)
		return err == nil && t != nil && t.MachineID == id
	case "previews":
		p := s.previews.get(ref)
		return p != nil && p.machineID == id
	case "git-jobs":
		j, err := s.store.GetGitJob(ctx, ref)
		return err == nil && j != nil && j.MachineID == id
	case "worktree-cleanups":
		c, err := s.store.GetWorktreeCleanup(ctx, ref)
		return err == nil && c != nil && c.MachineID == id
	}
	return true
}

func (s *Server) runOwnedBy(r *http.Request, runID, machineID string) bool {
	run, err := s.store.GetRun(r.Context(), runID)
	return err == nil && run != nil && run.MachineID == machineID
}
