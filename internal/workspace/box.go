package workspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

// Box is where an isolated run works. The agent gets a copy of the worktree,
// never the worktree itself: a git folder an agent wrote can name programs
// for git to run, and git on this side holds the user's credentials. What
// comes back is a bundle, which is only data.
type Box struct {
	Work string // the agent's copy, or the folder itself for runs without a repository
	Home string // the agent's home folder, kept between the turns of a session
	Tmp  string
	// Given is what the agent may only read.
	Given string
	// Copy changes when Work was copied anew: a process started in the old
	// copy cannot go on.
	Copy string
	// Kept is where the work of an earlier run went that never came back,
	// when this copy took its place.
	Kept string
	// Pending says the copy still holds an interrupted run's work.
	Pending bool

	root     string
	worktree string
}

type boxState struct {
	Worktree string `json:"worktree"`
	// Seen is the worktree as it was when both sides were last the same.
	Seen string `json:"seen"`
	// Start is the commit the copy was made from; both sides have it.
	Start string `json:"start"`
	Copy  string `json:"copy"`
	// Out: the copy may hold work that has not come back.
	Out bool `json:"out"`
}

// RunGit runs a shell script inside the walls, in the box's copy.
type RunGit func(ctx context.Context, script string) (string, error)

// Settings returns a file for sandbox rules, out of the agent's reach.
func (b *Box) Settings(name string) string { return filepath.Join(b.root, name+".json") }

func (m *Manager) box(dir string) (*Box, error) {
	sum := sha256.Sum256([]byte(dir))
	root := filepath.Join(m.Root, "isolated", hex.EncodeToString(sum[:])[:16])
	b := &Box{root: root, worktree: dir, Home: filepath.Join(root, "home"), Tmp: filepath.Join(root, "tmp"), Given: filepath.Join(root, "given")}
	for _, d := range []string{b.Home, b.Tmp, b.Given} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, err
		}
	}
	return b, b.Touch()
}

// Touch keeps GC off the box, which goes by its age.
func (b *Box) Touch() error {
	now := time.Now()
	return os.Chtimes(b.root, now, now)
}

// BoxFor returns a box around a folder used directly, for runs without a
// repository.
func (m *Manager) BoxFor(dir string) (*Box, error) {
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	home, _ := os.UserHomeDir()
	for _, private := range []string{home, m.Root} {
		p, err := filepath.EvalSymlinks(private)
		if err != nil {
			continue
		}
		if rel, err := filepath.Rel(real, p); err == nil && filepath.IsLocal(rel) {
			return nil, fmt.Errorf("%s holds more than a project; choose a folder of its own", dir)
		}
	}
	b, err := m.box(real)
	if err != nil {
		return nil, err
	}
	b.Work = real
	return b, b.save(boxState{Worktree: real})
}

