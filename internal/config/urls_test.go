package config

import "testing"

func TestURLs(t *testing.T) {
	for _, tc := range []struct {
		name               string
		cfg                Config
		local, ext, webURL string
	}{
		{"desktop random port", Config{Listen: "127.0.0.1:51234"}, "http://127.0.0.1:51234", "http://127.0.0.1:51234", "http://127.0.0.1:51234"},
		{"all interfaces", Config{Listen: ":8080"}, "http://127.0.0.1:8080", "http://127.0.0.1:8080", "http://127.0.0.1:8080"},
		{"public url", Config{Listen: ":8080", PublicURL: "https://mesh.example.com/"}, "http://127.0.0.1:8080", "https://mesh.example.com", "https://mesh.example.com"},
		{"dev web server", Config{Listen: ":8080", AppURL: "http://localhost:5173"}, "http://127.0.0.1:8080", "http://127.0.0.1:8080", "http://localhost:5173"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.cfg.LocalURL(); got != tc.local {
				t.Errorf("LocalURL = %q, want %q", got, tc.local)
			}
			if got := tc.cfg.ExternalURL(); got != tc.ext {
				t.Errorf("ExternalURL = %q, want %q", got, tc.ext)
			}
			if got := tc.cfg.WebURL(); got != tc.webURL {
				t.Errorf("WebURL = %q, want %q", got, tc.webURL)
			}
		})
	}
}

func TestOAuthClients(t *testing.T) {
	got := oauthClients([]string{
		"TANDEMESH_LINEAR_CLIENT_ID=lin", "TANDEMESH_LINEAR_CLIENT_SECRET=sec",
		"TANDEMESH_JIRA_CLIENT_ID=only-id",
		"TANDEMESH_CLIENT_ID=no-provider", "TANDEMESH_CLIENT_SECRET=x",
		"OTHER_GITHUB_CLIENT_ID=ignored", "OTHER_GITHUB_CLIENT_SECRET=ignored",
	})
	if len(got) != 1 || got["linear"] != (OAuthClient{ID: "lin", Secret: "sec"}) {
		t.Fatalf("clients = %+v", got)
	}
}

func TestCheckSecrets(t *testing.T) {
	tests := []struct {
		name string
		cfg  Config
		ok   bool
	}{
		{"loopback keeps dev defaults", Config{Listen: "127.0.0.1:8080", JoinToken: DefaultJoinToken}, true},
		{"localhost keeps dev defaults", Config{Listen: "localhost:8080", JoinToken: DefaultJoinToken}, true},
		{"all interfaces need a join token", Config{Listen: ":8080", JoinToken: DefaultJoinToken, MasterKey: "k"}, false},
		{"all interfaces need a master key", Config{Listen: "0.0.0.0:8080", JoinToken: "j"}, false},
		{"all interfaces with secrets", Config{Listen: ":8080", JoinToken: "j", MasterKey: "k"}, true},
		{"insecure override", Config{Listen: ":8080", JoinToken: DefaultJoinToken, AllowInsecure: true}, true},
		{"tailnet node needs secrets", Config{Listen: "127.0.0.1:8080", JoinToken: DefaultJoinToken, Tailscale: Tailscale{Enabled: true}}, false},
		{"tailnet node with secrets", Config{Listen: "127.0.0.1:8080", JoinToken: "j", MasterKey: "k", Tailscale: Tailscale{Enabled: true}}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.cfg.CheckSecrets(); (err == nil) != tc.ok {
				t.Fatalf("CheckSecrets() = %v, want ok=%v", err, tc.ok)
			}
		})
	}
}
