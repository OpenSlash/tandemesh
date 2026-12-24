package agent

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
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
	// Guest: someone else's run, which gets none of the user's own
	// instructions, skills or subscription.
	Guest bool
}

// print is what a kept process was started with.
func (i *Isolation) print() string {
	if i == nil {
		return ""
	}
	return fmt.Sprintf("%s %s %+v", i.Home, i.Copy, i.Rules)
}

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
	_, err := codexAccount(nil, nil)
	return err
}

// CanIsolateGuest says why Codex cannot run for a guest here, or nil, where it
// can run isolated at all.
func CanIsolateGuest() error {
	account, err := codexAccount(nil, nil)
	if err != nil {
		return err
	}
	return account.forGuest()
}

// Command returns how to start the backend inside the walls. stop ends what
// serves it from outside, once the backend has ended.
func (i *Isolation) Command(backend, command string, args []string, spec Spec) (argv, env []string, stop func(), err error) {
	fail := func(err error) ([]string, []string, func(), error) { return nil, nil, nil, err }
	if !strings.EqualFold(backend, "codex") {
		return fail(errors.New("only Codex can run isolated so far"))
	}
	script, modules, err := adapterFiles(command)
	if err != nil {
		return fail(err)
	}
	node, err := sandbox.Node()
	if err != nil {
		return fail(err)
	}
	// The Codex that comes with the adapter: the user may have no other.
	account, err := codexAccount(spec.Env, renewCodexLogin(node, filepath.Join(modules, "@openai", "codex", "bin", "codex.js")))
	if err != nil {
		return fail(err)
	}
	if i.Guest {
		if err := account.forGuest(); err != nil {
			return fail(err)
		}
	}
	if err := account.write(i.Home, spec.Model, spec.Reasoning); err != nil {
		return fail(fmt.Errorf("write the isolated Codex settings: %w", err))
	}
	skills, err := lendSkills(i.Home, !i.Guest)
	if err != nil {
		return fail(fmt.Errorf("lend the user's skills: %w", err))
	}

	rules := i.Rules
	// On Windows node.exe is in the folder itself.
	nodeDir := filepath.Dir(node)
	if runtime.GOOS != "windows" {
		nodeDir = filepath.Dir(nodeDir)
	}
	rules.Read = append(append(slices.Clone(rules.Read), modules, nodeDir), skills...)
	env = sandbox.Environ()
	// Set inside the walls: the sandbox itself keeps the user's home.
	rules.Env = []string{"HOME=" + i.Home, "TMPDIR=" + i.Tmp, "CODEX_HOME=" + filepath.Join(i.Home, ".codex")}
	for key, value := range spec.Env {
		if !slices.Contains(account.secrets, key) {
			env = append(env, key+"="+value)
			if runtime.GOOS == "windows" {
				// The sandbox passes none of its own on there.
				rules.Env = append(rules.Env, key+"="+value)
			}
		}
	}
	socket, hangUp, err := account.model.relay()
	if err != nil {
		return fail(fmt.Errorf("open the way to the model: %w", err))
	}
	rules.RelayHost, rules.RelaySocket = relayHost, socket
	if runtime.GOOS == "darwin" {
		// The system's certificate service is out of reach inside.
		rules.Env = append(rules.Env, "CODEX_CA_CERTIFICATE=/etc/ssl/cert.pem")
	}
	// Codex's own sandbox cannot start inside this one.
	rules.Env = append(rules.Env, "INITIAL_AGENT_MODE=agent-full-access", "NO_BROWSER=1")
	rules.Input = true
	argv, clean, err := i.Tool.Wrap(rules, i.Settings, append([]string{node, script}, args...))
	if err != nil {
		hangUp()
		return fail(err)
	}
	return argv, env, func() { hangUp(); clean() }, nil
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
	if shim, readErr := os.ReadFile(path); runtime.GOOS == "windows" && readErr == nil {
		// npm puts a batch file there, which names the script.
		if found := shimScript.FindSubmatch(shim); found != nil {
			path = filepath.Join(filepath.Dir(path), string(found[1]))
		}
	}
	path = filepath.ToSlash(path)
	before, _, ok := strings.Cut(path, "/node_modules/")
	if !ok || !strings.HasSuffix(path, ".js") {
		return "", "", errors.New("isolation needs the Codex adapter installed from the agent registry or npm")
	}
	return filepath.FromSlash(path), filepath.FromSlash(before + "/node_modules"), nil
}

