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
	// files: only files go back, for a folder the user works in. Its
	// commits and what is staged there stay as they are.
	files bool
	// shadow is the git folder kept for a folder without one.
	shadow string
	unlock func()
}

// Release lets the next run have a copy that runs share.
func (b *Box) Release() {
	if b.unlock != nil {
		b.unlock()
		b.unlock = nil
	}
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
	real, err := m.projectFolder(dir)
	if err != nil {
		return nil, err
	}
	b, err := m.box(real)
	if err != nil {
		return nil, err
	}
	b.Work = real
	return b, b.save(boxState{Worktree: real})
}

// projectFolder resolves dir and refuses one that holds the user's home.
func (m *Manager) projectFolder(dir string) (string, error) {
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	home, _ := os.UserHomeDir()
	for _, private := range []string{home, m.Root} {
		p, err := filepath.EvalSymlinks(private)
		if err != nil {
			continue
		}
		if rel, err := filepath.Rel(real, p); err == nil && filepath.IsLocal(rel) {
			return "", fmt.Errorf("%s holds more than a project; choose a folder of its own", dir)
		}
	}
	return real, nil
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
	return m.copyOut(ctx, b, guest)
}

func (m *Manager) copyOut(ctx context.Context, b *Box, guest bool) (*Box, error) {
	b.Work = filepath.Join(b.root, "workspace")
	head, tree, err := m.look(ctx, b)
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
	if clean, err := m.at(ctx, b, nil, "rev-parse", head+"^{tree}"); err != nil {
		return nil, err
	} else if clean != tree {
		if start, err = m.at(ctx, b, nil, "-c", "user.name=tandemesh", "-c", "user.email=tandemesh@localhost", "commit-tree", tree, "-p", head, "-m", "work in progress"); err != nil {
			return nil, err
		}
	}
	branch, err := m.at(ctx, b, nil, "symbolic-ref", "--quiet", "--short", "HEAD")
	if err != nil {
		branch = "work"
	}
	from := b.worktree
	if b.shadow != "" {
		from = b.shadow
	}
	steps := [][]string{
		{"fetch", "--quiet", from, start, "+refs/remotes/origin/*:refs/remotes/origin/*"},
		{"checkout", "--quiet", "--force", "-B", branch, start},
	}
	if b.shadow == "" {
		steps = append(steps, []string{"reset", "--quiet", "--mixed", head})
	}
	if origin, err := m.at(ctx, b, nil, "remote", "get-url", "origin"); err == nil && origin != "" {
		steps = append(steps, []string{"remote", "add", "origin", withoutPassword(origin)})
	}
	// The user's own settings are out of reach inside. Without theirs for line
	// ends, git there would take every file for changed.
	name, _ := m.at(ctx, b, nil, "config", "user.name") // fails where it is not set
	email, _ := m.at(ctx, b, nil, "config", "user.email")
	if guest || name == "" || email == "" {
		// Without any, an agent makes one up.
		name, email = "Tandemesh", "tandemesh@localhost"
	}
	steps = append(steps, []string{"config", "user.name", name}, []string{"config", "user.email", email})
	for _, key := range []string{"core.autocrlf", "core.eol", "core.longpaths"} {
		if value, err := m.at(ctx, b, nil, "config", key); err == nil && value != "" {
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
	if _, err := m.out(ctx, made, "init", "--quiet", "--template=", "-b", branch); err != nil {
		return nil, err
	}
	if b.shadow != "" {
		if err := asIs(filepath.Join(made, ".git")); err != nil {
			return nil, err
		}
		if _, err := m.out(ctx, made, "config", "core.longpaths", "true"); err != nil {
			return nil, err
		}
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
	return b, b.save(boxState{Worktree: b.worktree, Seen: seen, Start: start, Copy: b.Copy, Out: true})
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
` + packTracked + `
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

const (
	packTracked = `git read-tree HEAD
git add -A`
	// packAll takes what a folder without git holds: also ignored files, and
	// those of repositories in it, but never a .git. The list is made first,
	// as files missing from it would count as removed.
	packAll = `find . -iname .git -prune -o \( -type f -o -type l \) -print0 > "$TMPDIR/pack.files"
git read-tree --empty
git update-index --add -z --stdin < "$TMPDIR/pack.files"`
)

var commitID = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

// CopyBack brings the box's commits and uncommitted changes to its worktree.
// Everything run returns, and the bundle, is the agent's word: git checks
// each object, and only commits that came along or were here are taken.
func (m *Manager) CopyBack(ctx context.Context, b *Box, run RunGit) error {
	state := b.load()
	if !commitID.MatchString(state.Start) {
		return errors.New("the isolated copy was not made from this folder")
	}
	if state.Copy != b.Copy {
		return errors.New("the isolated copy is not this run's any more")
	}
	script := packScript
	if b.shadow != "" {
		script = strings.Replace(script, packTracked, packAll, 1)
	}
	out, err := run(ctx, strings.ReplaceAll(script, "START", state.Start))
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
			_, _ = m.at(ctx, b, nil, "update-ref", "-d", refs+name) // may never have been made
		}
	}()
	bundle := filepath.Join(b.root, "back.bundle")
	sent, err := takeFile(b.Tmp, "back.bundle", bundle)
	if err != nil {
		return err
	}
	if sent {
		defer os.Remove(bundle)
		if _, err := m.at(ctx, b, nil, "-c", "fetch.fsckObjects=true", "fetch", "--quiet", "--no-tags", "--no-write-fetch-head", "--no-recurse-submodules",
			bundle, "+refs/tandemesh/*:"+refs+"*"); err != nil {
			return err
		}
	}
	for i, name := range []string{"head", "all"} {
		if got, err := m.at(ctx, b, nil, "rev-parse", "--verify", "--quiet", refs+name); err == nil && got == ids[i] {
			continue
		}
		if _, err := m.at(ctx, b, nil, "merge-base", "--is-ancestor", ids[i], state.Start); err != nil {
			return errors.New("the isolated copy named a commit it did not send")
		}
	}
	// As late as can be: the user may be working in the folder.
	tmp, err := os.MkdirTemp("", "tandemesh-back-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	index := "GIT_INDEX_FILE=" + filepath.Join(tmp, "index")
	head, tree, err := m.snapshot(ctx, b, index)
	if err != nil {
		return err
	}
	clash := "the task's folder changed while the isolated run worked"
	if head+" "+tree == state.Seen {
		if clash, err = m.hidden(ctx, b, tree, ids[1]); err != nil {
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
	if b.files {
		// Git stops, with nothing changed, at a file saved since the look.
		if _, err := m.at(ctx, b, []string{index}, "read-tree", "-m", "-u", tree, ids[1]); err != nil {
			return err
		}
		if head, tree, err = m.look(ctx, b); err != nil {
			return err
		}
		state.Seen, state.Out = head+" "+tree, false
		return b.save(state)
	}
	for _, args := range [][]string{
		// Known to git first, so files the agent removed go here too.
		{"add", "-A"},
		{"reset", "--quiet", "--hard", ids[1]},
		{"reset", "--quiet", "--mixed", ids[0]},
	} {
		if _, err := m.at(ctx, b, nil, args...); err != nil {
			return err
		}
	}
	if head, tree, err = m.look(ctx, b); err != nil {
		return err
	}
	state.Seen, state.Out = head+" "+tree, false
	return b.save(state)
}

// hidden names a file that commit would add over one that git ignores here,
// such as a .env: git would replace it without a word.
func (m *Manager) hidden(ctx context.Context, b *Box, tree, commit string) (string, error) {
	changes, err := m.at(ctx, b, nil, "diff", "--name-status", "--no-renames", "-z", tree, commit)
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
		at := filepath.Join(b.worktree, path)
		info, err := os.Lstat(at)
		if err == nil && info.IsDir() && holdsGit(at) {
			return fmt.Sprintf("the isolated run put a file in place of %s, which holds a Git repository", path), nil
		}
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
// files aside where the user has a repository.
func (m *Manager) look(ctx context.Context, b *Box) (head, tree string, err error) {
	tmp, err := os.MkdirTemp("", "tandemesh-look-")
	if err != nil {
		return "", "", err
	}
	defer os.RemoveAll(tmp)
	return m.snapshot(ctx, b, "GIT_INDEX_FILE="+filepath.Join(tmp, "index"))
}

// snapshot is look with an index of its own, which then holds the tree.
func (m *Manager) snapshot(ctx context.Context, b *Box, index string) (head, tree string, err error) {
	if head, err = m.at(ctx, b, nil, "rev-parse", "--verify", "HEAD"); err != nil {
		return "", "", err
	}
	if b.shadow != "" {
		files, _, err := plainFiles(b.worktree)
		if err != nil {
			return "", "", err
		}
		if _, err := m.run(ctx, b.worktree, append(b.env(), index), strings.NewReader(files), "update-index", "--add", "--remove", "-z", "--stdin"); err != nil {
			return "", "", err
		}
	} else {
		for _, args := range [][]string{{"read-tree", head}, {"add", "-A"}} {
			if _, err := m.at(ctx, b, []string{index}, args...); err != nil {
				return "", "", err
			}
		}
	}
	tree, err = m.at(ctx, b, []string{index}, "write-tree")
	return head, tree, err
}

// env points git to the box's own git folder where the worktree has none.
func (b *Box) env() []string {
	if b.shadow == "" {
		return nil
	}
	return []string{"GIT_DIR=" + filepath.Join(b.shadow, ".git"), "GIT_WORK_TREE=" + b.worktree}
}

// at runs git on this side's folder.
func (m *Manager) at(ctx context.Context, b *Box, env []string, args ...string) (string, error) {
	return m.run(ctx, b.worktree, append(b.env(), env...), nil, args...)
}

func (m *Manager) out(ctx context.Context, dir string, args ...string) (string, error) {
	return m.run(ctx, dir, nil, nil, args...)
}

func (m *Manager) run(ctx context.Context, dir string, env []string, stdin io.Reader, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, m.Git, args...)
	cmd.Dir, cmd.Stdin = dir, stdin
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
