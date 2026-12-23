package workspace

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func gitBin(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("TANDEMESH_GIT"); p != "" {
		return p
	}
	p, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not available; set TANDEMESH_GIT to run this test")
	}
	return p
}

func initRepo(t *testing.T, git, dir string) {
	t.Helper()
	cmds := [][]string{
		{"init", "-b", "main"},
		{"config", "user.name", "Test"},
		{"config", "user.email", "test@example.com"},
	}
	for _, args := range cmds {
		cmd := exec.Command(git, args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "."}, {"commit", "-m", "init"}} {
		cmd := exec.Command(git, args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
}

func TestPrepareAndCleanup(t *testing.T) {
	git := gitBin(t)
	source := t.TempDir()
	initRepo(t, git, source)

	root := t.TempDir()
	m := New(filepath.Join(root, "data"), git, time.Hour, nil)

	ws, err := m.Prepare(context.Background(), Request{
		RunID: "run_01ABCDEF",
		Repo:  source,
		Base:  "main",
	})
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	if !strings.HasPrefix(ws.Branch, "tandemesh/") {
		t.Fatalf("branch = %q", ws.Branch)
	}
	if _, err := os.Stat(filepath.Join(ws.Dir, "README.md")); err != nil {
		t.Fatalf("worktree missing file: %v", err)
	}

	// A second run gets a different worktree on a different branch.
	ws2, err := m.Prepare(context.Background(), Request{
		RunID: "run_02ABCDEF",
		Repo:  source,
		Base:  "main",
	})
	if err != nil {
		t.Fatalf("second prepare: %v", err)
	}
	if ws2.Dir == ws.Dir {
		t.Fatal("runs share a worktree")
	}
	if ws2.Branch == ws.Branch {
		t.Fatal("runs share a branch")
	}

	if err := m.Cleanup(context.Background(), "run_01ABCDEF"); err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	if _, err := os.Stat(ws.Dir); !os.IsNotExist(err) {
		t.Fatalf("worktree still exists: %v", err)
	}
}

func TestPrepareRejectsBadRunID(t *testing.T) {
	m := New(t.TempDir(), "git", time.Hour, nil)
	if _, err := m.Prepare(context.Background(), Request{RunID: "../escape", Repo: "x"}); err == nil {
		t.Fatal("invalid run id accepted")
	}
}

func TestPrepareSessionReusesWorktree(t *testing.T) {
	git := gitBin(t)
	source := t.TempDir()
	initRepo(t, git, source)

	m := New(filepath.Join(t.TempDir(), "data"), git, time.Hour, nil)
	first, err := m.PrepareSession(context.Background(), Request{
		RunID: "ses_01ABCDEF", Repo: source, Base: "main",
	})
	if err != nil {
		t.Fatalf("prepare session: %v", err)
	}
	second, err := m.PrepareSession(context.Background(), Request{
		RunID: "ses_01ABCDEF", Repo: source, Base: "main", Branch: "tandemesh/later-run",
	})
	if err != nil {
		t.Fatalf("prepare session again: %v", err)
	}
	if first.Dir != second.Dir || first.Branch != second.Branch {
		t.Fatalf("session worktree changed: %+v %+v", first, second)
	}
	if _, err := os.Stat(filepath.Join(first.Dir, "README.md")); err != nil {
		t.Fatalf("session worktree missing file: %v", err)
	}
}

func TestCloneSourceResolvesGitHubShorthand(t *testing.T) {
	local := t.TempDir()
	for _, tc := range []struct {
		repo   string
		haveGH bool
		useGH  bool
		source string
	}{
		{"acme/api", true, true, "acme/api"},
		{"acme/api", false, false, "https://github.com/acme/api.git"},
		{"https://gitlab.com/acme/api.git", true, false, "https://gitlab.com/acme/api.git"},
		{"git@github.com:acme/api.git", true, false, "git@github.com:acme/api.git"},
		{local, true, false, local},
	} {
		useGH, source := cloneSource(tc.repo, tc.haveGH)
		if useGH != tc.useGH || source != tc.source {
			t.Errorf("cloneSource(%q, %v) = %v %q", tc.repo, tc.haveGH, useGH, source)
		}
	}
}

// A group's work moves between machines through its branch: each machine
// starts from what the previous one pushed, and a machine coming back to
// a session it worked in before takes the newer branch over.
func TestHandedOverWorkMovesBetweenMachines(t *testing.T) {
	git := gitBin(t)
	source := t.TempDir()
	initRepo(t, git, source)
	ctx := context.Background()
	run := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command(git, args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	commitAndPush := func(dir, file string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, file), []byte(file+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		run(dir, "add", "-A")
		run(dir, "-c", "user.name=T", "-c", "user.email=t@example.com", "commit", "-m", file)
		run(dir, "push", "-u", "origin", "HEAD")
	}
	const branch = "tandemesh/grp1"
	machineA := New(filepath.Join(t.TempDir(), "a"), git, time.Hour, nil)
	machineB := New(filepath.Join(t.TempDir(), "b"), git, time.Hour, nil)

	a, err := machineA.PrepareSession(ctx, Request{RunID: "ses_A", Repo: source, Base: "main", Branch: branch})
	if err != nil {
		t.Fatal(err)
	}
	commitAndPush(a.Dir, "a.txt")

	b, err := machineB.Prepare(ctx, Request{RunID: "run_B", Repo: source, Base: "origin/" + branch, Branch: branch})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(b.Dir, "a.txt")); err != nil {
		t.Fatalf("machine B lacks the handed-over work: %v", err)
	}
	commitAndPush(b.Dir, "b.txt")

	back, err := machineA.PrepareSession(ctx, Request{RunID: "ses_A", Repo: source, Base: "origin/" + branch, Branch: branch})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(back.Dir, "b.txt")); err != nil {
		t.Fatalf("machine A did not take the newer branch over: %v", err)
	}

	// The work comes back to machine A in a new run while its first
	// session still holds the branch.
	commitAndPush(back.Dir, "a2.txt")
	if _, err := machineB.Prepare(ctx, Request{RunID: "run_B2", Repo: source, Base: "origin/" + branch, Branch: branch}); err != nil {
		t.Fatal(err)
	}
	again, err := machineA.Prepare(ctx, Request{RunID: "run_A2", Repo: source, Base: "origin/" + branch, Branch: branch})
	if err != nil {
		t.Fatalf("a new run on machine A could not take the branch over: %v", err)
	}
	if _, err := os.Stat(filepath.Join(again.Dir, "a2.txt")); err != nil {
		t.Fatalf("machine A's new run lacks the work: %v", err)
	}
	if _, err := os.Stat(filepath.Join(back.Dir, "a2.txt")); err != nil {
		t.Fatalf("the released worktree lost its files: %v", err)
	}

	if _, err := machineB.Prepare(ctx, Request{RunID: "run_C", Repo: source, Base: "origin/tandemesh/missing", Branch: "x"}); err == nil {
		t.Fatal("a missing handed-over branch fell back to the default branch")
	}
}

// The cache is cloned once; a later run must see what was merged since.
func TestPrepareStartsFromTheRemoteBranch(t *testing.T) {
	git := gitBin(t)
	ctx := context.Background()
	source := t.TempDir()
	initRepo(t, git, source)
	m := New(t.TempDir(), git, time.Hour, nil)
	if _, err := m.Prepare(ctx, Request{RunID: "run_one", Repo: source, Base: "main"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "merged.txt"), []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "."}, {"commit", "-m", "merged"}} {
		if out, err := m.git(ctx, source, args...); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	for _, base := range []string{"main", "no-such-branch"} {
		ws, err := m.Prepare(ctx, Request{RunID: "run_" + base, Repo: source, Base: base})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(ws.Dir, "merged.txt")); err != nil {
			t.Fatalf("base %s: the run started from the stale cache: %v", base, err)
		}
	}
}

