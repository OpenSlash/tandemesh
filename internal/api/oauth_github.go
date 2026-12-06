package api

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

type githubOAuthState struct {
	Provider      string `json:"provider,omitempty"`
	Workspace     string `json:"workspace"`
	Instance      string `json:"instance"`
	BaseURL       string `json:"baseUrl,omitempty"`
	Channel       string `json:"channel,omitempty"`
	MemberID      string `json:"memberId,omitempty"`
	Name          string `json:"name"`
	Email         string `json:"email,omitempty"`
	SyncDirection string `json:"syncDirection,omitempty"`
	ConnectionID  string `json:"connectionId,omitempty"`
	// Actor is who started the flow; connecting with their own account
	// records it as theirs.
	Actor string `json:"actor,omitempty"`
	// External marks a flow opened in the system browser by the desktop app,
	// which ends on a page asking to return to the app.
	External bool   `json:"external,omitempty"`
	Nonce    string `json:"nonce"`
	Expires  int64  `json:"expires"`
}

func (s *Server) oauthKey() []byte {
	if s.cfg.SessionKey != "" {
		return []byte(s.cfg.SessionKey)
	}
	return []byte(s.cfg.ApprovalKey)
}

func (s *Server) signOAuthState(state githubOAuthState) (string, error) {
	raw, err := json.Marshal(state)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, s.oauthKey())
	mac.Write(raw)
	return base64.RawURLEncoding.EncodeToString(raw) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

func (s *Server) verifyOAuthState(value string) (githubOAuthState, bool) {
	parts := strings.SplitN(value, ".", 2)
	if len(parts) != 2 {
		return githubOAuthState{}, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return githubOAuthState{}, false
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return githubOAuthState{}, false
	}
	mac := hmac.New(sha256.New, s.oauthKey())
	mac.Write(raw)
	if !hmac.Equal(sig, mac.Sum(nil)) {
		return githubOAuthState{}, false
	}
	var state githubOAuthState
	if err := json.Unmarshal(raw, &state); err != nil {
		return githubOAuthState{}, false
	}
	if time.Now().Unix() > state.Expires {
		return githubOAuthState{}, false
	}
	return state, true
}

// githubOAuthStatus reports whether OAuth is configured.
func (s *Server) githubOAuthStatus(w http.ResponseWriter, r *http.Request) {
	_, _, ok := s.githubClientCredentials(r.Context())
	writeJSON(w, http.StatusOK, map[string]bool{"enabled": ok})
}

// githubOAuthStart redirects the browser to GitHub's consent screen.
func (s *Server) githubOAuthStart(w http.ResponseWriter, r *http.Request) {
	clientID, _, ok := s.githubClientCredentials(r.Context())
	if !ok {
		writeErr(w, http.StatusBadRequest, "E_OAUTH", "GitHub OAuth is not configured")
		return
	}
	workspaceID := r.URL.Query().Get("workspace")
	if workspaceID == "" {
		workspaceID = "ws_default"
	}
	if !s.requireWorkspace(w, r, workspaceID) {
		return
	}
	instance := strings.TrimSpace(r.URL.Query().Get("instance"))
	memberID := strings.TrimSpace(r.URL.Query().Get("memberId"))
	if instance == "" && memberID == "" {
		writeErr(w, http.StatusBadRequest, "E_INSTANCE", "instance (owner/repo) or memberId is required")
		return
	}
	state := githubOAuthState{
		Workspace: workspaceID, Instance: instance, MemberID: memberID,
		Name:         r.URL.Query().Get("name"),
		ConnectionID: r.URL.Query().Get("connectionId"), External: r.URL.Query().Get("external") == "1",
		Nonce: ulid.Make().String(), Expires: time.Now().Add(10 * time.Minute).Unix(),
	}
	signed, err := s.signOAuthState(state)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_OAUTH", err.Error())
		return
	}
	if err := s.store.CreateOAuthNonce(r.Context(), state.Nonce, time.Unix(state.Expires, 0)); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_OAUTH", err.Error())
		return
	}
	spec, _ := s.oauthSpec("github")
	scope := spec.Scopes
	if memberID != "" {
		// Member sign-in only identifies the person; it needs no repo access.
		scope = "read:user user:email"
	}
	redirect := spec.AuthorizeURL + "?" + url.Values{
		"client_id":    {clientID},
		"redirect_uri": {s.redirectURI()},
		"scope":        {scope},
		"state":        {signed},
	}.Encode()
	s.handOff(w, r, "tandemesh_gh_state", signed, redirect)
}

func (s *Server) redirectURI() string {
	return strings.TrimRight(s.oauthBaseURL(), "/") + "/api/v1/integrations/github/oauth/callback"
}

