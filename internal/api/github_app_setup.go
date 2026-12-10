package api

import (
	"context"
	"encoding/json"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/githubapp"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// A GitHub App created from the console is kept in the vault under this
// provider, so self-hosted planes need no environment variables for it.
const (
	githubAppVaultProvider = "github_app"
	githubAppVaultSubject  = "app"
)

// LoadGitHubApp uses the app created from the console unless the
// environment configures one.
func (s *Server) LoadGitHubApp(ctx context.Context) {
	if s.githubApp == nil || s.githubApp.Enabled() || s.vault == nil {
		return
	}
	if app, ok := s.savedGitHubApp(ctx); ok {
		s.githubApp.Use(app)
	}
}

func (s *Server) savedGitHubApp(ctx context.Context) (githubapp.App, bool) {
	if s.vault == nil {
		return githubapp.App{}, false
	}
	cred, ok, err := s.vault.Get(ctx, githubAppVaultProvider, githubAppVaultSubject)
	if err != nil || !ok || cred.AccessToken == "" {
		return githubapp.App{}, false
	}
	f := cred.Fields
	return githubapp.App{
		ID: f["id"], Slug: f["slug"], PrivateKey: cred.AccessToken,
		ClientID: f["clientId"], ClientSecret: f["clientSecret"], WebhookSecret: f["webhookSecret"],
		HTMLURL: f["htmlUrl"], Owner: f["owner"],
	}, true
}

func (s *Server) githubAppStatus(w http.ResponseWriter, r *http.Request) {
	enabled := s.githubApp != nil && s.githubApp.Enabled()
	out := map[string]any{"enabled": enabled}
	if !enabled {
		writeJSON(w, http.StatusOK, out)
		return
	}
	app := s.githubApp.Current()
	out["slug"] = app.Slug
	out["htmlUrl"] = "https://github.com/apps/" + app.Slug
	if saved, ok := s.savedGitHubApp(r.Context()); ok && saved.ID == app.ID {
		out["source"] = "console"
		out["owner"] = saved.Owner
	} else {
		out["source"] = "env"
	}
	writeJSON(w, http.StatusOK, out)
}

// githubAppManifest sends the browser to GitHub with a prefilled app, owned
// by the person's account, which they create with one click; GitHub then
// returns to githubAppManifestCallback with a code for the app's credentials.
func (s *Server) githubAppManifest(w http.ResponseWriter, r *http.Request) {
	workspaceID := r.URL.Query().Get("workspace")
	if workspaceID == "" {
		workspaceID = "ws_default"
	}
	if !s.requireWorkspace(w, r, workspaceID) {
		return
	}
	if s.githubApp == nil || s.vault == nil {
		writeErr(w, http.StatusBadRequest, "E_APP", "GitHub App setup is unavailable")
		return
	}
	state := githubOAuthState{
		Provider: "github_manifest", Workspace: workspaceID, External: r.URL.Query().Get("external") == "1",
		Nonce: ulid.Make().String(), Expires: time.Now().Add(30 * time.Minute).Unix(),
	}
	signed, err := s.signOAuthState(state)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_OAUTH", err.Error())
		return
	}
	form := strings.TrimRight(s.oauthBaseURL(), "/") + "/api/v1/integrations/github/app/manifest/form?" + url.Values{"state": {signed}}.Encode()
	s.handOff(w, r, "tandemesh_oauth_state", signed, form)
}

// githubAppManifestForm posts the manifest to GitHub. It is reached without
// the console's credentials, so it serves only a state the plane signed.
func (s *Server) githubAppManifestForm(w http.ResponseWriter, r *http.Request) {
	signed := r.URL.Query().Get("state")
	state, ok := s.verifyOAuthState(signed)
	if !ok || state.Provider != "github_manifest" {
		writeErr(w, http.StatusBadRequest, "E_OAUTH", "setup expired; start again")
		return
	}
	manifest, err := json.Marshal(s.githubAppManifestFor())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_APP", err.Error())
		return
	}
	action := "https://github.com/settings/apps/new"
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = manifestPage.Execute(w, map[string]string{
		"Action": action + "?" + url.Values{"state": {signed}}.Encode(), "Manifest": string(manifest),
	})
}

