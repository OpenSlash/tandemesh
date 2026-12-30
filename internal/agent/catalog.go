package agent

// Runtime describes an agent CLI that an execution host can provide.
type Runtime struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Install string `json:"install"`
	Docs    string `json:"docs"`
	Command string `json:"command,omitempty"`
	ACP     bool   `json:"acp"`
	// RegistryID is the ACP Registry agent that provides this backend's
	// launcher, when the registry has one.
	RegistryID string `json:"registryId,omitempty"`
	// NeedsCLI marks an adapter that starts the agent's own CLI, which the
	// registry does not install with it.
	NeedsCLI bool `json:"-"`
}

type ACPBackendSpec struct {
	Command string
	Args    []string
	Env     []string
}

// DefaultACPBackends maps agent backends to their ACP launcher.
var DefaultACPBackends = map[string]ACPBackendSpec{
	"claude":   {Command: "claude-agent-acp"},
	"codex":    {Command: "codex-acp"},
	"deepseek": {Command: "dsh", Args: []string{"acp"}},
	"gemini":   {Command: "gemini", Args: []string{"--experimental-acp"}},
	"cursor":   {Command: "cursor-agent", Args: []string{"acp"}},
	"qwen":     {Command: "qwen", Args: []string{"--acp", "--experimental-skills"}},
	"opencode": {Command: "opencode", Args: []string{"acp"}},
	"goose":    {Command: "goose", Args: []string{"acp"}},
	// Launch arguments follow each agent's ACP Registry entry.
	"github-copilot-cli": {Command: "copilot", Args: []string{"--acp"}},
	"kimi-code":          {Command: "kimi", Args: []string{"acp"}},
	"qoder":              {Command: "qodercli", Args: []string{"--acp"}},
	"codebuddy-code":     {Command: "codebuddy", Args: []string{"--acp"}},
	"cline":              {Command: "cline", Args: []string{"--acp"}},
	"auggie":             {Command: "auggie", Args: []string{"--acp"}},
	"kilo":               {Command: "kilo", Args: []string{"acp"}},
	"factory-droid":      {Command: "droid", Args: []string{"exec", "--output-format", "acp-daemon"}},
	"grok-build":         {Command: "grok", Args: []string{"agent", "stdio"}},
	"kiro":               {Command: "kiro-cli", Args: []string{"acp"}},
	"devin":              {Command: "devin", Args: []string{"acp"}},
	"antigravity-acp":    {Command: "agy", Args: []string{"acp", "--process-per-session"}},
	"junie":              {Command: "junie", Args: []string{"--acp=true"}},
	"mistral-vibe":       {Command: "vibe-acp"},
	"amp-acp":            {Command: "amp-acp"},
	"pi-acp":             {Command: "pi-acp"},
	"minimax-code":       {Command: "mcode", Args: []string{"acp"}},
}

