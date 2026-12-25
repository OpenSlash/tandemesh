package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/OpenSlash/agent-bridge/acp"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// ProbeACP starts a launcher and asks it to initialize, the way a run
// would, without opening a session. Finding the command is not enough: a
// launcher that is present but cannot start (a script for a Node.js newer
// than the one installed, a broken install) fails every run.
//
// It returns nil when the agent answers, and also when it is still starting
// at the deadline: a first npx launch may download packages, and a slow
// start is not a broken one.
func ProbeACP(ctx context.Context, spec ACPBackendSpec, timeout time.Duration) (ProbeResult, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.Command(spec.Command, spec.Args...)
	cmd.Env = Environ(spec.Env...)
	cmd.Dir = os.TempDir()
	cmd.WaitDelay = 2 * time.Second
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return ProbeResult{}, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return ProbeResult{}, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return ProbeResult{}, fmt.Errorf("cannot start %s: %w", filepath.Base(spec.Command), err)
	}
	// No handlers: the agent's requests are refused while probing.
	client := acp.NewClient(stdin, stdout, acp.Handlers{})
	protocol, caps, err := acp.Initialize(ctx, client, "auto", clientInfo)
	if agentGone(err) {
		return ProbeResult{}, errors.New(startupFailure(cmd, waitExit(cmd, 2*time.Second), stderr.String()))
	}
	out := ProbeResult{}
	if err == nil {
		out.LoadSession = &caps.LoadSession
		// Agents name their models only when a session opens. One without a
		// message leaves nothing behind. Failing to open one is no reason to
		// call the agent broken: it may only need a sign-in.
		if _, opened, err := acp.NewSession(ctx, client, protocol, os.TempDir(), nil); err == nil {
			if models := modelsOf(opened); len(models.offered) > 0 {
				out.Models, out.DefaultModel = models.offered, models.current
			}
		}
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	if err == nil {
		return out, nil
	}
	if errors.Is(err, context.DeadlineExceeded) || strings.HasPrefix(err.Error(), "timeout waiting") {
		return ProbeResult{}, nil
	}
	return ProbeResult{}, fmt.Errorf("%s failed to initialize: %w", filepath.Base(spec.Command), err)
}

// ProbeResult is what a probe learns about an agent that answered.
type ProbeResult struct {
	// LoadSession is whether the agent can continue an earlier session, so
	// an interrupted run resumes; nil when it did not answer in time.
	LoadSession *bool
	// Models are those it offers, and DefaultModel the one it uses unless
	// told otherwise; empty when it did not say.
	Models       []domain.RuntimeModel
	DefaultModel string
}

// agentGone reports whether err means the agent's process ended. Writing to
// one that is already gone fails on the pipe, before its closed output shows.
func agentGone(err error) bool {
	var pipe *os.PathError
	return errors.Is(err, acp.ErrClosed) || errors.As(err, &pipe)
}

// waitExit waits for an agent that closed its output to exit.
func waitExit(cmd *exec.Cmd, grace time.Duration) error {
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return err
	case <-time.After(grace):
		_ = cmd.Process.Kill()
		return <-done
	}
}

// startupFailure explains an agent that exited before answering initialize.
// Agents often exit without a word, so it adds what can be checked here.
func startupFailure(cmd *exec.Cmd, waitErr error, stderr string) string {
	name := filepath.Base(cmd.Path)
	exit := "exit status 0"
	if waitErr != nil {
		exit = waitErr.Error()
	}
	msg := fmt.Sprintf("%s exited during startup (%s)", name, exit)
	if out := lastLines(stderr, 6, 600); out != "" {
		msg += ": " + out
	} else {
		msg += " without output"
	}
	if hint := nodeHint(cmd.Path, cmd.Env); hint != "" {
		msg += "; " + hint
	}
	return msg
}

func lastLines(text string, lines, limit int) string {
	parts := strings.Split(strings.TrimSpace(text), "\n")
	if len(parts) > lines {
		parts = parts[len(parts)-lines:]
	}
	out := strings.TrimSpace(strings.Join(parts, " | "))
	if len(out) > limit {
		out = "…" + out[len(out)-limit:]
	}
	return out
}

// nodeHint checks a Node.js launcher against the Node.js it would run on.
// An engines requirement the installed Node.js misses is the usual reason
// an npm-installed agent exits silently.
func nodeHint(command string, env []string) string {
	script, err := filepath.EvalSymlinks(command)
	if err != nil || !isNodeScript(script) {
		return ""
	}
	node, err := lookPathIn("node", env)
	if err != nil {
		return "it is a Node.js script and node is not on PATH"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	raw, _ := exec.CommandContext(ctx, node, "--version").Output()
	have := strings.TrimSpace(string(raw))
	need := nodeEngine(filepath.Dir(script))
	switch {
	case need == "":
		return ""
	case have == "":
		return fmt.Sprintf("it needs Node.js %s and %s does not report a version", need, node)
	case !satisfiesMinimum(have, need):
		return fmt.Sprintf("it needs Node.js %s but %s is %s", need, node, have)
	}
	return ""
}

func isNodeScript(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	line, _ := bufio.NewReader(f).ReadString('\n')
	return strings.HasPrefix(line, "#!") && strings.Contains(line, "node")
}

// lookPathIn resolves a command on the PATH the agent is started with.
func lookPathIn(name string, env []string) (string, error) {
	path := os.Getenv("PATH")
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			path = v
		}
	}
	for _, dir := range filepath.SplitList(path) {
		candidate := filepath.Join(dir, name)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return candidate, nil
		}
	}
	return "", exec.ErrNotFound
}

// nodeEngine finds engines.node in the package that holds the script.
func nodeEngine(dir string) string {
	for range 6 {
		raw, err := os.ReadFile(filepath.Join(dir, "package.json"))
		if err == nil {
			var pkg struct {
				Engines struct {
					Node string `json:"node"`
				} `json:"engines"`
			}
			if json.Unmarshal(raw, &pkg) == nil {
				return strings.TrimSpace(pkg.Engines.Node)
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return ""
}

// satisfiesMinimum checks a version against the ">=x.y.z" form npm
// packages use; any other form is assumed satisfied rather than guessed at.
func satisfiesMinimum(have, need string) bool {
	minimum, ok := strings.CutPrefix(strings.ReplaceAll(need, " ", ""), ">=")
	if !ok || strings.ContainsAny(minimum, "<|") {
		return true
	}
	h, n := versionParts(have), versionParts(minimum)
	for i := range 3 {
		if h[i] != n[i] {
			return h[i] > n[i]
		}
	}
	return true
}

func versionParts(v string) [3]int {
	var out [3]int
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	for i, part := range strings.SplitN(v, ".", 3) {
		digits := strings.TrimFunc(part, func(r rune) bool { return r < '0' || r > '9' })
		if end := strings.IndexFunc(digits, func(r rune) bool { return r < '0' || r > '9' }); end >= 0 {
			digits = digits[:end]
		}
		out[i], _ = strconv.Atoi(digits)
	}
	return out
}
