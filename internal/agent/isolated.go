package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/OpenSlash/tandemesh/internal/sandbox"
)

// Isolation runs an agent inside the sandbox.
type Isolation struct {
	Tool     *sandbox.Tool
	Rules    sandbox.Rules // the run's folders and sites; the agent's own are added
	Settings string        // where the rules are written, out of the agent's reach
	Home     string        // the agent's home folder
	Tmp      string
	// Copy names the copy of the work the agent runs in; a kept process does
	// not outlive it.
	Copy string
}

// print is what a kept process was started with.
func (i *Isolation) print() string {
	if i == nil {
		return ""
	}
	return fmt.Sprintf("%s %s %q", i.Home, i.Copy, i.Rules)
}

// modelKeyEnv carries the model's key to an isolated Codex.
const modelKeyEnv = "ISOLATED_MODEL_KEY"

// CanIsolate says why a backend cannot run isolated here, or nil. Each agent
// needs its own way in: where its settings and its key are, and how to turn
// off a sandbox of its own, which cannot run inside another.
func CanIsolate(id string, spec ACPBackendSpec) error {
	if id != "codex" {
		return errors.New("only Codex can run isolated so far")
	}
	if err := sandbox.Supported(); err != nil {
		return err
	}
	if _, _, err := adapterFiles(spec.Command); err != nil {
		return err
	}
	_, err := codexAccount(nil)
	return err
}

// command returns how to start the backend inside the walls.
func (i *Isolation) command(backend, command string, args []string, spec Spec) (argv, env []string, err error) {
	if !strings.EqualFold(backend, "codex") {
		return nil, nil, errors.New("only Codex can run isolated so far")
	}
	script, modules, err := adapterFiles(command)
	if err != nil {
		return nil, nil, err
	}
	node, err := sandbox.Node()
	if err != nil {
		return nil, nil, err
	}
	account, err := codexAccount(spec.Env)
	if err != nil {
		return nil, nil, err
	}
	codexHome := filepath.Join(i.Home, ".codex")
	if err := account.write(codexHome, spec.Model, spec.Reasoning); err != nil {
		return nil, nil, fmt.Errorf("write the isolated Codex settings: %w", err)
	}

	rules := i.Rules
	rules.Read = append(slices.Clone(rules.Read), modules, filepath.Dir(filepath.Dir(node)))
	rules.Domains = append(slices.Clone(rules.Domains), account.site)
	env = sandbox.Environ()
	for key, value := range spec.Env {
		env = append(env, key+"="+value)
	}
	env = append(env, account.env...)
	// Set inside the walls: the sandbox itself keeps the user's home.
	inner := []string{"/usr/bin/env", "HOME=" + i.Home, "TMPDIR=" + i.Tmp, "CODEX_HOME=" + codexHome,
		// The system's certificate service is out of reach inside.
		"CODEX_CA_CERTIFICATE=/etc/ssl/cert.pem",
		// Codex's own sandbox cannot start inside this one.
		"INITIAL_AGENT_MODE=agent-full-access",
		"NO_BROWSER=1", node, script}
	argv, err = i.Tool.Wrap(rules, i.Settings, append(inner, args...))
	return argv, env, err
}

// adapterFiles finds an npm-installed launcher's script and the
// node_modules folder with everything it needs.
func adapterFiles(command string) (script, modules string, err error) {
	path, err := exec.LookPath(command)
	if err == nil {
		path, err = filepath.EvalSymlinks(path)
	}
	if err != nil {
		return "", "", err
	}
	before, _, ok := strings.Cut(path, "/node_modules/")
	if !ok || !strings.HasSuffix(path, ".js") {
		return "", "", errors.New("isolation needs the Codex adapter installed from the agent registry or npm")
	}
	return path, before + "/node_modules", nil
}

// account is how Codex reaches its model.
type account struct {
	config map[string]any
	site   string
	env    []string
}

