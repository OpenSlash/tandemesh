package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/scriptmodel"
)

// TestApprovalHookProcess is not a real test: Codex runs it as the hook.
func TestApprovalHookProcess(t *testing.T) {
	if flag.NArg() != 1 {
		return
	}
	if err := AskFromHook(flag.Arg(0), os.Stdin, os.Stdout); err != nil {
		os.Exit(2)
	}
	os.Exit(0) // before the test prints its result into the answer
}

var testHook = []string{os.Args[0], "-test.run=TestApprovalHookProcess"}

// The real Codex, over ACP, with a model that has it run one command.
func TestCodexApprovalWorks(t *testing.T) {
	command := os.Getenv("TANDEMESH_TEST_CODEX")
	if command == "" {
		t.Skip("set TANDEMESH_TEST_CODEX to the codex-acp command")
	}
	cases := []struct {
		name    string
		ask     []string
		approve bool
		hook    []string
		asked   bool
		runs    bool
	}{
		{name: "denied", ask: []string{"Bash"}, hook: testHook, asked: true},
		{name: "approved", ask: []string{"Bash"}, approve: true, hook: testHook, asked: true, runs: true},
		{name: "part of the command", ask: []string{"made.txt"}, hook: testHook, asked: true},
		{name: "not in the policy", ask: []string{"push"}, hook: testHook, runs: true},
		{name: "broken hook", ask: []string{"Bash"}, approve: true, hook: []string{filepath.Join(t.TempDir(), "gone")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			scriptmodel.New(t, "echo made > made.txt").Codex(t)
			settings := filepath.Join(os.Getenv("CODEX_HOME"), "config.toml")
			dir := scriptmodel.Dir(t)
			var asked []string
			runner := NewACP(ACPConfig{Command: command, Timeout: 90 * time.Second, ApprovalHook: tc.hook})
			result, err := runner.Run(t.Context(), Spec{
				Backend: "codex", Workdir: dir, Prompt: "make the file", AskTools: tc.ask,
				Approve: func(_ context.Context, tool, command, _ string) (bool, error) {
					asked = append(asked, tool+": "+command)
					return tc.approve, nil
				},
			}, func(ev Event) { t.Logf("%s %v", ev.Type, ev.Payload) })
			if err != nil || result.Status != "succeeded" {
				t.Fatalf("%+v %v", result, err)
			}
			if got := len(asked) > 0; got != tc.asked {
				t.Errorf("asked = %q, want asked %v", asked, tc.asked)
			}
			if len(asked) > 0 && (!strings.HasPrefix(asked[0], "Bash: ") || !strings.Contains(asked[0], "made.txt")) {
				t.Errorf("asked about %q", asked[0])
			}
			if _, err := os.Stat(filepath.Join(dir, "made.txt")); (err == nil) != tc.runs {
				t.Errorf("the command ran: %v, want %v", err == nil, tc.runs)
			}
			if raw, _ := os.ReadFile(settings); strings.Contains(string(raw), "trusted_hash") {
				t.Errorf("the user's settings were changed:\n%s", raw)
			}
		})
	}
}

func TestCodexWithoutAHookDoesNotRun(t *testing.T) {
	runner := NewACP(ACPConfig{Command: os.Args[0], Args: []string{"-test.run=TestACPHelperProcess"}, Env: []string{"GO_WANT_ACP_HELPER=1"}, ApprovalHook: testHook, Timeout: time.Second})
	started := false
	res, err := runner.Run(t.Context(), Spec{
		Backend: "codex", Prompt: "hi", Workdir: t.TempDir(), AskTools: []string{"Bash"},
		Approve: func(context.Context, string, string, string) (bool, error) { return true, nil },
	}, func(ev Event) { started = started || ev.Type == "agent.session.started" })
	if err != nil || res.Status != "failed" || res.Code != CodeApprovals || started {
		t.Fatalf("run = %+v, %v, started %v", res, err, started)
	}
}

