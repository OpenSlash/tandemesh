package agent

import (
	"errors"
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

func TestCodexAccountUsesTheUsersLogin(t *testing.T) {
	provider := func(line string) string {
		return "model_provider = \"p\"\n[model_providers.p]\nbase_url = \"https://models.example.com/v1\"\n" + line
	}
	for name, c := range map[string]struct{ config, auth, login, base string }{
		"its own token":   {provider(`experimental_bearer_token = "k1"`), "", "k1", "https://models.example.com/v1"},
		"a named setting": {provider(`env_key = "MY_KEY"`), "", "k2", "https://models.example.com/v1"},
		"a saved API key": {"", `{"OPENAI_API_KEY": "k3"}`, "k3", "https://api.openai.com/v1"},
		"a local model":   {strings.Replace(provider(`env_key = "MY_KEY"`), "https://models.example.com", "http://127.0.0.1:1234", 1), "", "k2", "http://127.0.0.1:1234/v1"},
	} {
		t.Run(name, func(t *testing.T) {
			codexFiles(t, c.config, c.auth)
			got, err := codexAccount(map[string]string{"MY_KEY": "k2"})
			if err != nil {
				t.Fatal(err)
			}
			if got.model.login.Get("Authorization") != "Bearer "+c.login || got.model.base.String() != c.base {
				t.Fatalf("base %s, err %v", got.model.base, err)
			}
		})
	}
}

func TestCodexAccountSaysWhatIsMissing(t *testing.T) {
	for name, c := range map[string]struct{ config, auth, want string }{
		"no login":       {"", "", "API key"},
		"a subscription": {"", `{"auth_mode":"chatgpt","OPENAI_API_KEY":null,"tokens":{"access_token":"secret"}}`, "not a ChatGPT subscription"},
		"an unset key":   {"model_provider = \"p\"\n[model_providers.p]\nbase_url = \"https://x.example.com\"\nenv_key = \"NOT_SET_HERE\"", "", "NOT_SET_HERE"},
		"an unknown one": {`model_provider = "p"`, "", "provider"},
	} {
		t.Run(name, func(t *testing.T) {
			codexFiles(t, c.config, c.auth)
			if _, err := codexAccount(nil); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestIsolatedCodexSettingsHoldNoSecrets(t *testing.T) {
	codexFiles(t, `model_provider = "p"
personality = "friendly"
notify = ["secret"]
[model_providers.p]
base_url = "https://models.example.com/v1"
wire_api = "responses"
experimental_bearer_token = "secret"
http_headers = { x-team = "secret" }
query_params = { key = "secret" }
[mcp_servers.x]
command = "secret"
`, "")
	if err := os.WriteFile(filepath.Join(codexDir(), "AGENTS.md"), []byte("be brief"), 0o600); err != nil {
		t.Fatal(err)
	}
	a, err := codexAccount(nil)
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	if err := a.write(home, "chosen", "high"); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(home, ".codex", "config.toml"))
	text := string(raw)
	for _, want := range []string{`model = "chosen"`, `personality = "friendly"`, `wire_api = "responses"`, relayHost} {
		if !strings.Contains(text, want) {
			t.Errorf("no %s in %s", want, text)
		}
	}
	if strings.Contains(text, "secret") {
		t.Errorf("settings: %s", text)
	}
	if raw, _ := os.ReadFile(filepath.Join(home, ".codex", "AGENTS.md")); string(raw) != "be brief" {
		t.Errorf("instructions = %q", raw)
	}
}

func TestLentSkillsNeverOpenTheHome(t *testing.T) {
	codexFiles(t, "", "")
	user := t.TempDir()
	t.Setenv("HOME", user)
	skill := filepath.Join(codexDir(), "skills", "good")
	if err := os.MkdirAll(skill, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{skill, user} {
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(user, filepath.Join(codexDir(), "skills", "all")); err != nil {
		t.Skip("no links here")
	}
	home := t.TempDir()
	folders, err := lendSkills(home, map[string]string{".codex/skills": filepath.Join(codexDir(), "skills")}, true)
	if err != nil || len(folders) != 1 {
		t.Fatalf("lent %v, %v", folders, err)
	}
	if _, err := os.Stat(filepath.Join(home, ".codex", "skills", "good", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
}

func TestIsolatedRunsGetNoFilesFromOutside(t *testing.T) {
	a := NewACP(ACPConfig{})
	if _, err := a.handleRequest(t.Context(), Spec{Isolation: &Isolation{}}, "fs/read_text_file", []byte(`{"path":"/etc/hosts"}`)); err == nil {
		t.Fatal("read a file outside the walls")
	}
}

func TestOtherAgentsDoNotRunIsolated(t *testing.T) {
	if err := CanIsolate("gemini", ACPBackendSpec{Command: "gemini"}); !errors.Is(err, errNotIsolable) {
		t.Fatalf("err = %v", err)
	}
}

func TestGuestsGetNothingOfTheUsersOwn(t *testing.T) {
	codexFiles(t, `developer_instructions = "private"`, `{"OPENAI_API_KEY": "k"}`)
	if err := os.WriteFile(filepath.Join(codexDir(), "AGENTS.md"), []byte("private"), 0o600); err != nil {
		t.Fatal(err)
	}
	a, err := codexAccount(nil)
	if err != nil {
		t.Fatal(err)
	}
	a.forGuest()
	home := t.TempDir()
	if err := a.write(home, "", ""); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"config.toml", "AGENTS.md"} {
		if raw, err := os.ReadFile(filepath.Join(home, ".codex", name)); err != nil || strings.Contains(string(raw), "private") {
			t.Errorf("%s: %s %v", name, raw, err)
		}
	}
}
