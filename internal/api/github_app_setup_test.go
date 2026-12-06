package api

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"html"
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
	"github.com/OpenSlash/tandemesh/internal/githubapp"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/store"
)

func TestGitHubAppCreatedFromConsole(t *testing.T) {
	github := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/app-manifests/code-1/conversions" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":42,"slug":"tandemesh-ab12","pem":"-----BEGIN RSA PRIVATE KEY-----\nx\n-----END RSA PRIVATE KEY-----","client_id":"Iv23abc","client_secret":"shh","webhook_secret":"hook","html_url":"https://github.com/apps/tandemesh-ab12","owner":{"login":"alice"}}`))
	}))
	defer github.Close()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	vault := testVault(t, st)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := config.Config{User: "alice", DBPath: dbPath, SessionKey: "test-key"}
	srv := New(cfg, st, nil, hub.New(), testRegistry(), vault, log)
	srv.ConfigureGitHubApp(githubapp.New("", "", "", github.URL))
	ts := httptest.NewServer(srv.Router())
	defer ts.Close()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	resp, err := client.Get(ts.URL + "/api/v1/integrations/github/app/manifest?workspace=ws_default")
	if err != nil {
		t.Fatal(err)
	}
	formURL, cookie := followHandOff(t, client, ts.URL, resp)
	if cookie == nil {
		t.Fatal("no state cookie")
	}
	resp, err = client.Get(ts.URL + mustPath(t, formURL))
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	body := html.UnescapeString(string(page))
	if !strings.Contains(body, "https://github.com/settings/apps/new?state=") ||
		!strings.Contains(body, "/api/v1/integrations/github/app/manifest/callback") {
		t.Fatalf("manifest page = %s", body)
	}

	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/integrations/github/app/manifest/callback?code=code-1&state="+cookie.Value, nil)
	req.AddCookie(cookie)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound || !strings.HasPrefix(resp.Header.Get("Location"), "https://github.com/apps/tandemesh-ab12/installations/new?state=") {
		t.Fatalf("callback = %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
	if id, secret, ok := srv.oauthClient(t.Context(), "github"); !ok || id != "Iv23abc" || secret != "shh" {
		t.Fatalf("github sign-in client = %q %q %v", id, secret, ok)
	}

	// A restarted plane picks the app up again.
	restarted := New(cfg, st, nil, hub.New(), testRegistry(), vault, log)
	restarted.ConfigureGitHubApp(githubapp.New("", "", "", github.URL))
	restarted.LoadGitHubApp(t.Context())
	if app := restarted.githubApp.Current(); !restarted.githubApp.Enabled() || app.WebhookSecret != "hook" {
		t.Fatalf("reloaded app = %+v", app)
	}

	var status struct {
		Enabled bool   `json:"enabled"`
		Source  string `json:"source"`
		Owner   string `json:"owner"`
	}
	statusOf := func() {
		resp, err := http.Get(ts.URL + "/api/v1/integrations/github/app/status")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		status.Enabled, status.Source, status.Owner = false, "", ""
		if err := json.NewDecoder(resp.Body).Decode(&status); err != nil {
			t.Fatal(err)
		}
	}
	statusOf()
	if !status.Enabled || status.Source != "console" || status.Owner != "alice" {
		t.Fatalf("status = %+v", status)
	}
	req, _ = http.NewRequest(http.MethodDelete, ts.URL+"/api/v1/integrations/github/app", nil)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete = %d", resp.StatusCode)
	}
	statusOf()
	if status.Enabled {
		t.Fatalf("status after delete = %+v", status)
	}
}

func TestOAuthReturnPagesSkipTheLocalToken(t *testing.T) {
	for path, want := range map[string]bool{
		"/oauth/result": true,
		"/api/v1/integrations/github/oauth/callback":        true,
		"/api/v1/integrations/linear/oauth/callback":        true,
		"/api/v1/integrations/github/app/callback":          true,
		"/api/v1/integrations/github/app/manifest/callback": true,
		"/api/v1/integrations/github/app/manifest":          false,
		"/api/v1/integrations/github/oauth/start":           false,
		"/api/v1/integrations/linear/oauth/config":          false,
		"/api/v1/integrations/x/y/oauth/callback":           false,
		"/api/v1/connections":                               false,
	} {
		if got := isOAuthReturn(path); got != want {
			t.Errorf("isOAuthReturn(%q) = %v, want %v", path, got, want)
		}
	}
}

// followHandOff follows a start redirect through the plane's hand-off page,
// as a browser would, and returns where it leads and the state cookie set.
func followHandOff(t *testing.T, client *http.Client, base string, resp *http.Response) (string, *http.Cookie) {
	t.Helper()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("start = %d", resp.StatusCode)
	}
	loc := resp.Header.Get("Location")
	if !strings.Contains(loc, "/api/v1/integrations/flow?") {
		t.Fatalf("start went to %s, not the hand-off", loc)
	}
	next, err := client.Get(base + mustPath(t, loc))
	if err != nil {
		t.Fatal(err)
	}
	next.Body.Close()
	if next.StatusCode != http.StatusFound {
		t.Fatalf("hand-off = %d", next.StatusCode)
	}
	var cookie *http.Cookie
	for _, c := range next.Cookies() {
		if strings.HasSuffix(c.Name, "_state") {
			cookie = c
		}
	}
	return next.Header.Get("Location"), cookie
}

func mustPath(t *testing.T, raw string) string {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u.RequestURI()
}

func TestHandOffRejectsAnUnsignedTarget(t *testing.T) {
	s := &Server{cfg: config.Config{SessionKey: "k"}}
	signed, _ := s.signOAuthState(githubOAuthState{Provider: "github_app", Nonce: "n", Expires: time.Now().Add(time.Minute).Unix()})
	values := url.Values{"c": {"tandemesh_oauth_state"}, "s": {signed}, "to": {"https://evil.example"}}
	values.Set("sig", s.flowSignature("tandemesh_oauth_state", signed, "https://github.com/apps/x"))
	rec := httptest.NewRecorder()
	s.oauthFlow(rec, httptest.NewRequest(http.MethodGet, "/api/v1/integrations/flow?"+values.Encode(), nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("tampered hand-off = %d", rec.Code)
	}
}

func TestGitHubAppInstallBindsNothingAndReusesItsConnection(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pemKey := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	github := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/app/installations":
			_, _ = w.Write([]byte(`[{"id":7,"account":{"login":"acme","type":"Organization"}}]`))
		case "/app/installations/7/access_tokens":
			_, _ = w.Write([]byte(`{"token":"ghs_x","expires_at":"2030-01-01T00:00:00Z"}`))
		default:
			t.Errorf("unexpected %s", r.URL.Path)
		}
	}))
	defer github.Close()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	srv := New(config.Config{User: "alice", DBPath: dbPath, SessionKey: "test-key"}, st, nil, hub.New(), testRegistry(), testVault(t, st), slog.New(slog.NewTextHandler(io.Discard, nil)))
	srv.ConfigureGitHubApp(githubapp.New("1", "tandemesh-x", string(pemKey), github.URL))
	ts := httptest.NewServer(srv.Router())
	defer ts.Close()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	install := func() string {
		resp, err := client.Get(ts.URL + "/api/v1/integrations/github/app/start?workspace=ws_default")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		_, cookie := followHandOff(t, client, ts.URL, resp)
		req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/integrations/github/app/callback?installation_id=7&state="+url.QueryEscape(cookie.Value), nil)
		req.AddCookie(cookie)
		resp, err = client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusFound || !strings.Contains(resp.Header.Get("Location"), "/providers?bind=conn_") {
			t.Fatalf("callback = %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}
		return resp.Header.Get("Location")
	}
	first, second := install(), install()
	if first != second {
		t.Fatalf("reinstall made another connection: %s then %s", first, second)
	}
	bindings, err := st.ListAllBindings(t.Context())
	if err != nil || len(bindings) != 0 {
		t.Fatalf("bindings = %+v %v", bindings, err)
	}
	connections, _ := st.ListConnections(t.Context(), "github")
	accounts, _ := st.ListConnectionAccounts(t.Context(), connections[0].ID)
	if len(connections) != 1 || len(accounts) != 1 || connections[0].Instance != "acme" {
		t.Fatalf("connections = %+v accounts = %+v", connections, accounts)
	}
}