// codexAccount reads the user's Codex settings and takes only the model and
// its provider: not their MCP servers, hooks or plugins.
func codexAccount(agentEnv map[string]string) (*account, error) {
	getenv := func(name string) string {
		if value, ok := agentEnv[name]; ok {
			return value
		}
		return os.Getenv(name)
	}
	var user struct {
		Model     string                    `toml:"model"`
		Reasoning string                    `toml:"model_reasoning_effort"`
		Provider  string                    `toml:"model_provider"`
		Providers map[string]map[string]any `toml:"model_providers"`
	}
	if _, err := toml.Decode(codexConfig(), &user); err != nil {
		return nil, fmt.Errorf("read the Codex settings: %w", err)
	}
	provider := map[string]any{"name": "OpenAI", "base_url": "https://api.openai.com/v1", "wire_api": "responses", "requires_openai_auth": true}
	if user.Provider != "" && user.Provider != "openai" {
		provider = user.Providers[user.Provider]
		if provider == nil {
			return nil, fmt.Errorf("isolation cannot use the Codex provider %q: its settings are not in config.toml", user.Provider)
		}
	}
	text := func(name string) string { value, _ := provider[name].(string); return value }

	key := text("experimental_bearer_token")
	if name := text("env_key"); key == "" && name != "" {
		key = getenv(name)
	}
	if login, _ := provider["requires_openai_auth"].(bool); key == "" && login {
		if key = getenv("OPENAI_API_KEY"); key == "" {
			key = codexAPIKey()
		}
	}
	if key == "" {
		return nil, errors.New("isolation needs Codex set up with an API key; signing in with a ChatGPT account does not work in it yet")
	}
	base, err := url.Parse(text("base_url"))
	if err != nil || base.Hostname() == "" {
		return nil, errors.New("the Codex provider has no usable base_url")
	}
	if ip := net.ParseIP(base.Hostname()); base.Hostname() == "localhost" || (ip != nil && ip.IsLoopback()) {
		return nil, errors.New("the model runs on this computer, which isolated runs cannot reach")
	}
	port := base.Port()
	if port == "" {
		port = map[string]string{"http": "80"}[base.Scheme]
		if port == "" {
			port = "443"
		}
	}

	out := &account{site: base.Hostname() + ":" + port, env: []string{modelKeyEnv + "=" + key}}
	kept := map[string]any{"env_key": modelKeyEnv}
	for _, name := range []string{"name", "base_url", "wire_api", "query_params", "http_headers", "env_http_headers"} {
		if value, ok := provider[name]; ok {
			kept[name] = value
		}
	}
	if headers, ok := provider["env_http_headers"].(map[string]any); ok {
		for _, name := range headers {
			if name, ok := name.(string); ok && getenv(name) != "" {
				out.env = append(out.env, name+"="+getenv(name))
			}
		}
	}
	out.config = map[string]any{"model_provider": "isolated", "model_providers": map[string]any{"isolated": kept}}
	if user.Model != "" {
		out.config["model"] = user.Model
	}
	if user.Reasoning != "" {
		out.config["model_reasoning_effort"] = user.Reasoning
	}
	return out, nil
}

func (a *account) write(codexHome, model, reasoning string) error {
	if model != "" {
		a.config["model"] = model
	}
	if reasoning != "" {
		a.config["model_reasoning_effort"] = reasoning
	}
	raw, err := toml.Marshal(a.config)
	if err != nil {
		return err
	}
	return sandbox.WriteInside(filepath.Dir(codexHome), ".codex/config.toml", raw)
}

// codexAPIKey returns the key `codex login --with-api-key` saved.
func codexAPIKey() string {
	raw, err := os.ReadFile(filepath.Join(codexDir(), "auth.json"))
	if err != nil {
		return ""
	}
	var auth struct {
		Key string `json:"OPENAI_API_KEY"`
	}
	_ = json.Unmarshal(raw, &auth) // unreadable counts as no key
	return auth.Key
}