// CopyOut returns a box with a copy of worktree. The copy is kept while the
// worktree stays as the last run left it, with whatever that run installed. A
// guest's does not say who the user is.
func (m *Manager) CopyOut(ctx context.Context, worktree string, guest bool) (*Box, error) {
	worktree, err := filepath.EvalSymlinks(worktree)
	if err != nil {
		return nil, err
	}
	b, err := m.box(worktree)
	if err != nil {
		return nil, err
	}
	b.Work = filepath.Join(b.root, "workspace")
	head, tree, err := m.look(ctx, worktree)
	if err != nil {
		return nil, err
	}
	seen := head + " " + tree
	state := b.load()
	if _, err := os.Stat(b.Work); err == nil && state.Seen == seen && state.Copy != "" {
		b.Copy, b.Pending = state.Copy, state.Out
		state.Out = true
		return b, b.save(state)
	}
	if state.Out {
		// An interrupted run's work, and the worktree changed since.
		if b.Kept, err = b.keep(state); err != nil {
			return nil, err
		}
	}

	start := head
	if clean, err := m.out(ctx, worktree, "rev-parse", head+"^{tree}"); err != nil {
		return nil, err
	} else if clean != tree {
		if start, err = m.out(ctx, worktree, "-c", "user.name=tandemesh", "-c", "user.email=tandemesh@localhost", "commit-tree", tree, "-p", head, "-m", "work in progress"); err != nil {
			return nil, err
		}
	}
	branch, err := m.out(ctx, worktree, "symbolic-ref", "--quiet", "--short", "HEAD")
	if err != nil {
		branch = "work"
	}
	steps := [][]string{
		{"init", "--quiet", "--template=", "-b", branch},
		{"fetch", "--quiet", worktree, start, "+refs/remotes/origin/*:refs/remotes/origin/*"},
		{"checkout", "--quiet", "--force", "-B", branch, start},
		{"reset", "--quiet", "--mixed", head},
	}
	if origin, err := m.out(ctx, worktree, "remote", "get-url", "origin"); err == nil && origin != "" {
		steps = append(steps, []string{"remote", "add", "origin", withoutPassword(origin)})
	}
	// The user's own settings are out of reach inside. Without theirs for line
	// ends, git there would take every file for changed.
	name, _ := m.out(ctx, worktree, "config", "user.name") // fails where it is not set
	email, _ := m.out(ctx, worktree, "config", "user.email")
	if guest || name == "" || email == "" {
		// Without any, an agent makes one up.
		name, email = "Tandemesh", "tandemesh@localhost"
	}
	steps = append(steps, []string{"config", "user.name", name}, []string{"config", "user.email", email})
	for _, key := range []string{"core.autocrlf", "core.eol"} {
		if value, err := m.out(ctx, worktree, "config", key); err == nil && value != "" {
			steps = append(steps, []string{"config", key, value})
		}
	}
	// Made out of the agent's reach and moved in when done: something an
	// earlier run left behind could still be writing to Work, and git must
	// not run here on what it writes.
	made := filepath.Join(b.root, "new")
	if err := os.RemoveAll(made); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(made, 0o700); err != nil {
		return nil, err
	}
	for _, args := range steps {
		if _, err := m.out(ctx, made, args...); err != nil {
			return nil, err
		}
	}
	if err := os.RemoveAll(b.Work); err != nil {
		return nil, err
	}
	if err := os.Rename(made, b.Work); err != nil {
		return nil, err
	}
	b.Copy = fmt.Sprint(time.Now().UnixNano())
	return b, b.save(boxState{Worktree: worktree, Seen: seen, Start: start, Copy: b.Copy, Out: true})
}

// keep moves the copy aside, for the user to look at until GC removes the
// box, and returns where it went.
func (b *Box) keep(state boxState) (string, error) {
	kept := filepath.Join(b.root, "kept-"+state.Copy)
	if err := os.Rename(b.Work, kept); errors.Is(err, os.ErrNotExist) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	state.Copy, state.Out = "", false
	return kept, b.save(state)
}

// Idle says the copy holds nothing the worktree lacks, as when the agent has
// not begun to work: a change of the worktree then leaves nothing to keep.
func (b *Box) Idle() error {
	state := b.load()
	state.Out = false
	return b.save(state)
}

// Setup returns the repository's own setup script, to run inside the walls
// when the copy is new; empty when it has none.
func (b *Box) Setup() string {
	if _, err := os.Stat(filepath.Join(b.root, "ready-"+b.Copy)); err == nil {
		return ""
	}
	return readSetupScript(b.Work)
}

// SetupDone keeps Setup from asking again for this copy.
func (b *Box) SetupDone() error {
	old, _ := filepath.Glob(filepath.Join(b.root, "ready-*"))
	for _, path := range old {
		_ = os.Remove(path) // only a marker of a copy that is gone
	}
	return os.WriteFile(filepath.Join(b.root, "ready-"+b.Copy), nil, 0o600)
}

// packScript commits what is there to a side ref and packs what the other
// side does not have. It runs inside the walls: the agent may have changed
// what git does here. It prints the branch's commit and the side ref's.
const packScript = `set -e
rm -f "$TMPDIR/pack.index" "$TMPDIR/back.bundle"
export GIT_INDEX_FILE="$TMPDIR/pack.index"
git read-tree HEAD
git add -A
tree=$(git write-tree)
head=$(git rev-parse HEAD)
all=$head
if [ "$tree" != "$(git rev-parse 'HEAD^{tree}')" ]; then
  all=$(git -c user.name=tandemesh -c user.email=tandemesh@localhost commit-tree "$tree" -p "$head" -m 'work in progress')
fi
git update-ref refs/tandemesh/head "$head"
git update-ref refs/tandemesh/all "$all"
if [ "$(git rev-list --count refs/tandemesh/head refs/tandemesh/all ^START)" != 0 ]; then
  git bundle create --quiet "$TMPDIR/back.bundle" refs/tandemesh/head refs/tandemesh/all ^START
fi
echo "$head $all"`

