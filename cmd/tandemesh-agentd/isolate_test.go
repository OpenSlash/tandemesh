package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/sandbox"
	"github.com/OpenSlash/tandemesh/internal/workspace"
)

// isolationRoot is a data folder with the real sandbox in it, or skips:
// tests must not download it.
func isolationRoot(t *testing.T) *workspace.Manager {
	t.Helper()
	tool := os.Getenv("TANDEMESH_TEST_SANDBOX")
	if _, err := os.Stat(filepath.Join(tool, sandbox.Version, "node_modules")); tool == "" || err != nil {
		t.Skip("set TANDEMESH_TEST_SANDBOX to a folder agentd installed the sandbox in, <data dir>/sandbox")
	}
	root := t.TempDir()
	if err := os.Symlink(tool, filepath.Join(root, "sandbox")); err != nil {
		t.Fatal(err)
	}
	return workspace.New(root, "", time.Hour, nil)
}

func gitRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"config", "user.name", "T"}, {"config", "user.email", "t@example.com"}, {"add", "."}, {"commit", "-qm", "init", "--allow-empty"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	return dir
}

func TestIsolatedWorkComesBackToTheWorktree(t *testing.T) {
	mgr := isolationRoot(t)
	ctx := context.Background()
	repo := gitRepo(t, map[string]string{"a.txt": "a\n", "tandemesh.yaml": "scripts:\n  setup: echo ran > setup.log\n"})
	ws, err := mgr.Prepare(ctx, workspace.Request{RunID: "run_1", Repo: repo, Bare: true})
	if err != nil {
		t.Fatal(err)
	}
	w, err := raiseWalls(ctx, &domain.Isolation{}, true, ws.Dir, mgr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.sh(ctx, w.rules, "test -f setup.log && echo b >> a.txt && git commit -qam change && echo c > c.txt"); err != nil {
		t.Fatal(err)
	}
	if out, err := w.sh(ctx, w.rules, "cat '"+filepath.ToSlash(ws.Dir)+"/a.txt'"); err == nil {
		t.Fatalf("reached the worktree itself: %s", out)
	}
	if err := w.bringBack(ctx, mgr); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("git", "-C", ws.Dir, "log", "-1", "--format=%s").Output()
	if err != nil || strings.TrimSpace(string(out)) != "change" {
		t.Fatalf("%s %v", out, err)
	}
	if raw, err := os.ReadFile(filepath.Join(ws.Dir, "c.txt")); err != nil || string(raw) != "c\n" {
		t.Fatalf("%s %v", raw, err)
	}
}

func TestIsolatedFolderComesBackWithoutGitFolders(t *testing.T) {
	mgr := isolationRoot(t)
	ctx := context.Background()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w, err := raiseWalls(ctx, &domain.Isolation{}, false, dir, mgr)
	if err != nil {
		t.Fatal(err)
	}
	// Where the agent works in the folder itself, making one fails.
	if _, err := w.sh(ctx, w.rules, "echo b >> a.txt && mkdir -p sub && echo c > sub/c.txt && { git init -q sub || true; }"); err != nil {
		t.Fatal(err)
	}
	if err := w.bringBack(ctx, mgr); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"a.txt": "a\nb\n", "sub/c.txt": "c\n"} {
		if raw, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(raw) != want {
			t.Errorf("%s: %q %v", name, raw, err)
		}
	}
	for _, name := range []string{".git", "sub/.git/config"} {
		if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
			t.Errorf("%s came back", name)
		}
	}
}

func TestIsolatedFolderKeepsItsGitFolders(t *testing.T) {
	if !sandbox.GuardsPatterns() {
		t.Skip("the agent works in a copy here")
	}
	mgr := isolationRoot(t)
	ctx := context.Background()
	dir := gitRepo(t, map[string]string{"a.txt": "a\n"})
	sub := filepath.Join(dir, "sub")
	if out, err := exec.Command("git", "init", "-q", sub).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	for _, name := range []string{"made", "there"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	w, err := raiseWalls(ctx, &domain.Isolation{}, false, dir, mgr)
	if err != nil {
		t.Fatal(err)
	}
	for script, works := range map[string]bool{
		"echo b > a.txt && echo c > sub/c.txt":        true,
		"echo ../x > .git/commondir":                  false,
		"echo ../x > sub/.git/commondir":              false,
		"mv .git other":                               false,
		"mkdir new && echo 'gitdir: ../x' > new/.git": false,
		"mv made there/.git":                          false,
	} {
		if out, err := w.sh(ctx, w.rules, script); (err == nil) != works {
			t.Errorf("%s: %v %s", script, err, out)
		}
	}
}