// githubOAuthCallback exchanges the code, stores the token and creates a binding.
func (s *Server) githubOAuthCallback(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("tandemesh_gh_state")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "E_OAUTH", "missing state cookie")
		return
	}
	state, ok := s.verifyOAuthState(cookie.Value)
	if !ok || r.URL.Query().Get("state") != cookie.Value {
		writeErr(w, http.StatusBadRequest, "E_OAUTH", "state mismatch")
		return
	}
	if used, err := s.store.ConsumeOAuthNonce(r.Context(), state.Nonce); err != nil || !used {
		writeErr(w, http.StatusBadRequest, "E_REPLAY", "OAuth state was already used")
		return
	}
	code := r.URL.Query().Get("code")
	if code == "" {
		writeErr(w, http.StatusBadRequest, "E_OAUTH", "missing code")
		return
	}
	clientID, clientSecret, ok := s.githubClientCredentials(r.Context())
	if !ok {
		writeErr(w, http.StatusBadRequest, "E_OAUTH", "GitHub OAuth is not configured")
		return
	}
	form := url.Values{
		"client_id":     {clientID},
		"client_secret": {clientSecret},
		"code":          {code},
		"redirect_uri":  {s.redirectURI()},
	}
	spec, _ := s.oauthSpec("github")
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, spec.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_OAUTH", err.Error())
		return
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "E_OAUTH", err.Error())
		return
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var exchanged struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
		Error        string `json:"error"`
	}
	if err := json.Unmarshal(raw, &exchanged); err != nil || exchanged.AccessToken == "" {
		writeErr(w, http.StatusBadGateway, "E_OAUTH", fmt.Sprintf("token exchange failed: %s", strings.TrimSpace(string(raw))))
		return
	}
	// Tokens from a GitHub App expire and come with a refresh token.
	token := oauthToken{AccessToken: exchanged.AccessToken, RefreshToken: exchanged.RefreshToken}
	if exchanged.ExpiresIn > 0 {
		token.ExpiresAt = time.Now().UTC().Add(time.Duration(exchanged.ExpiresIn) * time.Second)
	}
	if state.MemberID != "" {
		if err := s.completeMemberOAuth(r.Context(), "github", state.Workspace, state.MemberID, "", token); err != nil {
			writeErr(w, http.StatusBadGateway, "E_OAUTH", err.Error())
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "tandemesh_gh_state", Value: "", Path: "/api/v1/integrations/github", MaxAge: -1})
		http.Redirect(w, r, s.flowDone(state, "github", "/oauth/result?provider=github&status=ok"), http.StatusFound)
		return
	}
	if state.ConnectionID != "" {
		conn, err := s.store.GetConnection(r.Context(), state.ConnectionID)
		if err != nil || conn == nil {
			writeErr(w, http.StatusBadRequest, "E_OAUTH", "connection not found")
			return
		}
		cred := integration.Credential{Provider: conn.Provider, Subject: conn.ID, AccessToken: token.AccessToken, RefreshToken: token.RefreshToken, ExpiresAt: token.ExpiresAt}
		if ad, ok := s.integrations.Get(conn.Provider); ok && ad.Probe != nil {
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
		conn.Status = domain.ConnectionConnected
		conn.AuthMethod = "oauth"
		if err := s.store.UpsertConnection(r.Context(), conn); err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "tandemesh_gh_state", Value: "", Path: "/api/v1/integrations/github", MaxAge: -1})
		http.Redirect(w, r, s.flowDone(state, "github", "/oauth/result?provider=github&status=ok"), http.StatusFound)
		return
	}
	conn := &domain.Connection{
		ID:       "conn_" + ulid.Make().String(),
		Provider: "github", Name: state.Name, Status: domain.ConnectionConnected,
		AuthMethod: "oauth", Instance: state.Instance, ExecutionMode: "cloud", Enabled: true,
	}
	if conn.Name == "" {
		conn.Name = "GitHub · " + state.Instance
	}
	cred := integration.Credential{Provider: "github", Subject: conn.ID, AccessToken: token.AccessToken, RefreshToken: token.RefreshToken, ExpiresAt: token.ExpiresAt}
	if ad, ok := s.integrations.Get("github"); ok && ad.Probe != nil {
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
	if err := s.store.UpsertConnection(r.Context(), conn); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if state.Instance != "" {
		bound, _ := s.store.ListAllBindings(r.Context())
		if boundElsewhere(bound, "github", state.Instance, state.Workspace) == nil {
			binding := s.newBinding(conn, state.Workspace, state.Instance, state.Instance, "read_write")
			if err := s.store.UpsertBinding(r.Context(), binding); err != nil {
				writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
				return
			}
		}
	}
	http.SetCookie(w, &http.Cookie{Name: "tandemesh_gh_state", Value: "", Path: "/api/v1/integrations/github", MaxAge: -1})
	http.Redirect(w, r, s.flowDone(state, "github", "/providers?connected=github"), http.StatusFound)
}

