package termcli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestAgentOf(t *testing.T) {
	for line, want := range map[string]string{
		"codex":                                         "codex",
		"node /opt/node/bin/codex":                      "codex",
		"/opt/codex/vendor/codex resume abc":            "codex",
		"codex exec fix the test":                       "",
		"node /opt/bin/codex app-server --listen ws://": "",
		"claude --resume":                               "claude",
		"node --max-old-space-size=8 /lib/@anthropic-ai/claude-code/cli.js": "claude",
		`C:\Users\me\.local\bin\claude.exe`:                                 "claude",
		"claude -p summarise":                                               "",
		"claude mcp list":                                                   "",
		"vim codex":                                                         "",
		"node server.js codex":                                              "",
		"node":                                                              "",
		"-zsh":                                                              "",
	} {
		if got := agentOf(strings.Fields(line)); got != want {
			t.Errorf("%q is %q, want %q", line, got, want)
		}
	}
}

func writeRollout(t *testing.T, dir, id, source string) string {
	t.Helper()
	path := filepath.Join(dir, "rollout-2026-12-25T08-17-06-"+id+".jsonl")
	line := fmt.Sprintf(`{"type":"session_meta","payload":{"id":%q,"cwd":"/work/api","source":%s}}`+"\n{}\n", id, source)
	if err := os.WriteFile(path, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCodexInTerminal(t *testing.T) {
	const one, two = "01a2ac46-6c7e-7941-86fc-0f04bf3d37af", "01a2ac46-6c7d-74d1-a635-63f34b185e93"
	dir := t.TempDir()
	mine := writeRollout(t, dir, one, `"cli"`)
	other := writeRollout(t, dir, two, `"cli"`)
	all := func(foreground bool) []process {
		return []process{
			{pid: 10, parent: 1, args: []string{"-zsh"}},
			{pid: 11, parent: 10, foreground: foreground, args: []string{"node", "/bin/codex"}},
			{pid: 12, parent: 11, foreground: foreground, args: []string{"/vendor/codex"}},
			{pid: 20, parent: 1, args: []string{"-zsh"}},
		}
	}
	for name, tc := range map[string]struct {
		foreground bool
		source     string // of the second file
		open       []string
		unknown    bool // the program's own files; its wrapper's are known
		want       *domain.TerminalCLI
	}{
		"its conversation":          {foreground: true, open: []string{"/x/state.sqlite", mine}, want: &domain.TerminalCLI{Agent: "codex", SessionID: one, Cwd: "/work/api"}},
		"nothing said yet":          {foreground: true, want: &domain.TerminalCLI{Agent: "codex"}},
		"with a subagent's":         {foreground: true, source: `{"subagent":"review"}`, open: []string{mine, other}, want: &domain.TerminalCLI{Agent: "codex", SessionID: one, Cwd: "/work/api"}},
		"two of the person's":       {foreground: true, source: `"cli"`, open: []string{mine, other}, want: &domain.TerminalCLI{Agent: "codex", Pick: true}},
		"files that cannot be told": {foreground: true, unknown: true, want: &domain.TerminalCLI{Agent: "codex", Pick: true}},
		"in the background":         {open: []string{mine}},
	} {
		if tc.source != "" {
			writeRollout(t, dir, two, tc.source)
		}
		p := newProcesses(all(tc.foreground), func(pid int) ([]string, bool) {
			if pid == 12 {
				return tc.open, !tc.unknown
			}
			return nil, true
		})
		got := p.CLI(10)
		if (got == nil) != (tc.want == nil) || got != nil && *got != *tc.want {
			t.Errorf("%s: %+v, want %+v", name, got, tc.want)
		}
		if p.CLI(20) != nil || p.CLI(99) != nil {
			t.Errorf("%s: found in another terminal", name)
		}
	}
}

func TestClaudeInTerminal(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	const id = "c0250cde-762a-491c-b870-fcf11983d3ba"
	for _, sub := range []string{"sessions", "projects/-work-api"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	p := newProcesses([]process{{pid: 10, parent: 1}, {pid: 11, parent: 10, foreground: true, args: []string{"claude"}}}, nil)
	check := func(name string, want domain.TerminalCLI) {
		t.Helper()
		if got := p.CLI(10); got == nil || *got != want {
			t.Errorf("%s: %+v, want %+v", name, got, want)
		}
	}
	check("a version that says nothing", domain.TerminalCLI{Agent: "claude", Pick: true})
	if err := os.WriteFile(filepath.Join(dir, "sessions", "11.json"), []byte(`{"pid":11,"sessionId":"`+id+`","cwd":"/work/api"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	check("nothing said yet", domain.TerminalCLI{Agent: "claude", Cwd: "/work/api"})
	if err := os.WriteFile(filepath.Join(dir, "projects/-work-api", id+".jsonl"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	check("its conversation", domain.TerminalCLI{Agent: "claude", SessionID: id, Cwd: "/work/api"})
}
