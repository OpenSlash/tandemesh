package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

type memberIdentityRequest struct {
	MemberID   string `json:"memberId"`
	Provider   string `json:"provider"`
	BaseURL    string `json:"baseUrl"`
	ExternalID string `json:"externalId"`
	Login      string `json:"login"`
	Email      string `json:"email"`
	Token      string `json:"token"`
}

func (s *Server) listMemberIdentities(w http.ResponseWriter, r *http.Request) {
	workspaceID := chi.URLParam(r, "workspace")
	if workspaceID == "" {
		workspaceID = "ws_default"
	}
	if !s.requireWorkspace(w, r, workspaceID) {
		return
	}
	// Accounts belong to people, not workspaces; the workspace in the path
	// only checks that the caller may use Tandemesh there.
	items, err := s.store.ListMemberIdentities(r.Context(), r.URL.Query().Get("memberId"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if items == nil {
		items = []*domain.MemberIdentity{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) createMemberIdentity(w http.ResponseWriter, r *http.Request) {
	workspaceID := chi.URLParam(r, "workspace")
	if workspaceID == "" {
		workspaceID = "ws_default"
	}
	if !s.requireWorkspace(w, r, workspaceID) {
		return
	}
	var req memberIdentityRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	req.MemberID = strings.TrimSpace(req.MemberID)
	req.Provider = strings.TrimSpace(req.Provider)
	req.ExternalID = strings.TrimSpace(req.ExternalID)
	if req.MemberID == "" || req.Provider == "" || req.ExternalID == "" {
		writeErr(w, http.StatusBadRequest, "E_FIELDS", "memberId, provider and externalId are required")
		return
	}
	// Admins may say who a member is on a platform, so work can be assigned
	// to them, but a personal token is only ever its owner's to give.
	if req.MemberID != s.actingUser(r) {
		if !s.requireAdmin(w, r, workspaceID) {
			return
		}
		if strings.TrimSpace(req.Token) != "" {
			writeErr(w, http.StatusBadRequest, "E_TOKEN", "only the member can add their own token")
			return
		}
	}
	identity := &domain.MemberIdentity{
		ID: "mid_" + ulid.Make().String(), WorkspaceID: workspaceID,
		MemberID: req.MemberID, Provider: req.Provider, BaseURL: s.accountServer(req.Provider, req.BaseURL),
		ExternalID: req.ExternalID, Login: req.Login, Email: req.Email,
	}
	if identity.Login == "" {
		identity.Login = identity.ExternalID
	}
	identity.CredentialSubject = "mid:" + identity.ID
	if token := strings.TrimSpace(req.Token); token != "" {
		cred := integration.Credential{Provider: req.Provider, BaseURL: req.BaseURL, Subject: identity.CredentialSubject, AccessToken: token, Account: req.Email}
		if ad, ok := s.integrations.Get(req.Provider); ok && ad.Probe != nil {
			if err := ad.Probe.Probe(r.Context(), cred); err != nil {
				writeErr(w, http.StatusBadGateway, "E_PROBE", err.Error())
				return
			}
		}
		if s.vault != nil {
			if err := s.vault.Put(r.Context(), cred); err != nil {
				writeErr(w, http.StatusInternalServerError, "E_VAULT", err.Error())
				return
			}
		}
	}
	if err := s.store.UpsertMemberIdentity(r.Context(), identity); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"identity": identity})
}

func (s *Server) deleteMemberIdentity(w http.ResponseWriter, r *http.Request) {
	identity, err := s.store.GetMemberIdentity(r.Context(), chi.URLParam(r, "id"))
	if err != nil || identity == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "member identity not found")
		return
	}
	// An account is its owner's to unlink, wherever it was linked; admins
	// may too, as they may link one for a member.
	if identity.MemberID != s.actingUser(r) && !s.requireAdmin(w, r, identity.WorkspaceID) {
		return
	}
	if _, err := s.store.DeleteMemberIdentity(r.Context(), identity.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if s.vault != nil && identity.CredentialSubject != "" {
		// Leaving the token behind would keep a credential nothing uses.
		_, _ = s.vault.Delete(r.Context(), identity.Provider, identity.CredentialSubject)
	}
	w.WriteHeader(http.StatusNoContent)
}

// memberCredential resolves the acting member's personal credential for
// the platform server a task lives on.
func (s *Server) memberCredential(ctx context.Context, task *domain.Task) (integration.Credential, bool) {
	memberID, _ := ctx.Value(userContextKey{}).(string)
	return s.memberCredentialFor(ctx, task, memberID)
}

// memberCredentialFor resolves one member's personal credential for the
// platform server a task lives on.
func (s *Server) memberCredentialFor(ctx context.Context, task *domain.Task, memberID string) (integration.Credential, bool) {
	if memberID == "" {
		return integration.Credential{}, false
	}
	items, err := s.store.ListMemberIdentities(ctx, memberID)
	if err != nil {
		return integration.Credential{}, false
	}
	server := s.taskServer(ctx, task)
	for _, identity := range items {
		if identity.Provider != task.Provider || identity.BaseURL != server || identity.CredentialSubject == "" || s.vault == nil {
			continue
		}
		if cred, ok, err := s.vault.Ensure(ctx, task.Provider, identity.CredentialSubject); ok && cred.AccessToken != "" {
			if err != nil {
				s.log.Warn("refresh member token", "provider", task.Provider, "err", err)
				// The platform would refuse it; act as if none was connected.
				if time.Now().After(cred.ExpiresAt) {
					continue
				}
			}
			// Tokens linked before servers were recorded carry none; without
			// one the call would go to the platform's cloud service.
			if cred.BaseURL == "" {
				cred.BaseURL = identity.BaseURL
			}
			return cred, true
		}
	}
	return integration.Credential{}, false
}

// rememberMyAccount records the platform user behind a credential as the
// member's account, so tasks assigned to that user show as theirs and
// assignments can be written back without manual mapping. It asks the
// platform only when the member has no account for the provider yet.
func (s *Server) rememberMyAccount(ctx context.Context, ad *integration.Integration, workspaceID, member string, cred integration.Credential) {
	reader, ok := integration.As[integration.AccountReader](ad.Probe)
	if !ok || cred.AccessToken == "" {
		return
	}
	server := s.accountServer(cred.Provider, cred.BaseURL)
	existing, _ := s.store.ListMemberIdentities(ctx, member)
	for _, item := range existing {
		if item.Provider == cred.Provider && item.BaseURL == server {
			return
		}
	}
	account, err := reader.CurrentAccount(ctx, cred)
	if err != nil || account.Login == "" {
		return
	}
	if err := s.saveMemberIdentity(ctx, cred.Provider, workspaceID, member, cred.BaseURL, account.ID, account.Login, account.Email, oauthToken{AccessToken: cred.AccessToken, RefreshToken: cred.RefreshToken, ExpiresAt: cred.ExpiresAt, OAuth: cred.Fields["auth"] == "oauth"}); err != nil {
		s.log.Warn("remember platform account", "provider", cred.Provider, "err", err)
	}
}

// rememberOAuthAccount records the account just authorized as the
// starter's when they have none for provider yet, and returns it. An
// account linked before may be another one, so it is left alone.
func (s *Server) rememberOAuthAccount(ctx context.Context, provider string, state githubOAuthState, baseURL string, token oauthToken) *domain.MemberIdentity {
	member := state.Actor
	if member == "" {
		member = s.cfg.User
	}
	if member == "" {
		member = "me"
	}
	find := func() *domain.MemberIdentity {
		server := s.accountServer(provider, baseURL)
		items, _ := s.store.ListMemberIdentities(ctx, member)
		for _, item := range items {
			if item.Provider == provider && item.BaseURL == server {
				return item
			}
		}
		return nil
	}
	if find() != nil {
		return nil
	}
	if err := s.completeMemberOAuth(ctx, provider, state.Workspace, member, baseURL, token); err != nil {
		s.log.Warn("remember authorized account", "provider", provider, "err", err)
		return nil
	}
	return find()
}

// accountServer names the platform server an account lives on: empty for
// the cloud service, so linking through its default API address or without
// one finds the same account.
func (s *Server) accountServer(provider, baseURL string) string {
	server := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if server == "" {
		return ""
	}
	if s.integrations == nil {
		return server
	}
	if ad, ok := s.integrations.Get(provider); ok {
		for _, field := range ad.Manifest.ConfigFields {
			if field.Key == "baseUrl" && strings.TrimRight(field.Placeholder, "/") == server && field.Advanced {
				return ""
			}
		}
	}
	return server
}

// taskServer is the platform server of the connection a task syncs through.
func (s *Server) taskServer(ctx context.Context, task *domain.Task) string {
	binding, _ := s.store.FindBinding(ctx, task.Provider, task.Instance)
	if binding == nil || binding.ConnectionID == "" {
		return ""
	}
	connection, _ := s.store.GetConnection(ctx, binding.ConnectionID)
	if connection == nil {
		return ""
	}
	return s.accountServer(task.Provider, connection.BaseURL)
}

// FillAccountServers names the server of accounts linked before servers
// were recorded: when every connection of the platform uses one server, the
// account is on it. Otherwise the account stays unnamed until linked again.
func (s *Server) FillAccountServers(ctx context.Context) {
	items, err := s.store.ListMemberIdentities(ctx, "")
	if err != nil {
		return
	}
	for _, item := range items {
		if item.BaseURL != "" {
			continue
		}
		connections, err := s.store.ListConnections(ctx, item.Provider)
		if err != nil || len(connections) == 0 {
			continue
		}
		servers := map[string]bool{}
		for _, connection := range connections {
			servers[s.accountServer(item.Provider, connection.BaseURL)] = true
		}
		if len(servers) != 1 {
			continue
		}
		for server := range servers {
			if server == "" {
				continue
			}
			if err := s.store.SetMemberIdentityServer(ctx, item.ID, server); err != nil {
				s.log.Warn("name account server", "identity", item.ID, "err", err)
			}
		}
	}
}
