// Package workspace prepares an isolated working tree for every run.
//
// Repositories are cloned once into a cache and reused; each run gets its own
// git worktree on a dedicated branch, so parallel runs never share files.
package workspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/OpenSlash/tandemesh/internal/brand"
	"github.com/OpenSlash/tandemesh/internal/sandbox"
)

// Request describes the workspace to prepare.
type Request struct {
	RunID  string
	Repo   string // clone URL or local path
	Base   string // branch or ref; defaults to main
	Branch string // branch to create; defaults to tandemesh/<last 8 of run id>
	// Bare leaves out what the repository asks to run or copy on a new
	// worktree, for isolated runs: that happens in their box.
	Bare bool
}

// Workspace is a prepared working tree.
type Workspace struct {
	Dir    string
	Branch string
	Repo   string
}

// Manager owns the repository cache and run workspaces.
type Manager struct {
	Root   string // data root, e.g. ~/.tandemesh
	Git    string // git executable
	Retain time.Duration
	Logger *slog.Logger
	mu     sync.Mutex
}

// New creates a manager. Empty git defaults to "git"; empty root defaults to
// ~/.tandemesh; zero retain defaults to 168h (7 days).
func New(root, git string, retain time.Duration, log *slog.Logger) *Manager {
	if root == "" {
		home, err := os.UserHomeDir()
		if err == nil {
			root = filepath.Join(home, ".tandemesh")
		} else {
			root = ".tandemesh"
		}
	}
	if git == "" {
		git = "git"
	}
	if retain <= 0 {
		retain = 7 * 24 * time.Hour
	}
	if log == nil {
		log = slog.Default()
	}
	return &Manager{Root: root, Git: git, Retain: retain, Logger: log}
}

var runIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// Prepare clones or fetches the repository and creates a worktree for the run.
func (m *Manager) Prepare(ctx context.Context, req Request) (*Workspace, error) {
	if !runIDPattern.MatchString(req.RunID) {
		return nil, fmt.Errorf("invalid run id %q", req.RunID)
	}
	if strings.TrimSpace(req.Repo) == "" {
		return nil, fmt.Errorf("repo is required")
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	cache := m.repoCachePath(req.Repo)
	if err := os.MkdirAll(filepath.Dir(cache), 0o755); err != nil {
		return nil, err
	}
	if _, err := os.Stat(cache); os.IsNotExist(err) {
		if err := m.clone(ctx, req.Repo, cache); err != nil {
			return nil, err
		}
	} else if out, err := m.git(ctx, cache, "fetch", "--quiet", "--all", "--prune"); err != nil {
		return nil, fmt.Errorf("fetch %s: %w: %s", req.Repo, err, strings.TrimSpace(out))
	}

	base, err := m.resolveBase(ctx, cache, req.Base)
	if err != nil {
		return nil, err
	}

	branch := strings.TrimSpace(req.Branch)
	if branch == "" {
		branch = brand.BranchPrefix() + shortID(req.RunID)
	}

	dir := filepath.Join(m.Root, "runs", req.RunID, "workspace")
	if err := m.removeWorktree(ctx, cache, dir); err != nil {
		m.Logger.Warn("clean stale worktree", "run", req.RunID, "err", err)
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return nil, err
	}
	if err := m.releaseBranch(ctx, cache, req.Base, branch, dir); err != nil {
		return nil, err
	}
	if out, err := m.git(ctx, cache, "worktree", "add", "--force", "-B", branch, dir, base); err != nil {
		return nil, fmt.Errorf("worktree add: %w: %s", err, strings.TrimSpace(out))
	}
	if !req.Bare {
		if err := m.prepareExtras(ctx, cache, dir); err != nil {
			return nil, fmt.Errorf("worktree setup: %w", err)
		}
	}
	return &Workspace{Dir: dir, Branch: branch, Repo: cache}, nil
}

// PrepareSession returns the persistent worktree for an agent session.
// The first run creates it; later runs reuse the same directory and branch.
func (m *Manager) PrepareSession(ctx context.Context, req Request) (*Workspace, error) {
	if !runIDPattern.MatchString(req.RunID) {
		return nil, fmt.Errorf("invalid session id %q", req.RunID)
	}
	if strings.TrimSpace(req.Repo) == "" {
		return nil, fmt.Errorf("repo is required")
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	cache := m.repoCachePath(req.Repo)
	if err := os.MkdirAll(filepath.Dir(cache), 0o755); err != nil {
		return nil, err
	}
	if _, err := os.Stat(cache); os.IsNotExist(err) {
		if err := m.clone(ctx, req.Repo, cache); err != nil {
			return nil, err
		}
	} else if out, err := m.git(ctx, cache, "fetch", "--quiet", "--all", "--prune"); err != nil {
		return nil, fmt.Errorf("fetch %s: %w: %s", req.Repo, err, strings.TrimSpace(out))
	}

	base, err := m.resolveBase(ctx, cache, req.Base)
	if err != nil {
		return nil, err
	}

	branch := strings.TrimSpace(req.Branch)
	if branch == "" {
		branch = brand.BranchPrefix() + "session-" + shortID(req.RunID)
	}

	dir := filepath.Join(m.Root, "sessions", req.RunID, "workspace")
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		// A base on origin is a group's work handed over from another
		// machine: the session's old checkout is behind it. What this
		// session did before was pushed when the work left this machine. A
		// checkout that already has the base is ahead of it, and may hold
		// work not pushed yet.
		if handedOver(req.Base) && !m.hasBase(ctx, dir, base, branch) {
			if err := m.releaseBranch(ctx, cache, req.Base, branch, dir); err != nil {
				return nil, err
			}
			if out, err := m.git(ctx, dir, "status", "--porcelain"); err == nil && strings.TrimSpace(out) != "" {
				// Put aside, not lost: git stash list has it.
				if out, err := m.git(ctx, dir, "stash", "push", "--include-untracked", "-m", "before taking over "+base); err != nil {
					return nil, fmt.Errorf("put aside changes in %s: %w: %s", dir, err, strings.TrimSpace(out))
				}
			}
			if out, err := m.git(ctx, dir, "checkout", "--force", "-B", branch, base); err != nil {
				return nil, fmt.Errorf("take over %s: %w: %s", base, err, strings.TrimSpace(out))
			}
		}
		// The checkout stays on the branch of the session's first run,
		// whatever name this run came with.
		if out, err := m.git(ctx, dir, "symbolic-ref", "--quiet", "--short", "HEAD"); err == nil {
			branch = strings.TrimSpace(out)
		}
		return &Workspace{Dir: dir, Branch: branch, Repo: cache}, nil
	}
	if err := m.removeWorktree(ctx, cache, dir); err != nil {
		m.Logger.Warn("clean stale session worktree", "session", req.RunID, "err", err)
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return nil, err
	}
	if err := m.releaseBranch(ctx, cache, req.Base, branch, dir); err != nil {
		return nil, err
	}
	if out, err := m.git(ctx, cache, "worktree", "add", "--force", "-B", branch, dir, base); err != nil {
		return nil, fmt.Errorf("worktree add: %w: %s", err, strings.TrimSpace(out))
	}
	if !req.Bare {
		if err := m.prepareExtras(ctx, cache, dir); err != nil {
			return nil, fmt.Errorf("worktree setup: %w", err)
		}
	}
	return &Workspace{Dir: dir, Branch: branch, Repo: cache}, nil
}

// pullHead is where platforms keep a pull or merge request's head, also
// when its branch is in a fork or deleted.
var pullHead = regexp.MustCompile(`^(pull|merge-requests)/[0-9]+/head$`)

// resolveBase is what a run's branch starts from. A plain branch name means
// the one on the remote: the cache's own copy stays where the clone left it.
func (m *Manager) resolveBase(ctx context.Context, cache, requested string) (string, error) {
	base := strings.TrimSpace(requested)
	if base == "" {
		base = "main"
	}
	resolve := func(ref string) string {
		out, err := m.git(ctx, cache, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
		if err != nil {
			return ""
		}
		return strings.TrimSpace(out)
	}
	if handedOver(base) {
		// A pull request's head is fetched by name: clones leave it out.
		if ref := strings.TrimPrefix(base, "origin/"); pullHead.MatchString(ref) {
			if out, err := m.git(ctx, cache, "fetch", "--quiet", "origin", "+refs/"+ref+":refs/remotes/"+base); err != nil {
				return "", fmt.Errorf("fetch %s: %w: %s", ref, err, strings.TrimSpace(out))
			}
		}
		if resolve(base) == "" {
			// Starting from the default branch would drop the work handed over.
			return "", fmt.Errorf("handed-over branch %s is not on the remote", base)
		}
		return base, nil
	}
	for _, ref := range []string{"origin/" + base, base, "origin/HEAD", "HEAD"} {
		if commit := resolve(ref); commit != "" {
			return commit, nil
		}
	}
	return "", fmt.Errorf("resolve base %q: the repository has no such branch and no default one", base)
}

// hasBase tells whether the checkout is on branch and contains base.
func (m *Manager) hasBase(ctx context.Context, dir, base, branch string) bool {
	out, err := m.git(ctx, dir, "symbolic-ref", "--quiet", "--short", "HEAD")
	if err != nil || strings.TrimSpace(out) != branch {
		return false
	}
	_, err = m.git(ctx, dir, "merge-base", "--is-ancestor", base, "HEAD")
	return err == nil
}

// handedOver tells whether base names a branch pushed from another machine
// for this run to continue.
func handedOver(base string) bool {
	return strings.HasPrefix(strings.TrimSpace(base), "origin/")
}

// releaseBranch lets work handed back to this machine take its branch
// over: an earlier worktree here may still have it checked out, and git
// keeps a branch in one worktree only. That worktree's work was pushed
// when the work left this machine, so it is detached in place, files kept.
func (m *Manager) releaseBranch(ctx context.Context, cache, base, branch, keep string) error {
	if !handedOver(base) {
		return nil
	}
	out, err := m.git(ctx, cache, "worktree", "list", "--porcelain")
	if err != nil {
		return fmt.Errorf("list worktrees: %w: %s", err, strings.TrimSpace(out))
	}
	path := ""
	for _, line := range strings.Split(out, "\n") {
		if p, ok := strings.CutPrefix(line, "worktree "); ok {
			path = p
		}
		if line == "branch refs/heads/"+branch && path != "" && !samePath(path, keep) {
			if out, err := m.git(ctx, path, "checkout", "--detach"); err != nil {
				return fmt.Errorf("release %s from %s: %w: %s", branch, path, err, strings.TrimSpace(out))
			}
		}
	}
	return nil
}

func samePath(a, b string) bool {
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	if errA != nil || errB != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return ra == rb
}

// Cleanup removes a run's worktree. Missing workspaces are not an error.
func (m *Manager) Cleanup(ctx context.Context, runID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	dir := filepath.Join(m.Root, "runs", runID, "workspace")
	// Try to unregister from any cache that knows this worktree.
	for _, cache := range m.repoCaches() {
		if err := m.removeWorktree(ctx, cache, dir); err == nil {
			return nil
		}
	}
	return os.RemoveAll(dir)
}

// GC removes run directories older than the retention window.
func (m *Manager) GC(ctx context.Context, now time.Time) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	// First, by age; the boxes of runs removed below go the next time.
	removed := m.gcBoxes(now)
	runsDir := filepath.Join(m.Root, "runs")
	entries, err := os.ReadDir(runsDir)
	if os.IsNotExist(err) {
		return removed, nil
	}
	if err != nil {
		return removed, err
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if now.Sub(info.ModTime()) < m.Retain {
			continue
		}
		dir := filepath.Join(runsDir, e.Name())
		for _, cache := range m.repoCaches() {
			_ = m.removeWorktree(ctx, cache, filepath.Join(dir, "workspace"))
		}
		if err := os.RemoveAll(dir); err == nil {
			removed++
		}
	}
	for _, cache := range m.repoCaches() {
		_, _ = m.git(ctx, cache, "worktree", "prune")
	}
	return removed, nil
}

func (m *Manager) repoCachePath(repo string) string {
	sum := sha256.Sum256([]byte(repo))
	return filepath.Join(m.Root, "repos", hex.EncodeToString(sum[:])[:16])
}

func (m *Manager) repoCaches() []string {
	dir := filepath.Join(m.Root, "repos")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	return out
}

func (m *Manager) removeWorktree(ctx context.Context, cache, dir string) error {
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		_, _ = m.git(ctx, cache, "worktree", "prune")
		return nil
	}
	if out, err := m.git(ctx, cache, "worktree", "remove", "--force", dir); err != nil {
		_, _ = m.git(ctx, cache, "worktree", "prune")
		if err := os.RemoveAll(dir); err != nil {
			return fmt.Errorf("remove %s: %w (git: %s)", dir, err, strings.TrimSpace(out))
		}
	}
	return nil
}