var commitID = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

// CopyBack brings the box's commits and uncommitted changes to its worktree.
// Everything run returns, and the bundle, is the agent's word: git checks
// each object, and only commits that came along or were here are taken.
func (m *Manager) CopyBack(ctx context.Context, b *Box, run RunGit) error {
	state := b.load()
	if !commitID.MatchString(state.Start) {
		return errors.New("the isolated copy was not made from this folder")
	}
	out, err := run(ctx, strings.ReplaceAll(packScript, "START", state.Start))
	if err != nil {
		return fmt.Errorf("pack the isolated copy: %w", err)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	ids := strings.Fields(lines[len(lines)-1])
	if len(ids) != 2 || !commitID.MatchString(ids[0]) || !commitID.MatchString(ids[1]) {
		return errors.New("the isolated copy did not say what changed")
	}

	refs := "refs/tandemesh/box/" + filepath.Base(b.root) + "/"
	defer func() {
		for _, name := range []string{"head", "all"} {
			_, _ = m.out(ctx, b.worktree, "update-ref", "-d", refs+name) // may never have been made
		}
	}()
	bundle := filepath.Join(b.root, "back.bundle")
	sent, err := takeFile(b.Tmp, "back.bundle", bundle)
	if err != nil {
		return err
	}
	if sent {
		defer os.Remove(bundle)
		if _, err := m.out(ctx, b.worktree, "-c", "fetch.fsckObjects=true", "fetch", "--quiet", "--no-tags", "--no-write-fetch-head", "--no-recurse-submodules",
			bundle, "+refs/tandemesh/*:"+refs+"*"); err != nil {
			return err
		}
	}
	for i, name := range []string{"head", "all"} {
		if got, err := m.out(ctx, b.worktree, "rev-parse", "--verify", "--quiet", refs+name); err == nil && got == ids[i] {
			continue
		}
		if _, err := m.out(ctx, b.worktree, "merge-base", "--is-ancestor", ids[i], state.Start); err != nil {
			return errors.New("the isolated copy named a commit it did not send")
		}
	}
	// As late as can be: the user may be working in the folder.
	head, tree, err := m.look(ctx, b.worktree)
	if err != nil {
		return err
	}
	clash := "the task's folder changed while the isolated run worked"
	if head+" "+tree == state.Seen {
		if clash, err = m.hidden(ctx, b.worktree, tree, ids[1]); err != nil {
			return err
		}
	}
	if clash != "" {
		kept, err := b.keep(state)
		if err != nil {
			return fmt.Errorf("%s, and its result could not be kept: %w", clash, err)
		}
		return fmt.Errorf("%s; its result is kept in %s for you to copy from, but do not run git or programs in there", clash, kept)
	}
	for _, args := range [][]string{
		// Known to git first, so files the agent removed go here too.
		{"add", "-A"},
		{"reset", "--quiet", "--hard", ids[1]},
		{"reset", "--quiet", "--mixed", ids[0]},
	} {
		if _, err := m.out(ctx, b.worktree, args...); err != nil {
			return err
		}
	}
	if head, tree, err = m.look(ctx, b.worktree); err != nil {
		return err
	}
	state.Seen, state.Out = head+" "+tree, false
	return b.save(state)
}

// hidden names a file that commit would add over one that git ignores here,
// such as a .env: git would replace it without a word.
func (m *Manager) hidden(ctx context.Context, dir, tree, commit string) (string, error) {
	changes, err := m.out(ctx, dir, "diff", "--name-status", "--no-renames", "-z", tree, commit)
	if err != nil {
		return "", err
	}
	fields := strings.Split(strings.TrimSuffix(changes, "\x00"), "\x00")
	var added []string
	removed := map[string]bool{} // in lower case: a.txt may become A.txt on a Mac
	for i := 0; i+1 < len(fields); i += 2 {
		switch fields[i] {
		case "A":
			added = append(added, fields[i+1])
		case "D":
			// Its folders too: a file may take the place of one.
			for path := strings.ToLower(fields[i+1]); path != "."; path = filepath.Dir(path) {
				removed[path] = true
			}
		}
	}
	for _, path := range added {
		_, err := os.Lstat(filepath.Join(dir, path))
		if errors.Is(err, os.ErrNotExist) || removed[strings.ToLower(path)] {
			continue
		}
		covered := false
		for parent := filepath.Dir(strings.ToLower(path)); parent != "."; parent = filepath.Dir(parent) {
			covered = covered || removed[parent] && err != nil
		}
		if !covered {
			return fmt.Sprintf("the isolated run added %s, which already exists here and is ignored by git", path), nil
		}
	}
	return "", nil
}

// takeFile copies a file the agent made out of its reach, so that what git
// reads is what was checked: put a repository in its place and git would run
// there. It reports false when there is no such file.
func takeFile(dir, name, dst string) (bool, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return false, err
	}
	defer root.Close()
	// A pipe would block the open otherwise.
	src, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer src.Close()
	if info, err := src.Stat(); err != nil || !info.Mode().IsRegular() {
		return false, errors.New("the isolated copy sent something other than a bundle")
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return false, err
	}
	_, err = io.Copy(out, src)
	return true, errors.Join(err, out.Close())
}

