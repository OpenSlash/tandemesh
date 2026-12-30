package agent

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/scriptmodel"
)

// runtimeModels point an agent at the scripted model, in a home folder of its
// own. The agents that are missing here want their maker's login before they
// open a session, Cline and Droid even with a model of the user's own set up:
// for them CI checks that they start and introduce themselves.
var runtimeModels = map[string]func(r *realRuntime){
	"codex":  func(r *realRuntime) { r.model.Codex(r.t) },
	"claude": func(r *realRuntime) { r.model.Claude(r.t) },
	"gemini": func(r *realRuntime) {
		r.file(".gemini/settings.json", `{"security": {"auth": {"selectedType": "gemini-api-key"}}, "model": {"name": "gemini-2.5-pro"}}`)
		r.env("GEMINI_API_KEY", scriptmodel.Key, "GOOGLE_GEMINI_BASE_URL", r.model.URL, "GEMINI_CLI_TRUST_WORKSPACE", "true")
	},
	"qwen": func(r *realRuntime) {
		r.file(".qwen/settings.json", `{"security": {"auth": {"selectedType": "openai"}}, "model": {"name": "test-model"}}`)
		r.env("OPENAI_API_KEY", scriptmodel.Key, "OPENAI_BASE_URL", r.model.URL+"/v1", "OPENAI_MODEL", scriptmodel.Name)
	},
	"opencode": func(r *realRuntime) { r.env("OPENCODE_CONFIG_CONTENT", r.openCodeConfig()) },
	"kilo":     func(r *realRuntime) { r.env("KILO_CONFIG_CONTENT", r.openCodeConfig()) },
	"goose": func(r *realRuntime) {
		r.env("GOOSE_PROVIDER", "openai", "GOOSE_MODEL", scriptmodel.Name, "GOOSE_MODE", "auto", "GOOSE_DISABLE_KEYRING", "1",
			"OPENAI_HOST", r.model.URL, "OPENAI_API_KEY", scriptmodel.Key)
	},
	"kimi-code": func(r *realRuntime) {
		r.env("KIMI_MODEL_NAME", scriptmodel.Name, "KIMI_MODEL_API_KEY", scriptmodel.Key, "KIMI_MODEL_BASE_URL", r.model.URL+"/v1", "KIMI_MODEL_PROVIDER_TYPE", "openai")
	},
	"github-copilot-cli": func(r *realRuntime) {
		r.file(".copilot/providers.json", `{"providers": [{"name": "p", "type": "openai", "baseUrl": "`+r.model.URL+`/v1", "apiKey": "test-key"}],
			"models": [{"id": "test-model", "provider": "p", "maxPromptTokens": 100000, "maxOutputTokens": 8000}]}`)
		r.env("COPILOT_OFFLINE", "true")
		r.launcher.Args = append(r.launcher.Args, "--model", "p/test-model")
	},
	"grok-build": func(r *realRuntime) {
		r.file(".grok/config.toml", "[models]\ndefault = \"p\"\n[model.p]\nmodel = \"test-model\"\nname = \"p\"\nbase_url = \""+r.model.URL+"/v1\"\nenv_key = \"TEST_MODEL_KEY\"\napi_backend = \"chat_completions\"\ncontext_window = 100000\n")
		r.env("TEST_MODEL_KEY", scriptmodel.Key)
	},
	"deepseek": func(r *realRuntime) {
		r.env("DEEPSEEK_API_KEY", scriptmodel.Key, "DEEPSEEK_BASE_URL", r.model.URL+"/v1")
	},
	"codebuddy-code": func(r *realRuntime) {
		r.env("CODEBUDDY_API_KEY", scriptmodel.Key, "CODEBUDDY_BASE_URL", r.model.URL+"/v1", "CODEBUDDY_MODEL", scriptmodel.Name)
	},
	"mistral-vibe": func(r *realRuntime) {
		r.file(".vibe/config.toml", `active_model = "test-model"
enable_telemetry = false
enable_update_checks = false
[[providers]]
name = "p"
api_base = "`+r.model.URL+`/v1"
api_key_env_var = "TEST_MODEL_KEY"
api_style = "openai"
backend = "generic"
[[models]]
name = "test-model"
alias = "test-model"
provider = "p"
[tools.bash]
permission = "always"
`)
		r.env("TEST_MODEL_KEY", scriptmodel.Key)
	},
	"pi-acp": func(r *realRuntime) {
		r.file(".pi/agent/models.json", `{"providers": {"p": {"baseUrl": "`+r.model.URL+`/v1", "api": "openai-completions", "apiKey": "test-key", "models": [{"id": "test-model"}]}}}`)
		r.file(".pi/agent/settings.json", `{"defaultProvider": "p", "defaultModel": "test-model"}`)
		r.env("PI_OFFLINE", "1")
	},
	"minimax-code": func(r *realRuntime) {
		// Otherwise it has the model write programs that call its tools.
		r.file(".minimax/config.yaml", "beta:\n  ptc: false\n")
		r.env("MCODE_PROVIDER_API_KEY", scriptmodel.Key, "MCODE_DISABLE_TELEMETRY", "1")
		add := exec.CommandContext(r.t.Context(), "npx", "-y", "-p", "@minimax-ai/code", "mcode", "provider", "add", "--name", "p",
			"--base-url", r.model.URL+"/v1", "--api-format", "openai-completions", "--model", scriptmodel.Name,
			"--context-limit", "100000", "--output-limit", "8000", "--use")
		if out, err := add.CombinedOutput(); err != nil {
			r.t.Fatalf("mcode provider add: %v\n%s", err, out)
		}
	},
}