func TestPullRequestHeadIsCheckedOut(t *testing.T) {
	git := gitBin(t)
	ctx := context.Background()
	source := t.TempDir()
	initRepo(t, git, source)
	m := New(t.TempDir(), git, time.Hour, nil)
	// What a fork pushed is on the remote under refs/pull only.
	for _, args := range [][]string{
		{"checkout", "--quiet", "-b", "tmp"}, {"commit", "--quiet", "--allow-empty", "-m", "from a fork"},
		{"update-ref", "refs/pull/7/head", "HEAD"}, {"checkout", "--quiet", "main"}, {"branch", "-D", "tmp"},
	} {
		if out, err := m.git(ctx, source, args...); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	for _, id := range []string{"run_1", "run_2"} {
		ws, err := m.Prepare(ctx, Request{RunID: id, Repo: source, Base: "origin/pull/7/head"})
		if err != nil {
			t.Fatal(err)
		}
		if out, _ := m.git(ctx, ws.Dir, "log", "-1", "--format=%s"); strings.TrimSpace(out) != "from a fork" {
			t.Fatalf("head = %q", out)
		}
	}
	if _, err := m.Prepare(ctx, Request{RunID: "run_3", Repo: source, Base: "origin/pull/8/head"}); err == nil {
		t.Fatal("a missing pull request fell back to the default branch")
	}
}

// A second run on a pull request must not drop what the first left there.
func TestSessionKeepsWorkNotPushedYet(t *testing.T) {
	git := gitBin(t)
	ctx := context.Background()
	source := t.TempDir()
	initRepo(t, git, source)
	m := New(t.TempDir(), git, time.Hour, nil)
	run := func(dir string, args ...string) string {
		t.Helper()
		out, err := m.git(ctx, dir, append([]string{"-c", "user.name=T", "-c", "user.email=t@e.st"}, args...)...)
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return out
	}
	run(source, "branch", "fix")
	req := Request{RunID: "ses_1", Repo: source, Base: "origin/fix", Branch: "fix"}
	prepare := func() *Workspace {
		t.Helper()
		ws, err := m.PrepareSession(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		return ws
	}
	ws := prepare()
	run(ws.Dir, "config", "user.name", "T")
	run(ws.Dir, "config", "user.email", "t@e.st")
	draft := filepath.Join(ws.Dir, "draft.txt")
	if err := os.WriteFile(draft, []byte("wip\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(ws.Dir, "commit", "--allow-empty", "-m", "not pushed")
	prepare()
	if _, err := os.Stat(draft); err != nil {
		t.Fatalf("uncommitted work was dropped: %v", err)
	}
	if out := run(ws.Dir, "log", "-1", "--format=%s"); strings.TrimSpace(out) != "not pushed" {
		t.Fatalf("the commit was dropped: %q", out)
	}
	// Someone pushed to the branch: the session takes it, its draft put aside.
	run(source, "checkout", "--quiet", "fix")
	run(source, "commit", "--allow-empty", "-m", "by a person")
	prepare()
	if out := run(ws.Dir, "log", "-1", "--format=%s"); strings.TrimSpace(out) != "by a person" {
		t.Fatalf("head = %q", out)
	}
	if out := run(ws.Dir, "stash", "list"); !strings.Contains(out, "before taking over") {
		t.Fatalf("the draft was not put aside: %q", out)
	}
}
