package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func diffRepo(t *testing.T) (string, func(args ...string) string) {
	t.Helper()
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	git("init", "-q", "-b", "main")
	writeFile(t, dir, ".gitignore", "ignored.txt\n")
	writeFile(t, dir, "kept.txt", "hello\n")
	writeFile(t, dir, "gone.txt", "bye\n")
	git("add", ".")
	git("commit", "-qm", "init")
	git("checkout", "-q", "-b", "work")
	return dir, git
}

func writeFile(t *testing.T, dir, name, text string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCaptureDiffHasEveryChange(t *testing.T) {
	dir, git := diffRepo(t)
	writeFile(t, dir, "committed.txt", "committed\n")
	git("add", ".")
	git("commit", "-qm", "work")
	writeFile(t, dir, "staged.txt", "staged\n")
	git("add", "staged.txt")
	writeFile(t, dir, "kept.txt", "hello\nedited\n")
	writeFile(t, dir, "new/created.txt", "created\n")
	writeFile(t, dir, "ignored.txt", "secret\n")
	if err := os.Remove(filepath.Join(dir, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	before := git("status", "--porcelain")

	diff, truncated := captureDiff(t.Context(), dir, "main")
	if truncated {
		t.Fatal("small diff reported as truncated")
	}
	for _, want := range []string{"+committed\n", "+staged\n", "+edited\n", "+++ b/new/created.txt\n@@ -0,0 +1 @@\n+created", "-bye\n"} {
		if !strings.Contains(diff+"\n", want) {
			t.Errorf("diff lacks %q:\n%s", want, diff)
		}
	}
	if strings.Contains(diff, "secret") {
		t.Errorf("diff has an ignored file:\n%s", diff)
	}
	if after := git("status", "--porcelain"); after != before {
		t.Errorf("worktree status changed from\n%s\nto\n%s", before, after)
	}
}

func TestCaptureDiffIsEmptyWithoutChanges(t *testing.T) {
	dir, _ := diffRepo(t)
	if diff, truncated := captureDiff(t.Context(), dir, "main"); diff != "" || truncated {
		t.Fatalf("diff = %q, truncated = %v", diff, truncated)
	}
}

func TestCaptureDiffCutsALargeDiff(t *testing.T) {
	dir, _ := diffRepo(t)
	writeFile(t, dir, "large.txt", strings.Repeat("a line of generated text\n", 2*maxDiff/25))
	diff, truncated := captureDiff(t.Context(), dir, "main")
	if !truncated || len(diff) > maxDiff+100 {
		t.Fatalf("truncated = %v, length = %d", truncated, len(diff))
	}
}

func TestCaptureDiffOfABranchOnlyTheRemoteHas(t *testing.T) {
	origin, git := diffRepo(t)
	git("branch", "develop")
	clone := filepath.Join(t.TempDir(), "clone")
	git("clone", "-q", origin, clone)
	git("-C", clone, "checkout", "-q", "-b", "change", "origin/develop")
	writeFile(t, clone, "new.txt", "new\n")
	git("-C", clone, "add", ".")
	git("-C", clone, "-c", "user.name=A", "-c", "user.email=a@example.com", "commit", "-qm", "work")
	if diff, _ := captureDiff(t.Context(), clone, "develop"); !strings.Contains(diff, "new.txt") {
		t.Fatalf("the commit is missing: %q", diff)
	}
}
