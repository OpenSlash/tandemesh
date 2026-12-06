package api

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/githubapp"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func (s *Server) githubAppCredential(ctx context.Context, connectionID string) (integration.Credential, bool) {
	if s.githubApp == nil || !s.githubApp.Enabled() {
		return integration.Credential{}, false
	}
	conn, err := s.store.GetConnection(ctx, connectionID)
	if err != nil || conn == nil || conn.AuthMethod != "github_app" {
		return integration.Credential{}, false
	}
	accounts, err := s.store.ListConnectionAccounts(ctx, connectionID)
	if err != nil {
		return integration.Credential{}, false
	}
	for _, account := range accounts {
		if !account.IsDefault || account.ExternalID == "" {
			continue
		}
		installationID, err := strconv.ParseInt(account.ExternalID, 10, 64)
		if err != nil {
			continue
		}
		token, _, err := s.githubApp.InstallationToken(ctx, installationID)
		if err != nil {
			s.log.Warn("github app installation token", "connection", connectionID, "err", err)
			return integration.Credential{}, false
		}
		return integration.Credential{Provider: "github", AccessToken: token, BaseURL: conn.BaseURL}, true
	}
	return integration.Credential{}, false
}

func (s *Server) githubAppStart(w http.ResponseWriter, r *http.Request) {
	if s.githubApp == nil || !s.githubApp.Enabled() {
		writeErr(w, http.StatusBadRequest, "E_APP", "GitHub App is not configured")
		return
	}
	workspaceID := r.URL.Query().Get("workspace")
	if workspaceID == "" {
		workspaceID = "ws_default"
	}
	if !s.requireWorkspace(w, r, workspaceID) {
		return
	}
	state := githubOAuthState{
		Provider: "github_app", Workspace: workspaceID,
		Name: r.URL.Query().Get("name"), External: r.URL.Query().Get("external") == "1", Nonce: ulid.Make().String(),
		Expires: time.Now().Add(10 * time.Minute).Unix(),
	}
	signed, err := s.signOAuthState(state)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_OAUTH", err.Error())
		return
	}
	s.handOff(w, r, "tandemesh_oauth_state", signed, s.githubApp.InstallURL(signed))
}

func (s *Server) githubAppCallback(w http.ResponseWriter, r *http.Request) {
	if s.githubApp == nil || !s.githubApp.Enabled() {
		writeErr(w, http.StatusBadRequest, "E_APP", "GitHub App is not configured")
		return
	}
	cookie, err := r.Cookie("tandemesh_oauth_state")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "E_OAUTH", "missing state cookie")
		return
	}
	state, ok := s.verifyOAuthState(cookie.Value)
	if !ok || state.Provider != "github_app" || r.URL.Query().Get("state") != cookie.Value {
		writeErr(w, http.StatusBadRequest, "E_OAUTH", "state mismatch")
		return
	}
	installationID, err := strconv.ParseInt(r.URL.Query().Get("installation_id"), 10, 64)
	if err != nil || installationID == 0 {
		writeErr(w, http.StatusBadRequest, "E_INSTALLATION", "installation_id is required")
		return
	}
	installations, err := s.githubApp.Installations(r.Context())
	if err != nil {
		writeErr(w, http.StatusBadGateway, "E_INSTALLATION", err.Error())
		return
	}
	var installation *githubapp.Installation
	for _, item := range installations {
		if item.ID == installationID {
			copy := item
			installation = &copy
			break
		}
	}
	if installation == nil {
		writeErr(w, http.StatusBadRequest, "E_INSTALLATION", "installation not found")
		return
	}
	if _, _, err := s.githubApp.InstallationToken(r.Context(), installationID); err != nil {
		writeErr(w, http.StatusBadGateway, "E_INSTALLATION", err.Error())
		return
	}
	// Installing again on the same account, to add repositories, keeps
	// its connection.
	conn, account := s.githubAppConnection(r.Context(), installationID)
	if conn == nil {
		name := state.Name
		if name == "" {
			name = "GitHub App · " + installation.AccountLogin
		}
		conn = &domain.Connection{
			ID:       "conn_" + ulid.Make().String(),
			Provider: "github", Name: name, AuthMethod: "github_app", SyncDirection: "read_write",
			ExecutionMode: "cloud", Enabled: true,
		}
	}
	conn.Status = domain.ConnectionConnected
	conn.Instance, conn.AccountLogin, conn.BaseURL = installation.AccountLogin, installation.AccountLogin, s.githubApp.BaseURL
	if err := s.store.UpsertConnection(r.Context(), conn); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if account == nil {
		account = &domain.ConnectionAccount{
			ID:           "acct_" + ulid.Make().String(),
			ConnectionID: conn.ID, Provider: "github", Kind: "org",
			ExternalID: strconv.FormatInt(installationID, 10), CredentialSubject: conn.ID, IsDefault: true,
		}
	}
	account.Login = installation.AccountLogin
	if err := s.store.UpsertConnectionAccount(r.Context(), account); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	// Repositories are not bound here: the person picks which ones sync
	// into which workspace next.
	http.SetCookie(w, &http.Cookie{Name: "tandemesh_oauth_state", Value: "", Path: "/api/v1/integrations", MaxAge: -1})
	http.Redirect(w, r, s.flowDone(state, "github", "/providers?bind="+url.QueryEscape(conn.ID)), http.StatusFound)
}

// githubAppConnection finds the connection of an installation, if any.
func (s *Server) githubAppConnection(ctx context.Context, installationID int64) (*domain.Connection, *domain.ConnectionAccount) {
	connections, err := s.store.ListConnections(ctx, "github")
	if err != nil {
		return nil, nil
	}
	id := strconv.FormatInt(installationID, 10)
	for _, conn := range connections {
		if conn.AuthMethod != "github_app" {
			continue
		}
		accounts, _ := s.store.ListConnectionAccounts(ctx, conn.ID)
		for _, account := range accounts {
			if account.ExternalID == id {
				return conn, account
			}
		}
	}
	return nil, nil
}
