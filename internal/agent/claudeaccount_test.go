package agent

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// claudeFiles sets up a user's Claude Code, by file name.
func claudeFiles(t *testing.T, files map[string]string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	for _, name := range append([]string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_BASE_URL", "ANTHROPIC_CUSTOM_HEADERS",
		"CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_FOUNDRY"}, claudeKeptEnv...) {
		t.Setenv(name, "")
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestClaudeAccountUsesTheUsersKey(t *testing.T) {
	for name, c := range map[string]struct {
		files              map[string]string
		env                map[string]string
		header, want, base string
	}{
		"a key in the settings": {map[string]string{"settings.json": `{"env":{"ANTHROPIC_API_KEY":"k1"}}`}, nil, "X-Api-Key", "k1", "https://api.anthropic.com"},
		"a gateway": {map[string]string{"settings.json": `{"env":{"ANTHROPIC_AUTH_TOKEN":"k2","ANTHROPIC_BASE_URL":"https://gw.example.com/claude"}}`}, nil,
			"Authorization", "Bearer k2", "https://gw.example.com/claude"},
		"a gateway, whatever is saved": {map[string]string{".claude.json": `{`, "settings.json": `{"env":{"ANTHROPIC_AUTH_TOKEN":"k6"}}`}, nil, "Authorization", "Bearer k6", "https://api.anthropic.com"},
		"the agent's own":              {nil, map[string]string{"ANTHROPIC_API_KEY": "k3"}, "X-Api-Key", "k3", "https://api.anthropic.com"},
		"a Console sign-in":            {map[string]string{".claude.json": `{"primaryApiKey":"k4"}`}, nil, "X-Api-Key", "k4", "https://api.anthropic.com"},
		"the settings come first":      {map[string]string{"settings.json": `{"env":{"ANTHROPIC_API_KEY":"k5"}}`}, map[string]string{"ANTHROPIC_API_KEY": "k3"}, "X-Api-Key", "k5", "https://api.anthropic.com"},
		"headers of a gateway":         {map[string]string{"settings.json": `{"env":{"ANTHROPIC_API_KEY":"k","ANTHROPIC_CUSTOM_HEADERS":"x-a: 1\nx-team: blue"}}`}, nil, "X-Team", "blue", "https://api.anthropic.com"},
	} {
		t.Run(name, func(t *testing.T) {
			claudeFiles(t, c.files)
			got, err := claudeAccount(c.env)
			if err != nil {
				t.Fatal(err)
			}
			if got.model.login.Get(c.header) != c.want || got.model.base.String() != c.base {
				t.Fatalf("base %s, err %v", got.model.base, err)
			}
		})
	}
}

func TestClaudeAccountSaysWhatIsMissing(t *testing.T) {
	for name, c := range map[string]struct{ settings, want string }{
		"a subscription":      {`{}`, "not a subscription"},
		"another cloud":       {`{"env":{"CLAUDE_CODE_USE_BEDROCK":"1","ANTHROPIC_API_KEY":"k"}}`, "CLAUDE_CODE_USE_BEDROCK"},
		"a broken address":    {`{"env":{"ANTHROPIC_BASE_URL":"gateway","ANTHROPIC_API_KEY":"k"}}`, "ANTHROPIC_BASE_URL"},
		"unreadable settings": {`{`, "settings"},
	} {
		t.Run(name, func(t *testing.T) {
			claudeFiles(t, map[string]string{"settings.json": c.settings, ".credentials.json": `{"claudeAiOauth":{"accessToken":"secret"}}`})
			if _, err := claudeAccount(nil); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestIsolatedClaudeSettingsHoldNoSecrets(t *testing.T) {
	claudeFiles(t, map[string]string{
		"settings.json": `{"language":"french","apiKeyHelper":"secret","hooks":{"Stop":[{"hooks":[{"type":"command","command":"secret"}]}]},
			"permissions":{"defaultMode":"plan","allow":["Bash(secret)"]},
			"env":{"ANTHROPIC_API_KEY":"secret","ANTHROPIC_CUSTOM_HEADERS":"x: secret","OTHER":"secret","ANTHROPIC_DEFAULT_OPUS_MODEL":"my-opus"}}`,
		"CLAUDE.md": "be brief",
	})
	a, err := claudeAccount(nil)
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	if err := a.write(home, "chosen", "high"); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(home, ".claude", "settings.json"))
	all := string(raw) + strings.Join(a.env, "\n")
	for _, want := range []string{`"language":"french"`, `"defaultMode":"bypassPermissions"`, "ANTHROPIC_DEFAULT_OPUS_MODEL=my-opus", "ANTHROPIC_MODEL=chosen", "MAX_THINKING_TOKENS=8192", "http://" + relayHost} {
		if !strings.Contains(all, want) {
			t.Errorf("no %s in %s", want, all)
		}
	}
	if strings.Contains(all, "secret") {
		t.Errorf("inside: %s", all)
	}
	if raw, _ := os.ReadFile(filepath.Join(home, ".claude", "CLAUDE.md")); string(raw) != "be brief" {
		t.Errorf("instructions = %q", raw)
	}
	if runtime.GOOS == "windows" && !slices.ContainsFunc(a.env, func(kv string) bool { return strings.HasPrefix(kv, "CLAUDE_CODE_GIT_BASH_PATH=") }) {
		t.Error("no shell")
	}
}

func TestGuestsGetNoInstructionsOfClaudes(t *testing.T) {
	claudeFiles(t, map[string]string{"settings.json": `{"env":{"ANTHROPIC_API_KEY":"k"}}`, "CLAUDE.md": "private"})
	a, err := claudeAccount(nil)
	if err != nil {
		t.Fatal(err)
	}
	a.forGuest()
	home := t.TempDir()
	if err := a.write(home, "", ""); err != nil {
		t.Fatal(err)
	}
	if raw, err := os.ReadFile(filepath.Join(home, ".claude", "CLAUDE.md")); err != nil || len(raw) > 0 {
		t.Errorf("instructions = %q %v", raw, err)
	}
}
