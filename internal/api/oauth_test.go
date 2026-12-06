package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/store"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func TestExchangeOAuthCode(t *testing.T) {
	var got url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		got = r.Form
		_, _ = w.Write([]byte(`{"access_token":"access-1","refresh_token":"refresh-1","expires_in":3600,"token_type":"Bearer"}`))
	}))
	defer srv.Close()

	token, err := exchangeOAuthCode(t.Context(), oauthClientConfig{
		ClientID: "client", ClientSecret: "secret", Scopes: "read write", TokenURL: srv.URL,
	}, "code-1", "https://tandemesh.test/callback")
	if err != nil {
		t.Fatal(err)
	}
	if token.AccessToken != "access-1" || token.RefreshToken != "refresh-1" {
		t.Fatalf("token = %+v", token)
	}
	if token.ExpiresAt.Before(time.Now().Add(50 * time.Minute)) {
		t.Fatalf("expiresAt = %v", token.ExpiresAt)
	}
	if got.Get("grant_type") != "authorization_code" || got.Get("code") != "code-1" {
		t.Fatalf("form = %v", got)
	}
	if got.Get("client_id") != "client" || got.Get("client_secret") != "secret" {
		t.Fatalf("client form = %v", got)
	}
	if got.Get("redirect_uri") != "https://tandemesh.test/callback" || got.Get("scope") != "read write" {
		t.Fatalf("redirect/scope form = %v", got)
	}
}

func TestOAuthStateRoundTripCarriesProvider(t *testing.T) {
	s := &Server{cfg: config.Config{ApprovalKey: "state-key"}}
	state := githubOAuthState{
		Provider: "linear", Workspace: "ws_default", Instance: "ENG",
		Nonce: "n", Expires: time.Now().Add(time.Minute).Unix(),
	}
	signed, err := s.signOAuthState(state)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := s.verifyOAuthState(signed)
	if !ok {
		t.Fatal("state did not verify")
	}
	if got.Provider != "linear" || got.Instance != "ENG" {
		t.Fatalf("state = %+v", got)
	}
}

type oauthProbe struct{}

func (oauthProbe) Probe(context.Context, integration.Credential) error { return nil }

