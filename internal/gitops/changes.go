package gitops

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// Changes describes the whole selected folder, not work attributed to one agent.
type Changes struct {
	CWD        string   `json:"cwd"`
	Repository bool     `json:"repository"`
	Branch     string   `json:"branch,omitempty"`
	Head       string   `json:"head,omitempty"`
	Files      []Change `json:"files"`
	Truncated  bool     `json:"truncated,omitempty"`
	Patch      *Patch   `json:"patch,omitempty"`
}

type Change struct {
	Path   string `json:"path"`
	Status string `json:"status"` // porcelain v2 XY, or ?? for untracked
}

type Patch struct {
	Path      string `json:"path"`
	Staged    string `json:"staged"`
	Unstaged  string `json:"unstaged"`
	Truncated bool   `json:"truncated"`
}

// Bound the encoded result even for heavily escaped text. The machine job
// endpoint accepts 1 MiB including JSON overhead.
const statusLimit = 40 << 10
const patchLimit = 48 << 10

type cappedOutput struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func (out *cappedOutput) Write(p []byte) (int, error) {
	n := min(len(p), out.limit-out.buf.Len())
	out.truncated = out.truncated || n < len(p)
	if _, err := out.buf.Write(p[:n]); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (s *Service) readGit(ctx context.Context, cwd string, limit int, args ...string) (string, bool, error) {
	cmd := exec.CommandContext(ctx, s.Git, append([]string{"--no-optional-locks", "--literal-pathspecs", "-c", "core.fsmonitor=false", "-C", cwd}, args...)...)
	cmd.Env = append(os.Environ(), "LC_ALL=C", "GIT_TERMINAL_PROMPT=0", "GIT_NO_LAZY_FETCH=1")
	cmd.WaitDelay = time.Second
	stdout, stderr := &cappedOutput{limit: limit}, &cappedOutput{limit: 1024}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	if err := cmd.Run(); err != nil {
		if strings.HasPrefix(stderr.buf.String(), "fatal: not a git repository") {
			return "", false, errNoRepo
		}
		return "", false, fmt.Errorf("git %s: %w", args[0], err)
	}
	return stdout.buf.String(), stdout.truncated, nil
}

var errNoRepo = errors.New("not a git repository")

// FolderChanges inspects only the session subtree. Git's porcelain paths
// start at the repo root even when the pathspec is scoped to a subfolder.
func (s *Service) FolderChanges(ctx context.Context, cwd, file string) (*Changes, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if cwd == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("resolve home: %w", err)
		}
		cwd = home
	}
	if !filepath.IsAbs(cwd) {
		return nil, errors.New("the session needs an absolute folder")
	}
	result := &Changes{CWD: cwd, Files: []Change{}}
	prefix, _, err := s.readGit(ctx, cwd, 8192, "rev-parse", "--show-prefix")
	if errors.Is(err, errNoRepo) {
		return result, nil
	}
	if err != nil {
		return nil, err
	}
	prefix = strings.TrimSuffix(prefix, "\n")
	raw, cut, err := s.readGit(ctx, cwd, statusLimit, "status", "--porcelain=v2", "--branch", "--no-ahead-behind", "--no-renames", "-z", "--untracked-files=all", "--", ".")
	if err != nil {
		return nil, err
	}
	result.Repository = true
	result.Truncated = cut
	var selected string
	for {
		record, rest, ok := strings.Cut(raw, "\x00")
		if !ok {
			break
		}
		raw = rest
		var path, status string
		switch {
		case strings.HasPrefix(record, "# branch.head "):
			if name := strings.TrimPrefix(record, "# branch.head "); name != "(detached)" {
				result.Branch = name
			}
			continue
		case strings.HasPrefix(record, "# branch.oid "):
			if oid := strings.TrimPrefix(record, "# branch.oid "); oid != "(initial)" {
				result.Head = oid
			}
			continue
		case strings.HasPrefix(record, "? "):
			path, status = record[2:], "??"
		case strings.HasPrefix(record, "1 "), strings.HasPrefix(record, "u "):
			fields := 9
			if record[0] == 'u' {
				fields = 11
			}
			parts := strings.SplitN(record, " ", fields)
			if len(parts) != fields {
				return nil, errors.New("invalid git status record")
			}
			path, status = parts[fields-1], parts[1]
		default:
			continue
		}
		rel, ok := strings.CutPrefix(path, prefix)
		if !ok || !utf8.ValidString(rel) {
			result.Truncated = true
			continue
		}
		if len(result.Files) >= 300 {
			result.Truncated = true
			break
		}
		result.Files = append(result.Files, Change{Path: rel, Status: status})
		if rel == file && status != "??" {
			selected = status
		}
	}
	// Never pass an arbitrary client path to Git or read an untracked file.
	if selected == "" {
		return result, nil
	}
	patch := &Patch{Path: file}
	for _, staged := range []bool{true, false} {
		args := []string{"diff", "--no-color", "--no-ext-diff", "--no-textconv", "--no-renames", "--relative", "--submodule=short"}
		if staged {
			args = append(args, "--cached")
		}
		text, cut, err := s.readGit(ctx, cwd, patchLimit, append(args, "--", file)...)
		if err != nil {
			return nil, err
		}
		if staged {
			patch.Staged = text
		} else {
			patch.Unstaged = text
		}
		patch.Truncated = patch.Truncated || cut
	}
	result.Patch = patch
	return result, nil
}
