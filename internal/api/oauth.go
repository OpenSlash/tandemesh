package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

type oauthClientConfig struct {
	ClientID        string
	ClientSecret    string
	AuthorizeURL    string
	TokenURL        string
	Scopes          string
	BasicToken      bool
	AuthorizeParams map[string]string
}

// oauthSpec returns the OAuth endpoints a provider declares in its manifest.
func (s *Server) oauthSpec(provider string) (integration.OAuthSpec, bool) {
	if s.integrations == nil {
		return integration.OAuthSpec{}, false
	}
	ad, ok := s.integrations.Get(provider)
	if !ok || ad.Manifest.OAuth == nil {
		return integration.OAuthSpec{}, false
	}
	return *ad.Manifest.OAuth, true
}

// oauthProviders lists providers that declare OAuth, in registry order.
func (s *Server) oauthProviders() []string {
	var out []string
	if s.integrations == nil {
		return out
	}
	for _, m := range s.integrations.List() {
		if m.OAuth != nil {
			out = append(out, m.ID)
		}
	}
	return out
}

// oauthProviderConfig combines a provider's declared endpoints with the
// operator's OAuth app. base moves self-hosted endpoints onto that host.
func (s *Server) oauthProviderConfig(ctx context.Context, provider, base string) (oauthClientConfig, bool) {
	spec, ok := s.oauthSpec(provider)
	if !ok {
		return oauthClientConfig{}, false
	}
	id, secret, ok := s.oauthClient(ctx, provider)
	if !ok {
		return oauthClientConfig{}, false
	}
	spec = spec.ForBase(base)
	return oauthClientConfig{
		ClientID: id, ClientSecret: secret,
		AuthorizeURL: spec.AuthorizeURL, TokenURL: spec.TokenURL, Scopes: spec.Scopes,
		BasicToken: spec.BasicAuth, AuthorizeParams: spec.AuthorizeParams,
	}, true
}

// oauthStatus reports which providers have a complete OAuth app configuration.
func (s *Server) oauthStatus(w http.ResponseWriter, r *http.Request) {
	providers := []string{}
	for _, id := range s.oauthProviders() {
		if _, ok := s.oauthProviderConfig(r.Context(), id, ""); ok {
			providers = append(providers, id)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"providers": providers})
}

func (s *Server) oauthRedirectURI(provider string) string {
	return strings.TrimRight(s.oauthBaseURLFor(provider), "/") + "/api/v1/integrations/" + provider + "/oauth/callback"
}

// oauthBaseURLFor is where a platform's sign-in returns. Platforms that
// reject IP addresses return to localhost, which reaches the same plane.
func (s *Server) oauthBaseURLFor(provider string) string {
	base := s.oauthBaseURL()
	spec, ok := s.oauthSpec(provider)
	if !ok || !spec.NoIPRedirect {
		return base
	}
	u, err := url.Parse(base)
	if err != nil {
		return base
	}
	if ip := net.ParseIP(u.Hostname()); ip != nil && ip.IsLoopback() {
		host := "localhost"
		if port := u.Port(); port != "" {
			host += ":" + port
		}
		u.Host = host
	}
	return u.String()
}

