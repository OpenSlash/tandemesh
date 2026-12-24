package agent

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// CLISignedIn asks an agent's CLI whether it is signed in. It returns nil
// when that cannot be told: most CLIs have no such command, and a wrong "no"
// would send someone to fix what works. The answer never says the account.
func CLISignedIn(ctx context.Context, id, path string) *bool {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	run := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, path, args...)
		cmd.Env = Environ()
		cmd.WaitDelay = time.Second
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	switch id {
	case "claude":
		// Exits non-zero when signed out, still with the JSON.
		out, _ := run("auth", "status")
		return claudeSignedIn(out)
	case "codex":
		out, err := run("login", "status")
		var exit *exec.ExitError
		if err != nil && !errors.As(err, &exit) {
			return nil
		}
		return codexSignedIn(out, err == nil, codexConfig())
	}
	return nil
}

func claudeSignedIn(out string) *bool {
	start := strings.Index(out, "{")
	if start < 0 {
		return nil
	}
	var status struct {
		LoggedIn *bool `json:"loggedIn"`
	}
	if json.NewDecoder(strings.NewReader(out[start:])).Decode(&status) != nil {
		return nil
	}
	return status.LoggedIn
}

var codexProvider = regexp.MustCompile(`(?m)^\s*model_provider\s*=`)

func codexSignedIn(out string, ok bool, config string) *bool {
	signedIn := true
	if ok {
		return &signedIn
	}
	// A provider of its own brings its own key, which login does not know.
	if !strings.Contains(out, "Not logged in") || codexProvider.MatchString(config) {
		return nil
	}
	signedIn = false
	return &signedIn
}

func codexDir() string {
	if home := os.Getenv("CODEX_HOME"); home != "" {
		return home
	}
	user, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(user, ".codex")
}

func codexConfig() string {
	dir := codexDir()
	if dir == "" {
		return ""
	}
	// Without a config there is no provider of its own either.
	raw, _ := os.ReadFile(filepath.Join(dir, "config.toml"))
	return string(raw)
}