// GitHub accepts a manifest only as a form POST from the browser.
var manifestPage = template.Must(template.New("manifest").Parse(`<!doctype html>
<meta charset="utf-8"><title>GitHub</title>
<body style="font:14px system-ui;padding:2rem">
<form id="f" method="post" action="{{.Action}}">
<input type="hidden" name="manifest" value="{{.Manifest}}">
<button type="submit">Continue to GitHub</button>
</form>
<script>document.getElementById("f").submit()</script>
</body>`))

func (s *Server) githubAppManifestFor() map[string]any {
	base := strings.TrimRight(s.oauthBaseURL(), "/")
	manifest := map[string]any{
		"name":          "Tandemesh " + strings.ToLower(ulid.Make().String()[20:]),
		"url":           "https://github.com/OpenSlash/tandemesh",
		"redirect_url":  base + "/api/v1/integrations/github/app/manifest/callback",
		"callback_urls": []string{s.redirectURI()},
		"setup_url":     base + "/api/v1/integrations/github/app/callback",
		// Installable on any account, so the install page offers the
		// person's organizations; only installs started here connect.
		"public": true,
		"default_permissions": map[string]string{
			"issues": "write", "pull_requests": "write", "contents": "write", "metadata": "read",
			"checks": "read", "statuses": "read",
		},
	}
	// GitHub must reach the webhook, so a plane only on this computer skips
	// it and syncs by polling instead, as /capabilities reports.
	if s.isPublicProfile() && strings.HasPrefix(s.publicBaseURL(), "https://") {
		manifest["hook_attributes"] = map[string]any{"url": strings.TrimRight(s.publicBaseURL(), "/") + "/webhooks/github/app"}
		manifest["default_events"] = []string{"issues", "issue_comment", "pull_request", "push"}
	}
	return manifest
}

func (s *Server) githubAppManifestCallback(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("tandemesh_oauth_state")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "E_OAUTH", "missing state cookie")
		return
	}
	state, ok := s.verifyOAuthState(cookie.Value)
	if !ok || state.Provider != "github_manifest" || r.URL.Query().Get("state") != cookie.Value {
		writeErr(w, http.StatusBadRequest, "E_OAUTH", "state mismatch")
		return
	}
	code := r.URL.Query().Get("code")
	if code == "" {
		writeErr(w, http.StatusBadRequest, "E_OAUTH", "missing code")
		return
	}
	app, err := s.githubApp.ConvertManifest(r.Context(), code)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "E_APP", err.Error())
		return
	}
	if err := s.vault.Put(r.Context(), integration.Credential{
		Provider: githubAppVaultProvider, Subject: githubAppVaultSubject, AccessToken: app.PrivateKey,
		Fields: map[string]string{
			"id": app.ID, "slug": app.Slug, "clientId": app.ClientID, "clientSecret": app.ClientSecret,
			"webhookSecret": app.WebhookSecret, "htmlUrl": app.HTMLURL, "owner": app.Owner,
		},
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_VAULT", err.Error())
		return
	}
	s.githubApp.Use(app)
	// Installing is the next step either way, so go straight to it.
	install := githubOAuthState{
		Provider: "github_app", Workspace: state.Workspace, External: state.External,
		Nonce: ulid.Make().String(), Expires: time.Now().Add(10 * time.Minute).Unix(),
	}
	signed, err := s.signOAuthState(install)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_OAUTH", err.Error())
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: "tandemesh_oauth_state", Value: signed, Path: "/api/v1/integrations",
		HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: 600,
	})
	http.Redirect(w, r, s.githubApp.InstallURL(signed), http.StatusFound)
}

// deleteGitHubApp forgets the app created from the console. The app itself
// stays on GitHub, where its owner can delete it.
func (s *Server) deleteGitHubApp(w http.ResponseWriter, r *http.Request) {
	saved, ok := s.savedGitHubApp(r.Context())
	if !ok {
		writeErr(w, http.StatusNotFound, "E_APP", "no GitHub App was created from the console")
		return
	}
	if _, err := s.vault.Delete(r.Context(), githubAppVaultProvider, githubAppVaultSubject); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_VAULT", err.Error())
		return
	}
	if s.githubApp.Current().ID == saved.ID {
		s.githubApp.Use(githubapp.App{})
	}
	w.WriteHeader(http.StatusNoContent)
}