// ownerRepo matches a GitHub owner/name shorthand, as tasks name their
// repository.
var ownerRepo = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

// cloneSource says how to clone repo: a GitHub shorthand that is not a local
// directory goes through gh, which signs in and picks the protocol the user
// chose, or https when gh is missing; anything else goes to git as is.
func cloneSource(repo string, haveGH bool) (useGH bool, source string) {
	if !ownerRepo.MatchString(repo) {
		return false, repo
	}
	if info, err := os.Stat(repo); err == nil && info.IsDir() {
		return false, repo
	}
	if haveGH {
		return true, repo
	}
	return false, "https://github.com/" + repo + ".git"
}

// clone fills the cache only when it is done: half a clone would pass for a
// repository from then on.
func (m *Manager) clone(ctx context.Context, repo, cache string) error {
	part, err := os.MkdirTemp(filepath.Dir(cache), ".clone-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(part)
	into := filepath.Join(part, "repo")
	_, ghErr := exec.LookPath("gh")
	useGH, source := cloneSource(repo, ghErr == nil)
	var out string
	if useGH {
		out, err = run(ctx, "", "gh", "repo", "clone", source, into, "--", "--quiet")
	} else {
		out, err = m.git(ctx, "", "clone", "--quiet", "--", source, into)
	}
	if err != nil {
		return fmt.Errorf("clone %s: %w: %s", repo, err, strings.TrimSpace(out))
	}
	return os.Rename(into, cache)
}

func (m *Manager) git(ctx context.Context, dir string, args ...string) (string, error) {
	return run(ctx, dir, m.Git, args...)
}

// run ends with ctx, and so does all it started. Git's helpers hold its output
// open, and other runs wait for this one. Nobody is there to answer a prompt.
func run(ctx context.Context, dir, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never")
	sandbox.OwnGroup(cmd)
	cmd.WaitDelay = 5 * time.Second
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func shortID(id string) string {
	if len(id) <= 8 {
		return id
	}
	return id[len(id)-8:]
}
