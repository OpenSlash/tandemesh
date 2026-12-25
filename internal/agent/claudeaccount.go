package agent

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/OpenSlash/tandemesh/internal/sandbox"
)

// claudeCalls leave out the list of models, which Claude Code does without.
var claudeCalls = map[string]string{
	"/v1/messages":              http.MethodPost,
	"/v1/messages/count_tokens": http.MethodPost,
}

// claudeKept are the settings an isolated Claude Code shares with the user's.
// Others may hold secrets, or name programs and folders that are out of reach.
var claudeKept = []string{
	"model", "effortLevel", "alwaysThinkingEnabled", "language", "availableModels", "modelOverrides",
	"attribution", "includeCoAuthoredBy",
}

// claudeKeptEnv say which models to use and how: gateways have their own names.
var claudeKeptEnv = []string{
	"ANTHROPIC_MODEL", "ANTHROPIC_SMALL_FAST_MODEL", "ANTHROPIC_DEFAULT_OPUS_MODEL", "ANTHROPIC_DEFAULT_SONNET_MODEL",
	"ANTHROPIC_DEFAULT_HAIKU_MODEL", "ANTHROPIC_CUSTOM_MODEL_OPTION", "CLAUDE_CODE_SUBAGENT_MODEL",
	"CLAUDE_CODE_EFFORT_LEVEL", "CLAUDE_CODE_MAX_OUTPUT_TOKENS", "MAX_THINKING_TOKENS", "API_TIMEOUT_MS",
}

// claudeDir is where Claude Code keeps the user's settings.
func claudeDir() string {
	if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		return dir
	}
	home, _ := os.UserHomeDir() // without one nothing is found there
	return filepath.Join(home, ".claude")
}

// readJSON reads a file into out; one that is missing leaves it as it is.
func readJSON(path string, out any) error {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

// claudeAccount reads the user's Claude Code settings and key.
func claudeAccount(agentEnv map[string]string) (*account, error) {
	var all map[string]any
	var user struct {
		Env map[string]string `json:"env"`
	}
	dir := claudeDir()
	settings := filepath.Join(dir, "settings.json")
	if err := errors.Join(readJSON(settings, &all), readJSON(settings, &user)); err != nil {
		return nil, fmt.Errorf("read the Claude Code settings: %w", err)
	}
	// Claude Code puts its settings before its environment.
	getenv := func(name string) string {
		if value, ok := user.Env[name]; ok {
			return value
		}
		if value, ok := agentEnv[name]; ok {
			return value
		}
		return os.Getenv(name)
	}
	for _, name := range []string{"CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_FOUNDRY"} {
		if value := getenv(name); value != "" && value != "0" && !strings.EqualFold(value, "false") {
			return nil, fmt.Errorf("isolation cannot use Claude Code with %s; it takes an API key or a gateway", name)
		}
	}

	headers := http.Header{}
	for _, line := range strings.Split(getenv("ANTHROPIC_CUSTOM_HEADERS"), "\n") {
		if name, value, ok := strings.Cut(line, ":"); ok {
			headers.Set(strings.TrimSpace(name), strings.TrimSpace(value))
		}
	}
	key := getenv("ANTHROPIC_API_KEY")
	if key == "" {
		// Where Claude Code saves the key of a Console sign-in, other than on a Mac.
		saved := filepath.Join(filepath.Dir(dir), ".claude.json")
		if os.Getenv("CLAUDE_CONFIG_DIR") != "" {
			saved = filepath.Join(dir, ".claude.json")
		}
		var state struct {
			Key string `json:"primaryApiKey"`
		}
		if err := readJSON(saved, &state); err != nil {
			return nil, fmt.Errorf("read the Claude Code sign-in: %w", err)
		}
		key = state.Key
	}
	switch token := getenv("ANTHROPIC_AUTH_TOKEN"); {
	case token != "":
		headers.Set("Authorization", "Bearer "+token)
	case key != "":
		headers.Set("X-Api-Key", key)
	default:
		return nil, errors.New("isolation needs Claude Code to use an API key or a gateway, not a subscription: set ANTHROPIC_API_KEY or ANTHROPIC_AUTH_TOKEN in the env of its settings.json")
	}
	site, err := url.Parse(cmp.Or(getenv("ANTHROPIC_BASE_URL"), "https://api.anthropic.com"))
	if err != nil || site.Hostname() == "" || (site.Scheme != "https" && site.Scheme != "http") {
		return nil, errors.New("ANTHROPIC_BASE_URL of Claude Code is not a usable address")
	}

	out := &account{
		// Nothing asks before a tool runs: the walls are what holds it.
		config: map[string]any{"permissions": map[string]any{"defaultMode": "bypassPermissions"}},
		model:  &model{base: site, calls: claudeCalls, login: func(context.Context) (http.Header, error) { return headers, nil }},
		secrets: []string{
			"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_CUSTOM_HEADERS", "CLAUDE_CODE_OAUTH_TOKEN",
			"CLAUDE_CODE_EXECUTABLE", // the user's own is out of reach
		},
		marshal:  json.Marshal,
		settings: ".claude/settings.json", memory: ".claude/CLAUDE.md",
		skills: map[string]string{".claude/skills": filepath.Join(dir, "skills")},
		choose: func(a *account, model, reasoning string) {
			if model != "" {
				a.env = append(a.env, "ANTHROPIC_MODEL="+model)
			}
			a.env = append(a.env, reasoningEnv("claude", reasoning)...)
		},
	}
	for _, name := range claudeKept {
		if value, ok := all[name]; ok {
			out.config[name] = value
		}
	}
	for _, name := range claudeKeptEnv {
		if value := getenv(name); value != "" {
			out.env = append(out.env, name+"="+value)
		}
	}
	out.env = append(out.env,
		"ANTHROPIC_BASE_URL=http://"+relayHost,
		"ANTHROPIC_AUTH_TOKEN=added-outside", // it will not start without one
		"IS_SANDBOX=1", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1",
	)
	if runtime.GOOS == "windows" {
		shell, err := sandbox.Shell("")
		if err != nil {
			return nil, err
		}
		out.env = append(out.env, "CLAUDE_CODE_GIT_BASH_PATH="+filepath.Join(filepath.Dir(shell[0]), "bash.exe"))
	}
	out.instructions, _ = os.ReadFile(filepath.Join(dir, "CLAUDE.md")) // most have none
	return out, nil
}