func TestOAuthCallbackCreatesConnection(t *testing.T) {
	tokenSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			// The authorized person, asked for after the token.
			_, _ = w.Write([]byte(`{"data":{"viewer":{"id":"usr-1","name":"alice","email":"alice@example.com"}}}`))
			return
		}
		_ = r.ParseForm()
		_, _ = w.Write([]byte(`{"access_token":"access-oauth","refresh_token":"refresh-oauth","expires_in":3600}`))
	}))
	defer tokenSrv.Close()
	st, err := store.Open(filepath.Join(t.TempDir(), "oauth.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	reg := integration.NewRegistry()
	if err := reg.Register(&integration.Integration{
		Manifest: integration.Manifest{
			ID: "linear", Name: "Linear", Kind: integration.KindTask, Auth: integration.AuthOAuth2,
			OAuth: &integration.OAuthSpec{AuthorizeURL: tokenSrv.URL + "/authorize", TokenURL: tokenSrv.URL + "/token", SelfHosted: true},
		},
		Probe: oauthProbe{},
	}); err != nil {
		t.Fatal(err)
	}
	srv := New(config.Config{
		OAuthClients: map[string]config.OAuthClient{"linear": {ID: "client", Secret: "secret"}},
		PublicURL:    "http://tandemesh.test", AppURL: "http://tandemesh.test", ApprovalKey: "state-key", User: "alice",
	}, st, nil, hub.New(), reg, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(srv.Router())
	defer ts.Close()
	state := githubOAuthState{Provider: "linear", Workspace: "ws_default", Instance: "ENG", SyncDirection: "read", Nonce: "n", Expires: time.Now().Add(time.Minute).Unix()}
	signed, err := srv.signOAuthState(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.CreateOAuthNonce(t.Context(), "n", time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/integrations/linear/oauth/callback?code=code&state="+url.QueryEscape(signed), nil)
	req.AddCookie(&http.Cookie{Name: "tandemesh_oauth_state", Value: signed})
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		data, _ := io.ReadAll(resp.Body)
		t.Fatalf("status=%d body=%s", resp.StatusCode, data)
	}
	if loc := resp.Header.Get("Location"); !strings.Contains(loc, "/providers?bind=conn_") {
		t.Fatalf("authorized task account went to %s, not its bindings", loc)
	}
	replay, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/integrations/linear/oauth/callback?code=code&state="+url.QueryEscape(signed), nil)
	replay.AddCookie(&http.Cookie{Name: "tandemesh_oauth_state", Value: signed})
	replayResp, err := client.Do(replay)
	if err != nil {
		t.Fatal(err)
	}
	defer replayResp.Body.Close()
	if replayResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("replay status = %d", replayResp.StatusCode)
	}
	conns, err := st.ListAllConnections(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(conns) != 1 || conns[0].Provider != "linear" || conns[0].Instance != "ENG" || conns[0].SyncDirection != "read" {
		t.Fatalf("connections = %+v", conns)
	}
	// The connection is global; the project is bound in the workspace that
	// started the flow, and with no agent chosen no automation is created.
	bindings, _ := st.ListConnectionBindings(t.Context(), conns[0].ID)
	if len(bindings) != 1 || bindings[0].WorkspaceID != "ws_default" || bindings[0].ExternalID != "ENG" {
		t.Fatalf("bindings = %+v", bindings)
	}
	if automations, _ := st.ListConnectionAutomations(t.Context(), conns[0].ID); len(automations) != 0 {
		t.Fatalf("automations = %+v", automations)
	}
	// The account authorized is the person's own.
	mine, _ := st.ListMemberIdentities(t.Context(), "alice")
	if len(mine) != 1 || mine[0].ExternalID != "usr-1" || conns[0].AccountLogin != "alice" {
		t.Fatalf("identities = %+v login = %q", mine, conns[0].AccountLogin)
	}
}

func TestOAuthStatusListsConfiguredProviders(t *testing.T) {
	s := &Server{cfg: config.Config{OAuthClients: map[string]config.OAuthClient{"linear": {ID: "id", Secret: "secret"}}}, integrations: testRegistry()}
	rec := httptest.NewRecorder()
	s.oauthStatus(rec, httptest.NewRequest(http.MethodGet, "/api/v1/integrations/oauth/status", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "linear") || strings.Contains(body, "jira") {
		t.Fatalf("body = %s", body)
	}
}

func TestExchangeOAuthCodeBasic(t *testing.T) {
	var got map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "client" || pass != "secret" {
			t.Errorf("basic auth = %q %q %v", user, pass, ok)
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{"access_token":"notion-access","workspace_name":"Acme"}`))
	}))
	defer srv.Close()
	token, err := exchangeOAuthCodeBasic(t.Context(), oauthClientConfig{
		ClientID: "client", ClientSecret: "secret", TokenURL: srv.URL,
	}, "code-notion", "https://tandemesh.test/callback")
	if err != nil {
		t.Fatal(err)
	}
	if token.AccessToken != "notion-access" {
		t.Fatalf("token = %+v", token)
	}
	if got["grant_type"] != "authorization_code" || got["code"] != "code-notion" {
		t.Fatalf("body = %v", got)
	}
}

func TestOAuthNonceCleanup(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "nonce.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateOAuthNonce(t.Context(), "expired", time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	n, err := st.CleanupOAuthNonces(t.Context())
	if err != nil || n != 1 {
		t.Fatalf("n = %d, err = %v", n, err)
	}
	used, err := st.ConsumeOAuthNonce(t.Context(), "expired")
	if err != nil || used {
		t.Fatalf("used = %v, err = %v", used, err)
	}
}

func TestExchangeSlackOAuthTeam(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true,"access_token":"xoxb","team":{"id":"T1","name":"Acme"},"bot_user_id":"B1"}`))
	}))
	defer srv.Close()
	token, err := exchangeOAuthCode(t.Context(), oauthClientConfig{ClientID: "id", ClientSecret: "secret", TokenURL: srv.URL}, "code", "https://tandemesh.test/cb")
	if err != nil {
		t.Fatal(err)
	}
	if token.TeamID != "T1" || token.TeamName != "Acme" || token.BotUserID != "B1" {
		t.Fatalf("token = %+v", token)
	}
}