func TestCodexAsksByItsPolicy(t *testing.T) {
	patch := "*** Begin Patch\n*** Add File: note.txt\n+push it\n*** Delete File: old.txt\n*** End Patch"
	cases := []struct {
		name, tool, command string
		ask                 []string
		want                string // tool, command and risk shown; empty when not asked
	}{
		{"shell", "Bash", "npm test", []string{"Bash"}, "Bash|npm test|medium"},
		{"command", "Bash", "git push", []string{"push"}, "Bash|git push|high"},
		{"other command", "Bash", "npm test", []string{"push"}, ""},
		{"reading is done in the shell", "Bash", "cat a", []string{"Read"}, "Bash|cat a|medium"},
		{"so is fetching", "Bash", "curl x", []string{"WebFetch"}, "Bash|curl x|medium"},
		{"patch", "apply_patch", patch, []string{"Write"}, "Edit|Add note.txt\nDelete old.txt|high"},
		{"text of a patch", "apply_patch", patch, []string{"push"}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ""
			asks := newCodexAsks(t.Context(), Spec{AskTools: tc.ask, Approve: func(_ context.Context, tool, command, risk string) (bool, error) {
				got = tool + "|" + command + "|" + risk
				return false, nil
			}})
			input, _ := json.Marshal(map[string]string{"command": tc.command})
			allow, _ := asks.call(t.Context(), tc.tool, input)
			asks.next(t.Context(), nil)
			if got != tc.want || allow != (tc.want == "") {
				t.Errorf("asked %q, allowed %v; want %q", got, allow, tc.want)
			}
		})
	}
	mcp := ""
	asks := newCodexAsks(t.Context(), Spec{AskTools: []string{"MCP"}, Approve: func(_ context.Context, tool, command, _ string) (bool, error) {
		mcp = tool + "|" + command
		return false, errors.New("the plane is away")
	}})
	allow, _ := asks.call(t.Context(), "mcp__docs__write", json.RawMessage(`{"id":1}`))
	if news, _ := asks.next(t.Context(), nil); allow || !strings.Contains(news, "away") || mcp != `mcp__docs__write|mcp__docs__write {"id":1}` {
		t.Errorf("MCP call: allowed %v, %q, %q", allow, news, mcp)
	}
}

// Whatever goes wrong between the hook and agentd is a no.
func TestApprovalHookDeniesWhenItCannotAsk(t *testing.T) {
	gate, err := openCodexGate(testHook)
	if err != nil {
		t.Fatal(err)
	}
	call := `{"tool_name":"Bash","tool_input":{"command":"ls"}}`
	denied := func(call string) bool {
		var out bytes.Buffer
		if err := AskFromHook(gate.address, strings.NewReader(call), &out); err != nil {
			t.Fatal(err)
		}
		return strings.Contains(out.String(), `"permissionDecision":"deny"`)
	}
	if !denied(call) {
		t.Error("allowed with no run to ask")
	}
	yes := approver(func(context.Context, string, json.RawMessage) (bool, string) { return true, "" })
	gate.ask.Store(&yes)
	if denied(call) {
		t.Error("denied an approved call")
	}
	if !denied("not json") {
		t.Error("allowed a call it could not read")
	}
	gate.stop()
	if !denied(call) {
		t.Error("allowed with agentd gone")
	}
}

func TestHookCommand(t *testing.T) {
	argv := []string{"/it's here/agentd", "approve-tool", "/tmp/x"}
	want := map[string]string{
		"linux":   `'/it'\''s here/agentd' 'approve-tool' '/tmp/x' || { echo 'The approval hook did not run.' >&2; exit 2; }`,
		"windows": `& '/it''s here/agentd' 'approve-tool' '/tmp/x'; if ($LASTEXITCODE -ne 0) { [Console]::Error.WriteLine('The approval hook did not run.'); exit 2 }`,
	}
	for goos, command := range want {
		if got := hookCommand(goos, argv); got != command {
			t.Errorf("%s: %s", goos, got)
		}
	}
}

func TestWithCodexHookKeepsOtherSettings(t *testing.T) {
	env := []string{"A=1", `CODEX_CONFIG={"model":"m","features":{"x":true},"hooks":{"PreToolUse":[{"matcher":"mine"}]}}`}
	out, err := withCodexHook(env, "ask", []string{"Bash"}, map[string]string{"key": "sha"})
	if err != nil {
		t.Fatal(err)
	}
	var config map[string]any
	if err := json.Unmarshal([]byte(strings.TrimPrefix(out[len(out)-1], "CODEX_CONFIG=")), &config); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"model": "m", "features": map[string]any{"x": true, "hooks": true},
		"hooks": map[string]any{
			"PreToolUse": []any{
				map[string]any{"matcher": "mine"},
				map[string]any{"matcher": ".*", "hooks": []any{map[string]any{"type": "command", "command": "ask", "timeout": float64(codexHookTimeout)}}},
			},
			"state": map[string]any{"key": map[string]any{"enabled": true, "trusted_hash": "sha"}},
		},
	}
	if !reflect.DeepEqual(config, want) {
		t.Errorf("config = %v", config)
	}
	if len(env) != 2 {
		t.Error("changed the caller's environment")
	}
	if _, err := withCodexHook([]string{"CODEX_CONFIG=null"}, "ask", nil, nil); err != nil {
		t.Error(err)
	}
}
