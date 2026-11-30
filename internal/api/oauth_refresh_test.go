package api

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/integration"
)

// An OAuth app saved in the UI must also drive token refresh, against the
// connection's own host for self-hosted providers.
func TestOAuthRefreshClientUsesSavedApp(t *testing.T) {
	_, st := newTestServerWithStore(t)
	vault := testVault(t, st)
	srv := New(config.Config{User: "alice"}, st, nil, hub.New(), testRegistry(), vault, slog.New(slog.NewTextHandler(io.Discard, nil)))

	cred := integration.Credential{Provider: "gitlab", BaseURL: "https://git.example.com"}
	if _, ok := srv.OAuthRefreshClient(t.Context(), cred); ok {
		t.Fatal("refresh client without an OAuth app")
	}
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	resp, body := doJSON(t, http.MethodPut, ts.URL+"/api/v1/integrations/gitlab/oauth/config", map[string]any{"clientId": "cid", "clientSecret": "csec"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("save app = %d %v", resp.StatusCode, body)
	}
	client, ok := srv.OAuthRefreshClient(t.Context(), cred)
	if !ok || client.ClientID != "cid" || client.ClientSecret != "csec" || client.TokenURL != "https://git.example.com/oauth/token" {
		t.Fatalf("refresh client = %+v ok=%v", client, ok)
	}
	if _, ok := srv.OAuthRefreshClient(t.Context(), integration.Credential{Provider: "outline"}); ok {
		t.Fatal("refresh client for a provider without OAuth")
	}
}