// RuntimeCatalog lists the agent CLIs Tandemesh knows how to detect. The
// ACP Registry can install most of them with one click; the catalog adds
// detection of a CLI installed by hand and the command that installs the
// CLI itself, which signing in usually needs. Backends added after the
// first eight use their registry id, so agents set up from the registry
// keep working.
var RuntimeCatalog = []Runtime{
	{
		ID: "claude", Name: "Claude Code",
		Install: "npm install -g @anthropic-ai/claude-code",
		Docs:    "https://docs.anthropic.com/en/docs/claude-code", ACP: true, RegistryID: "claude-acp",
	},
	{
		ID: "codex", Name: "Codex CLI",
		Install: "npm install -g @openai/codex",
		Docs:    "https://github.com/openai/codex", ACP: true, RegistryID: "codex-acp",
	},
	{
		ID: "deepseek", Name: "DSH (DeepSeek Harness)",
		Command: "dsh", Install: "npm install -g @deepseek-ai/dsh@latest",
		Docs: "https://github.com/deepseek-ai/deepseek-harness", ACP: true,
	},
	{
		ID: "gemini", Name: "Gemini CLI",
		Install: "npm install -g @google/gemini-cli",
		Docs:    "https://github.com/google-gemini/gemini-cli", ACP: true, RegistryID: "gemini",
	},
	{
		ID: "cursor", Name: "Cursor Agent",
		Command: "cursor-agent", Install: "curl https://cursor.com/install -fsS | bash",
		Docs: "https://cursor.com/docs/cli/acp", ACP: true, RegistryID: "cursor",
	},
	{
		ID: "qwen", Name: "Qwen Code",
		Install: "npm install -g @qwen-code/qwen-code",
		Docs:    "https://github.com/QwenLM/qwen-code", ACP: true, RegistryID: "qwen-code",
	},
	{
		ID: "opencode", Name: "OpenCode",
		Install: "npm install -g opencode-ai",
		Docs:    "https://opencode.ai/docs/", ACP: true, RegistryID: "opencode",
	},
	{
		ID: "goose", Name: "Goose",
		Install: "brew install block-goose-cli",
		Docs:    "https://block.github.io/goose/", ACP: true, RegistryID: "goose",
	},
	{
		ID: "github-copilot-cli", Name: "GitHub Copilot CLI",
		Command: "copilot", Install: "npm install -g @github/copilot",
		Docs: "https://github.com/github/copilot-cli", ACP: true, RegistryID: "github-copilot-cli",
	},
	{
		ID: "kimi-code", Name: "Kimi Code",
		Command: "kimi", Install: "npm install -g @moonshot-ai/kimi-code",
		Docs: "https://moonshotai.github.io/kimi-code/", ACP: true, RegistryID: "kimi-code",
	},
	{
		ID: "qoder", Name: "Qoder CLI",
		Command: "qodercli", Install: "npm install -g @qoder-ai/qodercli",
		Docs: "https://qoder.com", ACP: true, RegistryID: "qoder",
	},
	{
		ID: "codebuddy-code", Name: "CodeBuddy Code",
		Command: "codebuddy", Install: "npm install -g @tencent-ai/codebuddy-code",
		Docs: "https://www.codebuddy.cn/cli/", ACP: true, RegistryID: "codebuddy-code",
	},
	{
		ID: "cline", Name: "Cline",
		Command: "cline", Install: "npm install -g cline",
		Docs: "https://cline.bot/cli", ACP: true, RegistryID: "cline",
	},
	{
		ID: "auggie", Name: "Auggie CLI",
		Command: "auggie", Install: "npm install -g @augmentcode/auggie",
		Docs: "https://github.com/augmentcode/auggie", ACP: true, RegistryID: "auggie",
	},
	{
		ID: "kilo", Name: "Kilo",
		Command: "kilo", Install: "npm install -g @kilocode/cli",
		Docs: "https://kilo.ai/", ACP: true, RegistryID: "kilo",
	},
	{
		ID: "factory-droid", Name: "Factory Droid",
		Command: "droid", Install: "npm install -g droid",
		Docs: "https://factory.ai/product/cli", ACP: true, RegistryID: "factory-droid",
	},
	{
		ID: "grok-build", Name: "Grok Build",
		Command: "grok", Install: "npm install -g @xai-official/grok",
		Docs: "https://x.ai/cli", ACP: true, RegistryID: "grok-build",
	},
	{
		// Distributed as binaries only; the registry installs them.
		ID: "kiro", Name: "Kiro CLI", Command: "kiro-cli",
		Docs: "https://kiro.dev/docs/cli/acp/", ACP: true, RegistryID: "kiro",
	},
	{
		ID: "devin", Name: "Devin CLI", Command: "devin",
		Docs: "https://docs.devin.ai/cli", ACP: true, RegistryID: "devin",
	},
	{
		ID: "antigravity-acp", Name: "Google Antigravity",
		Command: "agy", Install: "curl -fsSL https://antigravity.google/cli/install.sh | bash",
		Docs: "https://antigravity.google/docs/cli", ACP: true, RegistryID: "antigravity-acp",
	},
	{
		ID: "junie", Name: "Junie",
		Command: "junie", Install: "curl -fsSL https://junie.jetbrains.com/install.sh | bash",
		Docs: "https://junie.jetbrains.com/docs/junie-cli.html", ACP: true, RegistryID: "junie",
	},
	{
		ID: "mistral-vibe", Name: "Mistral Vibe",
		Command: "vibe", Install: "uv tool install --python 3.14 mistral-vibe",
		Docs: "https://github.com/mistralai/mistral-vibe", ACP: true, RegistryID: "mistral-vibe",
	},
	{
		ID: "amp-acp", Name: "Amp",
		Command: "amp", Install: "npm install -g @ampcode/cli",
		Docs: "https://ampcode.com/manual", ACP: true, RegistryID: "amp-acp", NeedsCLI: true,
	},
	{
		ID: "pi-acp", Name: "Pi",
		Command: "pi", Install: "npm install -g @earendil-works/pi-coding-agent",
		Docs: "https://pi.dev", ACP: true, RegistryID: "pi-acp", NeedsCLI: true,
	},
	{
		ID: "minimax-code", Name: "MiniMax Code",
		Command: "mcode", Install: "npm install -g @minimax-ai/code",
		Docs: "https://code.minimax.io", ACP: true, RegistryID: "minimax-code",
	},
}

// RegistryAliases maps ACP Registry agent ids to catalog backend ids, so an
// agent installed from the registry serves the backend users already know.
var RegistryAliases = func() map[string]string {
	out := map[string]string{}
	for _, runtime := range RuntimeCatalog {
		if runtime.RegistryID != "" {
			out[runtime.RegistryID] = runtime.ID
		}
	}
	return out
}()