func (s *Server) oauthStart(w http.ResponseWriter, r *http.Request) {
	provider := chi.URLParam(r, "provider")
	baseURL := strings.TrimRight(strings.TrimSpace(r.URL.Query().Get("baseUrl")), "/")
	cfg, ok := s.oauthProviderConfig(r.Context(), provider, baseURL)
	if !ok {
		writeErr(w, http.StatusBadRequest, "E_OAUTH", "OAuth is not configured for "+provider)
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
		Provider: provider, Workspace: workspaceID,
		Instance: strings.TrimSpace(r.URL.Query().Get("instance")),
		BaseURL:  strings.TrimSpace(r.URL.Query().Get("baseUrl")),
		MemberID: strings.TrimSpace(r.URL.Query().Get("memberId")),
		Channel:  channelID(r.URL.Query().Get("channel")),
		Name:     r.URL.Query().Get("name"),
		Email:    r.URL.Query().Get("email"), SyncDirection: r.URL.Query().Get("syncDirection"), ConnectionID: r.URL.Query().Get("connectionId"),
		External: r.URL.Query().Get("external") == "1",
		Actor:    s.actingUser(r),
		Nonce:    ulid.Make().String(), Expires: time.Now().Add(10 * time.Minute).Unix(),
	}
	if state.Instance == "" && state.MemberID != "" {
		state.Instance = s.connectedSite(r.Context(), provider)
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
	params := url.Values{
		"client_id":     {cfg.ClientID},
		"redirect_uri":  {s.oauthRedirectURI(provider)},
		"response_type": {"code"},
		"state":         {signed},
	}
	if cfg.Scopes != "" {
		params.Set("scope", cfg.Scopes)
	}
	for key, value := range cfg.AuthorizeParams {
		params.Set(key, value)
	}
	s.handOffAt(w, r, s.oauthBaseURLFor(provider), "tandemesh_oauth_state", signed, cfg.AuthorizeURL+"?"+params.Encode())
}

// connectedSite is the site a member links their account on, for platforms
// where every site has its own address: the one already connected.
func (s *Server) connectedSite(ctx context.Context, provider string) string {
	ad, ok := s.integrations.Get(provider)
	if !ok || !ad.Manifest.InstanceBaseURL {
		return ""
	}
	connections, err := s.store.ListConnections(ctx, provider)
	if err != nil {
		// Without a site the sign-in ends with a message that one is missing.
		s.log.Warn("find connected site", "provider", provider, "err", err)
		return ""
	}
	for _, conn := range connections {
		if conn.BaseURL != "" {
			return conn.BaseURL
		}
	}
	return ""
}

func (s *Server) oauthCallback(w http.ResponseWriter, r *http.Request) {
	provider := chi.URLParam(r, "provider")
	cookie, err := r.Cookie("tandemesh_oauth_state")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "E_OAUTH", "missing state cookie")
		return
	}
	state, ok := s.verifyOAuthState(cookie.Value)
	if !ok || state.Provider != provider || r.URL.Query().Get("state") != cookie.Value {
		writeErr(w, http.StatusBadRequest, "E_OAUTH", "state mismatch")
		return
	}
	if used, err := s.store.ConsumeOAuthNonce(r.Context(), state.Nonce); err != nil || !used {
		writeErr(w, http.StatusBadRequest, "E_REPLAY", "OAuth state was already used")
		return
	}
	cfg, ok := s.oauthProviderConfig(r.Context(), provider, state.BaseURL)
	if !ok {
		writeErr(w, http.StatusBadRequest, "E_OAUTH", "OAuth is not configured for "+provider)
		return
	}
	code := r.URL.Query().Get("code")
	if code == "" {
		writeErr(w, http.StatusBadRequest, "E_OAUTH", "missing code")
		return
	}
	var token oauthToken
	if cfg.BasicToken {
		token, err = exchangeOAuthCodeBasic(r.Context(), cfg, code, s.oauthRedirectURI(provider))
	} else {
		token, err = exchangeOAuthCode(r.Context(), cfg, code, s.oauthRedirectURI(provider))
	}
	if err != nil {
		writeErr(w, http.StatusBadGateway, "E_OAUTH", err.Error())
		return
	}
	if state.SyncDirection != "read" {
		state.SyncDirection = "read_write"
	}
	cred := integration.Credential{
		Provider: provider, AccessToken: token.AccessToken, RefreshToken: token.RefreshToken,
		ExpiresAt: token.ExpiresAt, Account: state.Email,
		Fields: map[string]string{"auth": "oauth"},
	}
	if state.Instance != "" {
		cred.Fields["instance"] = state.Instance
	}
	if state.Channel != "" {
		cred.Fields["channel"] = state.Channel
	}
	if state.Email != "" {
		cred.Fields["email"] = state.Email
	}
	if ad, ok := s.integrations.Get(provider); ok && ad.Manifest.InstanceBaseURL {
		cred.BaseURL = state.Instance
	} else if spec, _ := s.oauthSpec(provider); spec.SelfHosted {
		cred.BaseURL = strings.TrimRight(state.BaseURL, "/")
		if cred.BaseURL == "" {
			cred.BaseURL = oauthOrigin(spec.AuthorizeURL)
		}
	}
	if ad, ok := s.integrations.Get(provider); ok && ad.Probe != nil {
		if err := ad.Probe.Probe(r.Context(), cred); err != nil {
			writeErr(w, http.StatusBadGateway, "E_PROBE", err.Error())
			return
		}
	}

	if state.MemberID != "" {
		if err := s.completeMemberOAuth(r.Context(), provider, state.Workspace, state.MemberID, cred.BaseURL, token); err != nil {
			writeErr(w, http.StatusBadGateway, "E_OAUTH", err.Error())
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "tandemesh_oauth_state", Value: "", Path: "/api/v1/integrations", MaxAge: -1})
		http.Redirect(w, r, s.flowDone(state, provider, "/oauth/result?provider="+provider+"&status=ok"+"&member="+url.QueryEscape(state.MemberID)), http.StatusFound)
		return
	}
	var conn *domain.Connection
	if state.ConnectionID != "" {
		conn, err = s.store.GetConnection(r.Context(), state.ConnectionID)
		if err != nil || conn == nil {
			writeErr(w, http.StatusBadRequest, "E_OAUTH", "connection not found")
			return
		}
		conn.Status = domain.ConnectionConnected
		conn.AuthMethod = "oauth2"
	} else {
		name := state.Name
		if name == "" {
			name = provider + " connection"
		}
		conn = &domain.Connection{
			ID:       "conn_" + ulid.Make().String(),
			Provider: provider, Name: name, Status: domain.ConnectionConnected,
			AuthMethod: "oauth2", SyncDirection: state.SyncDirection, Instance: connectionInstance(state), BaseURL: s.baseURLForState(provider, state),
			AccountLogin: state.Email, ExecutionMode: "cloud", Enabled: true,
		}
	}
	cred.Subject = conn.ID
	if s.vault != nil {
		if err := s.vault.Put(r.Context(), cred); err != nil {
			writeErr(w, http.StatusInternalServerError, "E_VAULT", err.Error())
			return
		}
		// Approval cards and reminders go out through a chat platform's
		// default credential, as with a bot token.
		if ad, ok := s.integrations.Get(provider); ok && ad.Manifest.Kind == integration.KindChat {
			defaultCred := cred
			defaultCred.Subject = "default"
			if err := s.vault.Put(r.Context(), defaultCred); err != nil {
				writeErr(w, http.StatusInternalServerError, "E_VAULT", err.Error())
				return
			}
		}
	}
	if err := s.store.UpsertConnection(r.Context(), conn); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	// Re-authorizing an existing connection only refreshes its credential.
	if ad, ok := s.integrations.Get(provider); ok && state.ConnectionID == "" {
		login, externalID := state.Email, state.Instance
		if ad.Manifest.Kind != integration.KindTask {
			// Chat workspaces (e.g. Slack) identify the account by team.
			if token.TeamName != "" {
				login = token.TeamName
			}
			if token.TeamID != "" {
				externalID = token.TeamID
			}
		}
		if ad.Manifest.Kind == integration.KindTask {
			// The authorized account is the person's own, so it is theirs
			// on the platform too, and names the connection's account.
			if mine := s.rememberOAuthAccount(r.Context(), provider, state, cred.BaseURL, token); mine != nil {
				login, externalID = mine.Login, mine.ExternalID
				if conn.AccountLogin == "" {
					conn.AccountLogin = mine.Login
					if err := s.store.UpsertConnection(r.Context(), conn); err != nil {
						s.log.Warn("oauth connection login", "provider", provider, "err", err)
					}
				}
			}
		}
		account := &domain.ConnectionAccount{
			ID:           "acct_" + ulid.Make().String(),
			ConnectionID: conn.ID, Provider: provider, Kind: accountKind(ad.Manifest.Auth),
			Login: login, Email: state.Email, ExternalID: externalID,
			CredentialSubject: conn.ID, IsDefault: true,
		}
		if account.Login == "" {
			account.Login = state.Instance
		}
		if err := s.store.UpsertConnectionAccount(r.Context(), account); err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return
		}
		if ad.Manifest.Kind == integration.KindTask && state.Instance != "" {
			bound, _ := s.store.ListAllBindings(r.Context())
			if boundElsewhere(bound, provider, state.Instance, state.Workspace) == nil {
				binding := s.newBinding(conn, state.Workspace, state.Instance, state.Instance, state.SyncDirection)
				binding.AccountID = account.ID
				if err := s.store.UpsertBinding(r.Context(), binding); err != nil {
					writeBindingUpsertError(w, err)
					return
				}
				if ad.Registrar != nil {
					if _, err := s.registerConnWebhook(r.Context(), ad, conn, cred, state.Instance, s.registrationHookURL(conn, state.Instance), ""); err != nil {
						s.log.Warn("oauth auto-register webhook", "provider", provider, "err", err)
					}
				}
			}
		}
	}
	http.SetCookie(w, &http.Cookie{Name: "tandemesh_oauth_state", Value: "", Path: "/api/v1/integrations", MaxAge: -1})
	page := "/oauth/result?provider=" + provider + "&status=ok"
	if ad, ok := s.integrations.Get(provider); ok && ad.Manifest.Kind == integration.KindTask && state.ConnectionID == "" {
		// Resources are picked after authorizing, as after installing the GitHub App.
		page = "/providers?bind=" + url.QueryEscape(conn.ID)
	}
	http.Redirect(w, r, s.flowDone(state, provider, page), http.StatusFound)
}

