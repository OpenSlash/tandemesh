package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/OpenSlash/agent-bridge/acp"

	"github.com/OpenSlash/tandemesh/internal/brand"
	"github.com/OpenSlash/tandemesh/internal/domain"
)

// Codex decides by itself which commands to run: its sandbox lets most of
// them through, and a model of its own reviews the rest. None of that reaches
// the agent's approval policy. So a run with a policy gives Codex a hook that
// it calls before every tool: a small program that passes the call to agentd
// and waits for the answer.

// CodeApprovals fails a run whose approval policy cannot be enforced.
const CodeApprovals = "E_APPROVALS"

// codexHookTimeout, in seconds, outlasts any approval: Codex goes on without
// an answer when a hook runs out of time.
const codexHookTimeout = 2 * int64(domain.ApprovalTTL/time.Second)

// asksThroughHook: isolated agents have no approvals.
func asksThroughHook(spec Spec) bool {
	return spec.Backend == "codex" && spec.Isolation == nil && spec.Approve != nil && len(spec.AskTools) > 0
}

// approver decides on one tool call. reason tells the agent why not.
type approver func(ctx context.Context, tool string, input json.RawMessage) (allow bool, reason string)

// codexGate is where the hooks of one Codex process ask.
type codexGate struct {
	address string
	command string // the hook, as Codex runs it
	stop    func()
	// ask is the current run's; a kept process serves several, one by one.
	ask atomic.Pointer[approver]
}

func openCodexGate(hook []string) (*codexGate, error) {
	if len(hook) == 0 {
		return nil, errors.New("no approval hook is set up")
	}
	ln, address, gone, err := listenPrivately()
	if err != nil {
		return nil, err
	}
	g := &codexGate{address: address, command: hookCommand(runtime.GOOS, append(slices.Clone(hook), address))}
	srv := &http.Server{Handler: g, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(ln) }() // ends with an error when closed
	g.stop = func() {
		_ = srv.Close()
		gone()
	}
	return g, nil
}

// hookCommand writes argv for the shell Codex runs hooks with: the user's, and
// PowerShell on Windows. Codex takes a hook that broke as leave to go on,
// except for exit code 2 with a reason.
func hookCommand(goos string, argv []string) string {
	escaped, call, otherwise := `'\''`, "", " || { echo '"+hookBroke+"' >&2; exit 2; }"
	if goos == "windows" {
		// The exit code stays empty when the program is not there.
		escaped, call, otherwise = "''", "& ", "; if ($LASTEXITCODE -ne 0) { [Console]::Error.WriteLine('"+hookBroke+"'); exit 2 }"
	}
	quoted := make([]string, len(argv))
	for i, arg := range argv {
		quoted[i] = "'" + strings.ReplaceAll(arg, "'", escaped) + "'"
	}
	return call + strings.Join(quoted, " ") + otherwise
}

const hookBroke = "The approval hook did not run."

type hookCall struct {
	Tool  string          `json:"tool_name"`
	Input json.RawMessage `json:"tool_input"`
}

type hookAnswer struct {
	Allow  bool   `json:"allow"`
	Reason string `json:"reason"`
}

func (g *codexGate) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var call hookCall
	if err := json.NewDecoder(r.Body).Decode(&call); err != nil || call.Tool == "" {
		http.Error(w, "not a tool call", http.StatusBadRequest)
		return
	}
	answer := hookAnswer{Reason: "No run is waiting for this call."}
	if ask := g.ask.Load(); ask != nil {
		answer.Allow, answer.Reason = (*ask)(r.Context(), call.Tool, call.Input)
	}
	_ = json.NewEncoder(w).Encode(answer) // a hook that left needs none
}

// AskFromHook is the hook's side: it reads the call Codex describes on stdin,
// asks agentd at address, and writes the answer for Codex. Whatever goes
// wrong is a no. It writes nothing for a yes, which leaves Codex to its own
// rules.
func AskFromHook(address string, stdin io.Reader, stdout io.Writer) error {
	answer, err := askGate(address, stdin)
	if err != nil {
		answer = hookAnswer{Reason: "Could not ask for approval: " + err.Error()}
	}
	if answer.Allow {
		return nil
	}
	return json.NewEncoder(stdout).Encode(map[string]any{"hookSpecificOutput": map[string]any{
		"hookEventName": "PreToolUse", "permissionDecision": "deny", "permissionDecisionReason": answer.Reason,
	}})
}