func (s *Server) completeMemberOAuth(ctx context.Context, provider, workspaceID, memberID, baseURL string, token oauthToken) error {
	switch provider {
	case "github":
		return s.completeGitHubMember(ctx, workspaceID, memberID, token)
	case "gitlab":
		return s.completeGitLabMember(ctx, workspaceID, memberID, baseURL, token)
	case "jira":
		return s.completeJiraMember(ctx, workspaceID, memberID, token)
	case "linear":
		return s.completeLinearMember(ctx, workspaceID, memberID, baseURL, token)
	default:
		return fmt.Errorf("member OAuth is unsupported for %s", provider)
	}
}

func (s *Server) completeGitHubMember(ctx context.Context, workspaceID, memberID string, token oauthToken) error {
	accessToken := token.AccessToken
	base := s.cfg.GitHubAPIURL
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+"/user", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("github user: status %d", resp.StatusCode)
	}
	var user struct {
		ID    int    `json:"id"`
		Login string `json:"login"`
		Email string `json:"email"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&user); err != nil {
		return err
	}
	return s.saveMemberIdentity(ctx, "github", workspaceID, memberID, "", strconv.Itoa(user.ID), user.Login, user.Email, token)
}

func (s *Server) completeGitLabMember(ctx context.Context, workspaceID, memberID, baseURL string, token oauthToken) error {
	accessToken := token.AccessToken
	if baseURL == "" {
		baseURL = "https://gitlab.com"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(baseURL, "/")+"/api/v4/user", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("gitlab user: status %d", resp.StatusCode)
	}
	var user struct {
		ID       int    `json:"id"`
		Username string `json:"username"`
		Email    string `json:"email"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&user); err != nil {
		return err
	}
	return s.saveMemberIdentity(ctx, "gitlab", workspaceID, memberID, baseURL, strconv.Itoa(user.ID), user.Username, user.Email, token)
}

func (s *Server) completeJiraMember(ctx context.Context, workspaceID, memberID string, token oauthToken) error {
	accessToken := token.AccessToken
	base := s.cfg.JiraAPIURL
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+"/me", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("jira user: status %d", resp.StatusCode)
	}
	var user struct {
		AccountID string `json:"account_id"`
		Name      string `json:"name"`
		Email     string `json:"email"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&user); err != nil {
		return err
	}
	return s.saveMemberIdentity(ctx, "jira", workspaceID, memberID, "", user.AccountID, user.Name, user.Email, token)
}

func (s *Server) completeLinearMember(ctx context.Context, workspaceID, memberID, baseURL string, token oauthToken) error {
	accessToken := token.AccessToken
	if baseURL == "" {
		baseURL = "https://api.linear.app/graphql"
	}
	body := strings.NewReader(`{"query":"query { viewer { id name email } }"}`)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("linear user: status %d", resp.StatusCode)
	}
	var payload struct {
		Data struct {
			Viewer struct {
				ID    string `json:"id"`
				Name  string `json:"name"`
				Email string `json:"email"`
			} `json:"viewer"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return err
	}
	return s.saveMemberIdentity(ctx, "linear", workspaceID, memberID, baseURL, payload.Data.Viewer.ID, payload.Data.Viewer.Name, payload.Data.Viewer.Email, token)
}

// saveMemberIdentity links a member's account on a platform server. The
// workspace only records where it was linked; the account serves all of them.
func (s *Server) saveMemberIdentity(ctx context.Context, provider, workspaceID, memberID, baseURL, externalID, login, email string, token oauthToken) error {
	if login == "" {
		return fmt.Errorf("%s user: missing login", provider)
	}
	identity := &domain.MemberIdentity{
		ID: "mid_" + ulid.Make().String(), WorkspaceID: workspaceID, MemberID: memberID,
		Provider: provider, BaseURL: s.accountServer(provider, baseURL), ExternalID: externalID, Login: login, Email: email,
	}
	identity.CredentialSubject = "mid:" + identity.ID
	if s.vault != nil {
		if err := s.vault.Put(ctx, integration.Credential{Provider: provider, BaseURL: baseURL, Subject: identity.CredentialSubject, AccessToken: token.AccessToken, RefreshToken: token.RefreshToken, ExpiresAt: token.ExpiresAt, Account: email}); err != nil {
			return err
		}
	}
	return s.store.UpsertMemberIdentity(ctx, identity)
}
