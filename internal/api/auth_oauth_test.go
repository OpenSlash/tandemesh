package api

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/credentials"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/integration/jira"
	"github.com/OpenSlash/tandemesh/internal/store"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func TestGitLabOAuthStart(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "gitlab-oauth.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{User: "alice", OAuthClients: map[string]config.OAuthClient{"gitlab": {ID: "client", Secret: "secret"}}, PublicURL: "http://tandemesh.test", AppURL: "http://app.test"}
	srv := New(cfg, st, nil, hub.New(), testRegistry(), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(srv.Router())
	defer ts.Close()
	client := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get(ts.URL + "/api/v1/integrations/gitlab/oauth/start?workspace=ws_default&instance=acme/api&baseUrl=https://gitlab.test")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	if loc, _ := followHandOff(t, client, ts.URL, resp); !strings.Contains(loc, "gitlab.test/oauth/authorize") {
		t.Fatalf("location = %s", loc)
	}
}

func TestCompleteMemberOAuth(t *testing.T) {
	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":42,"login":"alice","email":"alice@example.com"}`))
	}))
	defer apiSrv.Close()
	st, err := store.Open(filepath.Join(t.TempDir(), "member-oauth.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	s := &Server{cfg: config.Config{GitHubAPIURL: apiSrv.URL}, store: st, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if err := s.completeMemberOAuth(t.Context(), "github", "ws_default", "alice", "", oauthToken{AccessToken: "token"}); err != nil {
		t.Fatal(err)
	}
	items, err := st.ListMemberIdentities(t.Context(), "alice")
	if err != nil || len(items) != 1 || items[0].ExternalID != "42" {
		t.Fatalf("items = %+v, err = %v", items, err)
	}
}

func TestCompleteGitLabMemberOAuth(t *testing.T) {
	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":7,"username":"alice","email":"alice@example.com"}`))
	}))
	defer apiSrv.Close()
	st, err := store.Open(filepath.Join(t.TempDir(), "member-gitlab.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	s := &Server{store: st, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if err := s.completeMemberOAuth(t.Context(), "gitlab", "ws_default", "alice", apiSrv.URL, oauthToken{AccessToken: "token"}); err != nil {
		t.Fatal(err)
	}
	items, err := st.ListMemberIdentities(t.Context(), "alice")
	if err != nil || len(items) != 1 || items[0].Provider != "gitlab" || items[0].ExternalID != "7" {
		t.Fatalf("items = %+v, err = %v", items, err)
	}
}

// atlassian answers for api.atlassian.com, which granted access to one site.
type atlassian struct{ t *testing.T }

func (a atlassian) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != "api.atlassian.com" || r.Header.Get("Authorization") != "Bearer token" {
		a.t.Errorf("request to %s with %q", r.URL, r.Header.Get("Authorization"))
	}
	body := `[{"id":"cloud-1","url":"https://acme.atlassian.net"}]`
	if r.URL.Path == "/ex/jira/cloud-1/rest/api/3/myself" {
		body = `{"accountId":"acc-1","displayName":"alice","emailAddress":"alice@example.com"}`
	}
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

func TestCompleteJiraMemberOAuth(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "member-jira.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	vault, err := credentials.New(st, "secret", log)
	if err != nil {
		t.Fatal(err)
	}
	ad := jira.New("")
	ad.Probe = &jira.Adapter{HTTPClient: &http.Client{Transport: atlassian{t}}}
	reg := integration.NewRegistry()
	if err := reg.Register(ad); err != nil {
		t.Fatal(err)
	}
	s := &Server{store: st, vault: vault, integrations: reg, log: log}
	if err := s.completeMemberOAuth(t.Context(), "jira", "ws_default", "alice", "https://acme.atlassian.net", oauthToken{AccessToken: "token"}); err != nil {
		t.Fatal(err)
	}
	items, _ := st.ListMemberIdentities(t.Context(), "alice")
	if len(items) != 1 || items[0].Provider != "jira" || items[0].ExternalID != "acc-1" || items[0].BaseURL != "https://acme.atlassian.net" {
		t.Fatalf("items = %+v", items)
	}
	// With the email of the account, an unmarked token would be sent as a password.
	cred, ok, err := vault.Get(t.Context(), "jira", items[0].CredentialSubject)
	if err != nil || !ok || cred.Fields["auth"] != "oauth" {
		t.Fatalf("credential = %+v ok=%v err=%v", cred, ok, err)
	}
}

func TestConnectedSite(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "site.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	reg := integration.NewRegistry()
	if err := reg.Register(jira.New("")); err != nil {
		t.Fatal(err)
	}
	s := &Server{store: st, integrations: reg, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if got := s.connectedSite(t.Context(), "jira"); got != "" {
		t.Fatalf("site without a connection = %q", got)
	}
	if err := st.UpsertConnection(t.Context(), &domain.Connection{ID: "conn_1", Provider: "jira", Name: "Acme", BaseURL: "https://acme.atlassian.net", Status: domain.ConnectionConnected, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if got := s.connectedSite(t.Context(), "jira"); got != "https://acme.atlassian.net" {
		t.Fatalf("site = %q", got)
	}
}

func TestCompleteLinearMemberOAuth(t *testing.T) {
	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"viewer":{"id":"usr-1","name":"alice","email":"alice@example.com"}}}`))
	}))
	defer apiSrv.Close()
	st, err := store.Open(filepath.Join(t.TempDir(), "member-linear.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	s := &Server{store: st, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if err := s.completeMemberOAuth(t.Context(), "linear", "ws_default", "alice", apiSrv.URL, oauthToken{AccessToken: "token"}); err != nil {
		t.Fatal(err)
	}
	items, _ := st.ListMemberIdentities(t.Context(), "alice")
	if len(items) != 1 || items[0].Provider != "linear" || items[0].ExternalID != "usr-1" {
		t.Fatalf("items = %+v", items)
	}
}

func TestSlackOAuthStart(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "slack-oauth.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{User: "alice", OAuthClients: map[string]config.OAuthClient{"slack": {ID: "client", Secret: "secret"}}, PublicURL: "http://tandemesh.test", AppURL: "http://app.test"}
	srv := New(cfg, st, nil, hub.New(), testRegistry(), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(srv.Router())
	defer ts.Close()
	client := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get(ts.URL + "/api/v1/integrations/slack/oauth/start?workspace=ws_default&channel=C1")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	if loc, _ := followHandOff(t, client, ts.URL, resp); !strings.Contains(loc, "slack.com/oauth/v2/authorize") {
		t.Fatalf("location = %s", loc)
	}
}