func askGate(address string, call io.Reader) (answer hookAnswer, err error) {
	raw, err := io.ReadAll(call)
	if err != nil {
		return answer, err
	}
	client := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) { return dialPrivately(ctx, address) },
	}}
	resp, err := client.Post("http://agentd/", "application/json", bytes.NewReader(raw))
	if err != nil {
		return answer, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return answer, fmt.Errorf("agentd answered %s", resp.Status)
	}
	err = json.NewDecoder(resp.Body).Decode(&answer)
	return answer, err
}

// codexApprover applies a run's approval policy to Codex's tool calls.
func codexApprover(runCtx context.Context, spec Spec) approver {
	return func(ctx context.Context, tool string, input json.RawMessage) (bool, string) {
		name, command, names := describeCodexCall(tool, input)
		if !ShouldAsk(names+" "+command, spec.AskTools) && !(tool == "Bash" && shellStandsFor(spec.AskTools)) {
			return true, ""
		}
		// Either may end first: the run, or Codex waiting for its hook.
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		defer context.AfterFunc(runCtx, cancel)()
		allow, err := spec.Approve(ctx, name, command, RiskFor(command))
		switch {
		case err != nil:
			return false, "Could not ask for approval: " + err.Error()
		case !allow:
			return false, "Not approved in " + brand.Name + ". Do not try to do the same in another way."
		}
		return true, ""
	}
}

// shellStandsFor: Codex has no tools of its own to read files or fetch pages.
// It does both in the shell, where a command does not say which it is.
func shellStandsFor(ask []string) bool {
	return slices.ContainsFunc(ask, func(tool string) bool {
		tool = strings.TrimSpace(tool)
		return strings.EqualFold(tool, "Read") || strings.EqualFold(tool, "WebFetch")
	})
}

// describeCodexCall says what a call does: the tool and command to show, and
// the names a policy may know the tool by.
func describeCodexCall(tool string, input json.RawMessage) (name, command, names string) {
	var in struct {
		Command string `json:"command"`
	}
	_ = json.Unmarshal(input, &in) // other tools have other input
	switch {
	case tool == "apply_patch":
		return "Edit", patchedFiles(in.Command), "Edit Write apply_patch"
	case in.Command != "":
		return tool, in.Command, tool
	}
	return tool, strings.TrimSpace(tool + " " + string(input)), tool
}

// patchedFiles lists what a patch changes, one file per line. The changes
// themselves stay out: a policy like "push" is not about their text.
func patchedFiles(patch string) string {
	var files []string
	for line := range strings.Lines(patch) {
		for _, verb := range []string{"Add", "Update", "Delete"} {
			if file, ok := strings.CutPrefix(line, "*** "+verb+" File: "); ok {
				files = append(files, verb+" "+strings.TrimSpace(file))
			}
		}
		if file, ok := strings.CutPrefix(line, "*** Move to: "); ok {
			files = append(files, "Move to "+strings.TrimSpace(file))
		}
	}
	if len(files) == 0 {
		return "apply_patch"
	}
	return strings.Join(files, "\n")
}