var shimScript = regexp.MustCompile(`%dp0%\\([^"]+\.js)"`)

// account is the user's Codex, as an isolated one gets it.
type account struct {
	config map[string]any
	model  *model
	// secrets name the environment variables that sign in; they stay out.
	secrets []string
	// instructions are the user's own for every project.
	instructions []byte
	// personal: signed in with a ChatGPT account, which is for one person.
	personal bool
}

// forGuest takes out what is the user's own.
func (a *account) forGuest() error {
	if a.personal {
		return errors.New("Codex is signed in with a ChatGPT account there, which guests may not use; set it up with an API key")
	}
	a.instructions = nil
	delete(a.config, "developer_instructions")
	return nil
}

// kept are the settings an isolated Codex shares with the user's. Others may
// hold secrets, or name programs and folders that are out of reach.
var kept = []string{
	"model", "model_reasoning_effort", "model_reasoning_summary", "model_verbosity",
	"model_context_window", "model_auto_compact_token_limit", "model_supports_reasoning_summaries",
	"review_model", "service_tier", "personality", "developer_instructions", "web_search", "features",
	"tool_output_token_limit", "project_doc_max_bytes", "project_doc_fallback_filenames",
}

// codexAccount reads the user's Codex settings and login, whichever way they
// signed in. renew renews a ChatGPT login.
func codexAccount(agentEnv map[string]string, renew func(context.Context) error) (*account, error) {
	getenv := func(name string) string {
		if value, ok := agentEnv[name]; ok {
			return value
		}
		return os.Getenv(name)
	}
	var all map[string]any
	var user struct {
		Provider  string `toml:"model_provider"`
		BaseURL   string `toml:"openai_base_url"`
		Providers map[string]struct {
			Name       string            `toml:"name"`
			BaseURL    string            `toml:"base_url"`
			WireAPI    string            `toml:"wire_api"`
			Token      string            `toml:"experimental_bearer_token"`
			EnvKey     string            `toml:"env_key"`
			Login      bool              `toml:"requires_openai_auth"`
			Query      map[string]string `toml:"query_params"`
			Headers    map[string]string `toml:"http_headers"`
			EnvHeaders map[string]string `toml:"env_http_headers"`
		} `toml:"model_providers"`
	}
	text := codexConfig()
	if _, err := toml.Decode(text, &user); err != nil {
		return nil, fmt.Errorf("read the Codex settings: %w", err)
	}
	if _, err := toml.Decode(text, &all); err != nil {
		return nil, fmt.Errorf("read the Codex settings: %w", err)
	}
	provider, known := user.Providers[user.Provider]
	openai := user.Provider == "" || user.Provider == "openai"
	if openai {
		provider.Name, provider.BaseURL, provider.WireAPI, provider.Login = "OpenAI", user.BaseURL, "responses", true
	} else if !known {
		return nil, fmt.Errorf("isolation cannot use the Codex provider %q: its settings are not in config.toml", user.Provider)
	}

	out := &account{config: map[string]any{}, secrets: []string{"OPENAI_API_KEY", "CODEX_API_KEY", "CODEX_ACCESS_TOKEN"}}
	headers := http.Header{}
	for name, value := range provider.Headers {
		headers.Set(name, value)
	}
	for name, variable := range provider.EnvHeaders {
		out.secrets = append(out.secrets, variable)
		if value := getenv(variable); value != "" {
			headers.Set(name, value)
		}
	}
	key := provider.Token
	if provider.EnvKey != "" {
		out.secrets = append(out.secrets, provider.EnvKey)
		if key == "" {
			if key = getenv(provider.EnvKey); key == "" {
				return nil, fmt.Errorf("the Codex provider needs %s, which is not set for agentd", provider.EnvKey)
			}
		}
	}
	base := provider.BaseURL
	login := func(context.Context) (http.Header, error) { return headers, nil }
	if key == "" && provider.Login {
		auth := readCodexAuth()
		chatgpt := auth.Tokens.Access != "" && (auth.Key == "" || auth.Mode == "chatgpt")
		switch key = getenv("OPENAI_API_KEY"); {
		case chatgpt:
			key, out.personal = "", true
			if base == "" {
				base = "https://chatgpt.com/backend-api/codex"
			}
			session := &chatgptLogin{renew: renew}
			login = func(ctx context.Context) (http.Header, error) {
				signed, err := session.headers(ctx)
				for name, values := range headers {
					if err == nil {
						signed[name] = values
					}
				}
				return signed, err
			}
		case auth.Key != "":
			key = auth.Key
		case key == "":
			return nil, errors.New("sign in to Codex on this machine first: run codex login")
		}
	}
	if base == "" && openai {
		base = "https://api.openai.com/v1"
	}
	if key != "" {
		headers.Set("Authorization", "Bearer "+key)
	}
	site, err := url.Parse(base)
	if err != nil || site.Hostname() == "" || (site.Scheme != "https" && site.Scheme != "http") {
		return nil, errors.New("the Codex provider has no usable base_url")
	}
	out.model = &model{base: site, query: provider.Query, login: login}

	for _, name := range kept {
		if value, ok := all[name]; ok {
			out.config[name] = value
		}
	}
	inner := map[string]any{"name": provider.Name, "base_url": "http://" + relayHost}
	if provider.WireAPI != "" {
		inner["wire_api"] = provider.WireAPI
	}
	out.instructions, _ = os.ReadFile(filepath.Join(codexDir(), "AGENTS.md")) // most have none
	out.config["model_provider"] = "isolated"
	out.config["model_providers"] = map[string]any{"isolated": inner}
	return out, nil
}

