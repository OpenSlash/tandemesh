// Package termcli finds the agent CLI running in a terminal and the
// conversation it has open, so that a terminal opened again can continue it.
package termcli

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// process is one running program, as far as finding a CLI needs it.
type process struct {
	pid, parent int
	// foreground: it holds its terminal's keyboard.
	foreground bool
	args       []string
}

// Processes is what ran on this machine at one moment.
type Processes struct {
	byPID    map[int]process
	children map[int][]int
	// files lists what a process has open; ok is false where that cannot
	// be told.
	files func(pid int) (paths []string, ok bool)
	// argv is a process's exact arguments, where the list of processes only
	// has them joined, or not at all; nil when it cannot tell.
	argv func(pid int) []string
}

func newProcesses(all []process, files func(int) ([]string, bool)) *Processes {
	p := &Processes{byPID: map[int]process{}, children: map[int][]int{}, files: files}
	for _, one := range all {
		p.byPID[one.pid] = one
		if one.parent != one.pid {
			p.children[one.parent] = append(p.children[one.parent], one.pid)
		}
	}
	return p
}

// tree lists pid and everything started beneath it, nearest first.
func (p *Processes) tree(pid int) []int {
	out := []int{pid}
	for i := 0; i < len(out); i++ {
		for _, child := range p.children[out[i]] {
			if !slices.Contains(out, child) {
				out = append(out, child)
			}
		}
	}
	return out
}

// CLI is the agent CLI a person is using in the terminal whose shell is pid,
// or nil. An agent that itself runs another counts, not the one it runs.
func (p *Processes) CLI(pid int) *domain.TerminalCLI {
	if _, ok := p.byPID[pid]; !ok {
		return nil
	}
	for _, one := range p.tree(pid) {
		if !p.byPID[one].foreground {
			continue
		}
		switch p.agent(one) {
		case "codex":
			return p.codex(one)
		case "claude":
			return p.claude(one)
		}
	}
	return nil
}

func (p *Processes) agent(pid int) string {
	if p.argv != nil {
		if args := p.argv(pid); len(args) > 0 {
			return agentOf(args)
		}
	}
	return agentOf(p.byPID[pid].args)
}

// agentOf names the agent CLI a command line starts for a person; one that
// runs a script's task, or serves another program, is none.
func agentOf(args []string) string {
	if len(args) == 0 {
		return ""
	}
	rest := args[1:]
	name := program(args[0])
	if name == "node" || name == "bun" {
		i := slices.IndexFunc(rest, func(arg string) bool { return !strings.HasPrefix(arg, "-") })
		if i < 0 {
			return ""
		}
		script := filepath.ToSlash(rest[i])
		name, rest = program(script), rest[i+1:]
		if strings.Contains(script, "/@anthropic-ai/claude-code/") {
			name = "claude"
		}
	}
	first := ""
	if len(rest) > 0 {
		first = rest[0]
	}
	switch name {
	case "codex":
		if slices.Contains([]string{"exec", "e", "review", "app-server", "app", "mcp", "mcp-server", "exec-server",
			"login", "logout", "sandbox", "apply", "cloud", "completion", "update", "doctor", "features", "plugin"}, first) {
			return ""
		}
	case "claude":
		if slices.Contains(rest, "-p") || slices.Contains(rest, "--print") ||
			slices.Contains([]string{"mcp", "config", "doctor", "update", "install", "plugin", "setup-token", "auth"}, first) {
			return ""
		}
	default:
		return ""
	}
	return name
}

func program(path string) string {
	base := strings.ToLower(path[strings.LastIndexAny(path, `/\`)+1:])
	return strings.TrimSuffix(strings.TrimSuffix(base, ".exe"), ".js")
}

var rollout = regexp.MustCompile(`rollout-.*-([0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})\.jsonl$`)

// codex keeps the conversation's file open from its first message on.
func (p *Processes) codex(pid int) *domain.TerminalCLI {
	cli := &domain.TerminalCLI{Agent: "codex"}
	found := map[string]string{} // id -> folder
	for _, one := range p.tree(pid) {
		paths, ok := p.files(one)
		// Codex may be a wrapper and the program itself, and either may hold
		// the file. What it runs, and ended meanwhile, does not matter.
		if !ok && p.agent(one) == "codex" {
			cli.Pick = true
		}
		for _, path := range paths {
			m := rollout.FindStringSubmatch(path)
			if m == nil || found[m[1]] != "" {
				continue
			}
			if cwd, ok := codexFolder(path); ok {
				found[m[1]] = cwd
			}
		}
	}
	for id, cwd := range found {
		cli.SessionID, cli.Cwd, cli.Pick = id, cwd, false
	}
	if len(found) > 1 {
		// Which one is on screen cannot be told; the person picks.
		return &domain.TerminalCLI{Agent: "codex", Pick: true}
	}
	return cli
}

// codexFolder is where a conversation works; ok is false for one a person
// did not start, such as a subagent's.
func codexFolder(path string) (string, bool) {
	f, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer f.Close()
	var first struct {
		Payload struct {
			Cwd    string          `json:"cwd"`
			Source json.RawMessage `json:"source"`
		} `json:"payload"`
	}
	if json.NewDecoder(io.LimitReader(f, 4<<20)).Decode(&first) != nil {
		return "", false
	}
	var source string // an object for a subagent
	if len(first.Payload.Source) > 0 && json.Unmarshal(first.Payload.Source, &source) != nil || source == "exec" {
		return "", false
	}
	return first.Payload.Cwd, first.Payload.Cwd != ""
}

// claude writes which conversation each of its processes has open.
func (p *Processes) claude(pid int) *domain.TerminalCLI {
	dir := os.Getenv("CLAUDE_CONFIG_DIR")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return &domain.TerminalCLI{Agent: "claude", Pick: true}
		}
		dir = filepath.Join(home, ".claude")
	}
	for _, one := range p.tree(pid) {
		open, ok := claudeSession(dir, one)
		if !ok {
			continue
		}
		cli := &domain.TerminalCLI{Agent: "claude", Cwd: open.Cwd}
		// Without a transcript nothing was said yet, and it cannot be resumed.
		if said, _ := filepath.Glob(filepath.Join(dir, "projects", "*", open.SessionID+".jsonl")); len(said) > 0 {
			cli.SessionID = open.SessionID
		}
		return cli
	}
	return &domain.TerminalCLI{Agent: "claude", Pick: true}
}

type claudeOpen struct {
	SessionID string `json:"sessionId"`
	Cwd       string `json:"cwd"`
}

func claudeSession(dir string, pid int) (claudeOpen, bool) {
	var open claudeOpen
	raw, err := os.ReadFile(filepath.Join(dir, "sessions", itoa(pid)+".json"))
	if err != nil || json.Unmarshal(raw, &open) != nil {
		return open, false
	}
	return open, domain.ValidCLISession(open.SessionID)
}

// Argv is a process's command line, or nil when it cannot be read.
func Argv(pid int) []string { return argv(pid) }