// withCodexHook adds the hook to env, in the settings Codex takes for this
// process only; the user's own files stay as they are. Codex runs a hook only
// once it is trusted, by a hash that it works out itself: trust maps the
// hook's key to it.
func withCodexHook(env []string, command string, ask []string, trust map[string]string) ([]string, error) {
	const name = "CODEX_CONFIG="
	config := map[string]any{}
	for _, kv := range env { // the last one counts
		if raw, ok := strings.CutPrefix(kv, name); ok && raw != "" {
			config = map[string]any{}
			if err := json.Unmarshal([]byte(raw), &config); err != nil {
				return nil, fmt.Errorf("read CODEX_CONFIG: %w", err)
			}
			if config == nil { // it said null
				config = map[string]any{}
			}
		}
	}
	table := func(in map[string]any, key string) map[string]any {
		t, ok := in[key].(map[string]any)
		if !ok {
			t = map[string]any{}
			in[key] = t
		}
		return t
	}
	hooks := table(config, "hooks")
	before, _ := hooks["PreToolUse"].([]any)
	hooks["PreToolUse"] = append(before, map[string]any{"matcher": ".*", "hooks": []any{
		map[string]any{"type": "command", "command": command, "timeout": codexHookTimeout},
	}})
	for key, hash := range trust {
		table(hooks, "state")[key] = map[string]any{"enabled": true, "trusted_hash": hash}
	}
	table(config, "features")["hooks"] = true // the user may have turned them off
	if shellStandsFor(ask) {
		// The provider runs its web search, out of the hook's sight.
		config["web_search"] = "disabled"
	}
	raw, err := json.Marshal(config)
	if err != nil {
		return nil, err
	}
	return append(slices.Clone(env), name+string(raw)), nil
}

type codexHook struct {
	Key     string `json:"key"`
	Command string `json:"command"`
	Hash    string `json:"currentHash"`
	Enabled bool   `json:"enabled"`
	Trust   string `json:"trustStatus"`
}

// codexGateFor opens a gate and returns the environment that makes Codex use
// it. It starts Codex twice for a moment: to learn the hook's hash, and to
// make sure that Codex will call the hook, as it would otherwise ignore the
// policy in silence.
func (a *ACP) codexGateFor(ctx context.Context, env []string, dir string, ask []string) (_ *codexGate, _ []string, err error) {
	gate, err := openCodexGate(a.cfg.ApprovalHook)
	if err != nil {
		return nil, nil, err
	}
	defer func() {
		if err != nil {
			gate.stop()
		}
	}()
	untrusted, err := withCodexHook(env, gate.command, ask, nil)
	if err != nil {
		return nil, nil, err
	}
	hook, err := a.findCodexHook(ctx, untrusted, dir, gate.command)
	if err != nil {
		return nil, nil, err
	}
	env, err = withCodexHook(env, gate.command, ask, map[string]string{hook.Key: hook.Hash})
	if err != nil {
		return nil, nil, err
	}
	if hook, err = a.findCodexHook(ctx, env, dir, gate.command); err != nil {
		return nil, nil, err
	}
	if !hook.Enabled || hook.Trust != "trusted" && hook.Trust != "managed" {
		return nil, nil, fmt.Errorf("it does not run the approval hook (%s)", hook.Trust)
	}
	a.cfg.Logger.Info("codex asks before the tools in its approval policy", "tools", ask)
	return gate, env, nil
}

// findCodexHook starts Codex with env and asks it about the hook that runs
// command.
func (a *ACP) findCodexHook(ctx context.Context, env []string, dir, command string) (codexHook, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	cmd := exec.Command(a.cfg.Command, a.cfg.Args...) // every call below ends with ctx
	cmd.Env, cmd.Dir, cmd.WaitDelay = env, dir, 3*time.Second
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return codexHook{}, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return codexHook{}, err
	}
	if err := cmd.Start(); err != nil {
		return codexHook{}, err
	}
	defer func() {
		_ = stdin.Close() // the adapter ends its own children, which takes a moment
		go func() {
			late := time.AfterFunc(5*time.Second, func() { _ = cmd.Process.Kill() })
			defer late.Stop()
			_ = cmd.Wait()
		}()
	}()
	client := acp.NewClient(stdin, stdout, acp.Handlers{})
	// The adapter answers about hooks in version 1 of the protocol only.
	if _, _, err := acp.Initialize(ctx, client, "1", clientInfo); err != nil {
		return codexHook{}, err
	}
	raw, err := client.Call(ctx, "_codex/hooks/list", map[string]any{"cwd": cwdOrDot(dir)}, 30*time.Second)
	if err != nil {
		return codexHook{}, fmt.Errorf("list its hooks (an older Codex adapter cannot; update it under Machines): %w", err)
	}
	var list struct {
		Hooks []codexHook `json:"hooks"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return codexHook{}, err
	}
	for _, hook := range list.Hooks {
		if hook.Command == command {
			return hook, nil
		}
	}
	return codexHook{}, errors.New("it does not take the approval hook")
}