func TestOAuthResultPage(t *testing.T) {
	ts := newTestServer(t)
	resp, err := http.Get(ts.URL + "/oauth/result?provider=github&status=ok")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "Authorization complete") || !strings.Contains(string(body), "Back to providers") {
		t.Fatalf("status=%d body=%s", resp.StatusCode, body)
	}
}

func TestSlackRegisterURLCarriesTheManifest(t *testing.T) {
	reg := integration.NewRegistry()
	if err := reg.Register(&integration.Integration{Manifest: integration.Manifest{
		ID: "slack", Name: "Slack", Kind: integration.KindChat, Auth: integration.AuthOAuth2,
		OAuth: &integration.OAuthSpec{AuthorizeURL: "https://slack.test/authorize", TokenURL: "https://slack.test/token", Scopes: "chat:write,im:write"},
	}}); err != nil {
		t.Fatal(err)
	}
	manifestOf := func(publicURL string) map[string]any {
		s := &Server{cfg: config.Config{PublicURL: publicURL, AppURL: publicURL, OAuthRedirect: "public"}, integrations: reg}
		u, err := url.Parse(s.oauthRegisterURL("slack"))
		if err != nil || u.Host != "api.slack.com" {
			t.Fatalf("register url = %v %v", u, err)
		}
		var manifest map[string]any
		if err := json.Unmarshal([]byte(u.Query().Get("manifest_json")), &manifest); err != nil {
			t.Fatal(err)
		}
		return manifest
	}
	cfg := manifestOf("https://plane.example")["oauth_config"].(map[string]any)
	if bot := cfg["scopes"].(map[string]any)["bot"].([]any); len(bot) != 2 || bot[0] != "chat:write" {
		t.Fatalf("scopes = %v", cfg["scopes"])
	}
	if urls := cfg["redirect_urls"].([]any); urls[0] != "https://plane.example/api/v1/integrations/slack/oauth/callback" {
		t.Fatalf("redirect urls = %v", urls)
	}
	// Slack refuses http redirect URLs, so a local plane leaves them out.
	if _, ok := manifestOf("http://127.0.0.1:7070")["oauth_config"].(map[string]any)["redirect_urls"]; ok {
		t.Fatal("http callback was put in the manifest")
	}
	if (&Server{integrations: reg}).oauthRegisterURL("linear") != "" {
		t.Fatal("linear has no prefilled registration")
	}
}

func TestChannelIDAcceptsALink(t *testing.T) {
	for in, want := range map[string]string{
		"C0123ABCD":   "C0123ABCD",
		" C0123ABCD ": "C0123ABCD",
		"https://acme.slack.com/archives/C0123ABCD":     "C0123ABCD",
		"https://acme.slack.com/archives/C0123ABCD/p17": "C0123ABCD",
		"https://app.slack.com/client/T1/archives/G9?x": "G9",
	} {
		if got := channelID(in); got != want {
			t.Errorf("channelID(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNotifierPostsToTheConnectionChannel(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "channel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertConnection(t.Context(), &domain.Connection{ID: "conn_1", Provider: "slack", Name: "Slack", Instance: "C0123ABCD", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	// Authorized without a channel, chosen on the connection afterwards.
	s := &Server{store: st}
	cred := s.withConnectionChannel(t.Context(), integration.Credential{Provider: "slack", AccessToken: "xoxb", Fields: map[string]string{"auth": "oauth"}})
	if cred.Fields["channel"] != "C0123ABCD" || cred.Fields["auth"] != "oauth" {
		t.Fatalf("fields = %+v", cred.Fields)
	}
}

func TestNotionCallsBackThroughLocalhost(t *testing.T) {
	s := &Server{cfg: config.Config{Listen: "127.0.0.1:56059", OAuthRedirect: "loopback"}, integrations: testRegistry()}
	if got := s.oauthRedirectURI("notion"); got != "http://localhost:56059/api/v1/integrations/notion/oauth/callback" {
		t.Fatalf("notion callback = %s", got)
	}
	// Platforms that accept an IP keep the address already registered with them.
	if got := s.oauthRedirectURI("linear"); got != "http://127.0.0.1:56059/api/v1/integrations/linear/oauth/callback" {
		t.Fatalf("linear callback = %s", got)
	}
}