// write puts the settings and the user's own instructions in home.
func (a *account) write(home, model, reasoning string) error {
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
	if err := sandbox.WriteInside(home, ".codex/config.toml", raw); err != nil {
		return err
	}
	// Written even when the user has none: the agent may have left its own.
	return sandbox.WriteInside(home, ".codex/AGENTS.md", a.instructions)
}

// lendSkills links the user's Codex skills into home and returns the folders
// they are in, for the agent to read. Without lend it only takes back those
// an earlier run had.
func lendSkills(home string, lend bool) ([]string, error) {
	user, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	if user, err = filepath.EvalSymlinks(user); err != nil {
		return nil, err
	}
	var folders []string
	for inside, dir := range map[string]string{
		".codex/skills":  filepath.Join(codexDir(), "skills"),
		".agents/skills": filepath.Join(user, ".agents", "skills"),
	} {
		found, _ := filepath.Glob(filepath.Join(dir, "*", "SKILL.md")) // the pattern is valid
		if !lend {
			found = nil
		}
		links := map[string]string{}
		for _, file := range found {
			folder, err := filepath.EvalSymlinks(filepath.Dir(file))
			// A folder the home is in would open all of it.
			rel, relErr := filepath.Rel(folder, user)
			if err != nil || relErr == nil && filepath.IsLocal(rel) {
				continue
			}
			links[filepath.Base(filepath.Dir(file))] = folder
			if runtime.GOOS == "windows" {
				continue // copied
			}
			folders = append(folders, folder)
		}
		if err := sandbox.LinkInside(home, inside, links); err != nil {
			return nil, err
		}
	}
	return folders, nil
}