// look returns a worktree's commit and a tree of everything in it, ignored
// files aside.
func (m *Manager) look(ctx context.Context, dir string) (head, tree string, err error) {
	if head, err = m.out(ctx, dir, "rev-parse", "--verify", "HEAD"); err != nil {
		return "", "", err
	}
	tmp, err := os.MkdirTemp("", "tandemesh-look-")
	if err != nil {
		return "", "", err
	}
	defer os.RemoveAll(tmp)
	index := "GIT_INDEX_FILE=" + filepath.Join(tmp, "index")
	for _, args := range [][]string{{"read-tree", head}, {"add", "-A"}, {"write-tree"}} {
		if tree, err = m.outEnv(ctx, dir, []string{index}, args...); err != nil {
			return "", "", err
		}
	}
	return head, tree, nil
}

func (m *Manager) out(ctx context.Context, dir string, args ...string) (string, error) {
	return m.outEnv(ctx, dir, nil, args...)
}

func (m *Manager) outEnv(ctx context.Context, dir string, env []string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, m.Git, args...)
	cmd.Dir = dir
	// Large files stay pointers on both sides.
	cmd.Env = append(append(os.Environ(), "GIT_LFS_SKIP_SMUDGE=1"), env...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(string(out)), nil
}

// withoutPassword drops the name and password a remote's address may carry.
func withoutPassword(remote string) string {
	u, err := url.Parse(remote)
	if err != nil || u.User == nil || u.Scheme == "ssh" {
		return remote
	}
	u.User = nil
	return u.String()
}

func (b *Box) load() boxState {
	var state boxState
	if raw, err := os.ReadFile(filepath.Join(b.root, "state.json")); err == nil {
		_ = json.Unmarshal(raw, &state) // unreadable counts as never copied
	}
	return state
}

func (b *Box) save(state boxState) error {
	raw, err := json.Marshal(state)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(b.root, "state.json"), raw, 0o600)
}

// gcBoxes removes boxes whose folder is gone or that were not used lately.
func (m *Manager) gcBoxes(now time.Time) int {
	root := filepath.Join(m.Root, "isolated")
	entries, err := os.ReadDir(root)
	if err != nil {
		return 0
	}
	removed := 0
	for _, e := range entries {
		b := &Box{root: filepath.Join(root, e.Name())}
		info, err := e.Info()
		if err != nil || !e.IsDir() {
			continue
		}
		_, gone := os.Stat(b.load().Worktree)
		if now.Sub(info.ModTime()) < m.Retain && !errors.Is(gone, os.ErrNotExist) {
			continue
		}
		if os.RemoveAll(b.root) == nil {
			removed++
		}
	}
	return removed
}