// oauthOrigin is the scheme and host of an endpoint, e.g. https://gitlab.com.
func oauthOrigin(endpoint string) string {
	u, err := url.Parse(endpoint)
	if err != nil {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

type oauthToken struct {
	AccessToken  string
	RefreshToken string
	ExpiresAt    time.Time
	TeamID       string
	TeamName     string
	BotUserID    string
	// OAuth tells a token someone signed in for from an API token.
	OAuth bool
}

func exchangeOAuthCode(ctx context.Context, cfg oauthClientConfig, code, redirectURI string) (oauthToken, error) {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"client_id":     {cfg.ClientID},
		"client_secret": {cfg.ClientSecret},
	}
	if cfg.Scopes != "" {
		form.Set("scope", cfg.Scopes)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return oauthToken{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return oauthToken{}, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var body struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
		Error        string `json:"error"`
		Description  string `json:"error_description"`
		Team         struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"team"`
		BotUserID string `json:"bot_user_id"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return oauthToken{}, fmt.Errorf("oauth token: invalid response: %s", strings.TrimSpace(string(raw)))
	}
	if resp.StatusCode >= 300 || body.AccessToken == "" {
		return oauthToken{}, fmt.Errorf("oauth token: status %d %s %s", resp.StatusCode, body.Error, body.Description)
	}
	out := oauthToken{AccessToken: body.AccessToken, RefreshToken: body.RefreshToken, TeamID: body.Team.ID, TeamName: body.Team.Name, BotUserID: body.BotUserID}
	if body.ExpiresIn > 0 {
		out.ExpiresAt = time.Now().UTC().Add(time.Duration(body.ExpiresIn) * time.Second)
	}
	return out, nil
}

func exchangeOAuthCodeBasic(ctx context.Context, cfg oauthClientConfig, code, redirectURI string) (oauthToken, error) {
	body, _ := json.Marshal(map[string]string{
		"grant_type": "authorization_code", "code": code, "redirect_uri": redirectURI,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.TokenURL, bytes.NewReader(body))
	if err != nil {
		return oauthToken{}, err
	}
	req.SetBasicAuth(cfg.ClientID, cfg.ClientSecret)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return oauthToken{}, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var decoded struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
		Error        string `json:"error"`
		Description  string `json:"error_description"`
		Team         struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"team"`
		BotUserID string `json:"bot_user_id"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return oauthToken{}, fmt.Errorf("oauth token: invalid response: %s", strings.TrimSpace(string(raw)))
	}
	if resp.StatusCode >= 300 || decoded.AccessToken == "" {
		return oauthToken{}, fmt.Errorf("oauth token: status %d %s %s", resp.StatusCode, decoded.Error, decoded.Description)
	}
	out := oauthToken{AccessToken: decoded.AccessToken, RefreshToken: decoded.RefreshToken}
	if decoded.ExpiresIn > 0 {
		out.ExpiresAt = time.Now().UTC().Add(time.Duration(decoded.ExpiresIn) * time.Second)
	}
	return out, nil
}

// connectionInstance is the chat channel for chat providers, otherwise the
// project or site the user picked.
func connectionInstance(state githubOAuthState) string {
	if state.Channel != "" {
		return state.Channel
	}
	return state.Instance
}

// baseURLForState is the connection's API host: the chosen host for
// self-hosted providers, otherwise the instance.
func (s *Server) baseURLForState(provider string, state githubOAuthState) string {
	if spec, ok := s.oauthSpec(provider); ok && spec.SelfHosted {
		if state.BaseURL != "" {
			return state.BaseURL
		}
		return oauthOrigin(spec.AuthorizeURL)
	}
	return state.Instance
}