type realRuntime struct {
	t        *testing.T
	home     string
	model    *scriptmodel.Server
	launcher ACPBackendSpec
}

func (r *realRuntime) env(pairs ...string) {
	for pair := range slices.Chunk(pairs, 2) {
		r.t.Setenv(pair[0], pair[1])
	}
}

func (r *realRuntime) file(name, text string) {
	path := filepath.Join(r.home, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

func (r *realRuntime) openCodeConfig() string {
	return `{"model": "p/test-model", "small_model": "p/test-model", "autoupdate": false, "provider": {"p": {"npm": "@ai-sdk/openai-compatible", "name": "p",
		"options": {"baseURL": "` + r.model.URL + `/v1", "apiKey": "test-key"}, "models": {"test-model": {"name": "Test"}}}}}`
}

// installedRuntime is the agent that scripts/install-runtime installed.
func installedRuntime(t *testing.T) (string, ACPBackendSpec) {
	t.Helper()
	path := os.Getenv("TANDEMESH_TEST_RUNTIME")
	if path == "" {
		t.Skip("set TANDEMESH_TEST_RUNTIME to what scripts/install-runtime wrote")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var install ACPInstall
	if err := json.Unmarshal(raw, &install); err != nil {
		t.Fatal(err)
	}
	home := scriptmodel.Dir(t)
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, name := range []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME"} {
		t.Setenv(name, filepath.Join(home, name))
	}
	return install.ID, ACPBackendSpec{Command: install.Command, Args: install.Args}
}

// Every agent starts and speaks ACP, with the registry's arguments and with
// the catalog's, which start a copy the user installed.
func TestRuntimeStarts(t *testing.T) {
	id, launcher := installedRuntime(t)
	for name, args := range map[string][]string{"registry": launcher.Args, "catalog": DefaultACPBackends[id].Args} {
		t.Run(name, func(t *testing.T) {
			got, err := ProbeACP(t.Context(), ACPBackendSpec{Command: launcher.Command, Args: args}, time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			if got.LoadSession == nil {
				t.Fatal("no answer within a minute")
			}
			t.Logf("resumes: %v, models: %v", *got.LoadSession, got.Models)
		})
	}
}

// An agent whose model can be changed does a whole run.
func TestRuntimeWorks(t *testing.T) {
	id, launcher := installedRuntime(t)
	setup := runtimeModels[id]
	if setup == nil {
		t.Skipf("%s opens no session without its maker's login", id)
	}
	r := &realRuntime{t: t, home: os.Getenv("HOME"), model: scriptmodel.New(t, "echo made > made.txt"), launcher: launcher}
	setup(r)
	worksOverACP(t, id, r.launcher)
}
