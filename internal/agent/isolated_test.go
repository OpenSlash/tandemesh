package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func codexFiles(t *testing.T, config, auth string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("CODEX_HOME", dir)
	t.Setenv("OPENAI_API_KEY", "")
	for name, text := range map[string]string{"config.toml": config, "auth.json": auth} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCodexAccountFindsTheKeyAndSite(t *testing.T) {
	provider := func(line string) string {
		return "model = \"m\"\nmodel_provider = \"p\"\n[model_providers.p]\nbase_url = \"https://models.example.com/v1\"\n" + line
	}
	for name, c := range map[string]struct{ config, auth, key, site string }{
		"its own token":   {provider(`experimental_bearer_token = "k1"`), "", "k1", "models.example.com:443"},
		"a named setting": {provider(`env_key = "MY_KEY"`), "", "k2", "models.example.com:443"},
		"a saved API key": {"", `{"OPENAI_API_KEY": "k3"}`, "k3", "api.openai.com:443"},
		"its own port":    {strings.Replace(provider(`env_key = "MY_KEY"`), ".com/", ".com:8443/", 1), "", "k2", "models.example.com:8443"},
	} {
		t.Run(name, func(t *testing.T) {
			codexFiles(t, c.config, c.auth)
			got, err := codexAccount(map[string]string{"MY_KEY": "k2"})
			if err != nil {
				t.Fatal(err)
			}
			if got.site != c.site || got.env[0] != modelKeyEnv+"="+c.key {
				t.Fatalf("site %s", got.site)
			}
		})
	}
}

func TestCodexAccountSaysWhatIsMissing(t *testing.T) {
	for name, c := range map[string]struct{ config, auth, want string }{
		"a ChatGPT sign-in": {"", `{"OPENAI_API_KEY": null, "tokens": {"access_token": "x"}}`, "API key"},
		"a local model":     {"model_provider = \"p\"\n[model_providers.p]\nbase_url = \"http://127.0.0.1:1234/v1\"\nexperimental_bearer_token = \"k\"", "", "on this computer"},
		"an unknown one":    {`model_provider = "p"`, "", "provider"},
	} {
		t.Run(name, func(t *testing.T) {
			codexFiles(t, c.config, c.auth)
			if _, err := codexAccount(nil); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestIsolatedCodexSettingsHoldNoKeyAndNoExtras(t *testing.T) {
	codexFiles(t, `model_provider = "p"
[model_providers.p]
base_url = "https://models.example.com/v1"
wire_api = "responses"
experimental_bearer_token = "secret"
[mcp_servers.x]
command = "tool"
`, "")
	a, err := codexAccount(nil)
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	if err := a.write(filepath.Join(home, ".codex"), "chosen", "high"); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(home, ".codex", "config.toml"))
	text := string(raw)
	if strings.Contains(text, "secret") || strings.Contains(text, "mcp_servers") || !strings.Contains(text, `model = "chosen"`) || !strings.Contains(text, `wire_api = "responses"`) {
		t.Fatalf("settings: %s", text)
	}
}

func TestIsolatedRunsGetNoFilesFromOutside(t *testing.T) {
	a := NewACP(ACPConfig{})
	if _, err := a.handleRequest(t.Context(), Spec{Isolation: &Isolation{}}, "fs/read_text_file", []byte(`{"path":"/etc/hosts"}`)); err == nil {
		t.Fatal("read a file outside the walls")
	}
}

func TestOnlyCodexRunsIsolated(t *testing.T) {
	if CanIsolate("claude", ACPBackendSpec{Command: "claude-agent-acp"}) == nil {
		t.Fatal("claude accepted")
	}
}
