package api

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/credentials"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/pkg/integration"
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

// A person's account that the platform no longer honours counts as not
// connected, so the repository's connection is used instead.
func TestDeadPersonalAccountIsNotUsed(t *testing.T) {
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, "<html>")
	}))
	t.Cleanup(platform.Close)
	srv, st, _, _ := deployFixture(t)
	ctx := t.Context()
	cred := integration.Credential{Provider: "github", Subject: "mid:1", AccessToken: "old", RefreshToken: "r", ExpiresAt: time.Now().Add(time.Hour)}
	srv.vault = testVault(t, st, cred)
	srv.vault.RefreshClient = func(context.Context, integration.Credential) (credentials.OAuthClient, bool) {
		return credentials.OAuthClient{TokenURL: platform.URL}, true
	}
	if err := st.UpsertMemberIdentity(ctx, &domain.MemberIdentity{ID: "mid_1", MemberID: "alice", Provider: "github", ExternalID: "1", CredentialSubject: "mid:1"}); err != nil {
		t.Fatal(err)
	}
	task := &domain.Task{Provider: "github", Instance: "acme/site"}
	if _, ok := srv.memberCredentialFor(ctx, task, "alice"); !ok {
		t.Fatal("a live account is not used")
	}
	cred.ExpiresAt = time.Now().Add(-time.Hour)
	if err := srv.vault.Put(ctx, cred); err != nil {
		t.Fatal(err)
	}
	if _, ok := srv.memberCredentialFor(ctx, task, "alice"); ok {
		t.Fatal("an expired account is used")
	}
}

// A personal token linked before servers were recorded must still go to
// the self-hosted server the account is on, not the platform's cloud.
func TestPersonalTokenGoesToTheAccountsServer(t *testing.T) {
	srv, st, _, _ := deployFixture(t)
	ctx := t.Context()
	srv.vault = testVault(t, st, integration.Credential{Provider: "plane", Subject: "mid:p", AccessToken: "tok"})
	if err := st.UpsertConnection(ctx, &domain.Connection{ID: "conn_p", Provider: "plane", BaseURL: "https://plane.example.test", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertBinding(ctx, &domain.ResourceBinding{ID: "bind_p", WorkspaceID: "ws_default", ConnectionID: "conn_p", Provider: "plane", ExternalID: "acme/p1", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertMemberIdentity(ctx, &domain.MemberIdentity{ID: "mid_p", MemberID: "alice", Provider: "plane", BaseURL: "https://plane.example.test", ExternalID: "u1", CredentialSubject: "mid:p"}); err != nil {
		t.Fatal(err)
	}
	cred, ok := srv.memberCredentialFor(ctx, &domain.Task{Provider: "plane", Instance: "acme/p1"}, "alice")
	if !ok || cred.BaseURL != "https://plane.example.test" {
		t.Fatalf("credential = %q ok=%v", cred.BaseURL, ok)
	}
}
