package gitops

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
)

func TestDirectWorktreeIsolation(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "source repo")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	git(t, root, "init", "-b", "source")
	dir := filepath.Join(root, "应用 1")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	changeFile(t, dir, "a", "original")
	git(t, root, "add", ".")
	git(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgSign=false", "commit", "-m", "initial")
	changeFile(t, dir, "a", "local edit")
	git(t, root, "add", ".")
	changeFile(t, dir, "private", "untracked")
	svc := &Service{Git: "git"}
	seen := map[string]bool{}
	for _, source := range []string{dir, dir, root} {
		cwd, err := svc.DirectWorktree(t.Context(), source)
		if err != nil {
			t.Fatal(err)
		}
		got := readChanges(t, cwd, "")
		if len(got.Files) != 0 || !strings.HasPrefix(got.Branch, "tandemesh/direct-") || seen[got.Branch] {
			t.Fatalf("unexpected checkout: %+v", got)
		}
		seen[got.Branch] = true
		if source == root {
			cwd = filepath.Join(cwd, filepath.Base(dir))
		}
		if data, err := os.ReadFile(filepath.Join(cwd, "a")); err != nil || string(data) != "original" {
			t.Fatalf("checkout %q: %v", data, err)
		}
		changeFile(t, cwd, "a", "agent edit")
	}
	if data, err := os.ReadFile(filepath.Join(dir, "a")); err != nil || string(data) != "local edit" {
		t.Fatalf("source %q: %v", data, err)
	}
	if got := readChanges(t, root, ""); got.Branch != "source" || len(got.Files) != 2 {
		t.Fatalf("source: %+v", got)
	}
}
func TestDirectWorktreeNoFallback(t *testing.T) {
	svc := &Service{Git: "git"}
	for _, source := range []string{"", "relative", t.TempDir(), changesRepo(t)} {
		if cwd, err := svc.DirectWorktree(t.Context(), source); err == nil || cwd != "" {
			t.Fatalf("unexpected checkout %q: %v", cwd, err)
		}
	}
}

func TestDirectWorktreeParallel(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "repo")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	git(t, root, "init", "-b", "main")
	git(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgSign=false", "commit", "--allow-empty", "-m", "initial")
	linked := filepath.Join(parent, "linked")
	git(t, root, "worktree", "add", "--detach", linked, "HEAD")
	type result struct {
		dir string
		err error
	}
	const n = 8
	results := make(chan result, n)
	for i := range n {
		go func() {
			source := []string{root, linked}[i%2]
			dir, err := (&Service{Git: "git"}).DirectWorktree(t.Context(), source)
			results <- result{dir, err}
		}()
	}
	seen := map[string]bool{}
	for range n {
		got := <-results
		if got.err != nil || got.dir == "" || seen[got.dir] {
			t.Errorf("checkout %q: %v", got.dir, got.err)
		}
		seen[got.dir] = true
	}
}

func TestDirectWorktreeWaitCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		unlock, err := lockDirectAdd(t.Context(), "busy")
		if err != nil {
			t.Fatal(err)
		}
		defer unlock()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		result := make(chan error, 1)
		go func() {
			release, err := lockDirectAdd(ctx, "busy")
			if release != nil {
				release()
			}
			result <- err
		}()
		synctest.Wait()
		other, err := lockDirectAdd(t.Context(), "other")
		if err != nil {
			t.Fatal(err)
		}
		other()
		cancel()
		if err := <-result; !errors.Is(err, context.Canceled) {
			t.Fatalf("wait: %v", err)
		}
	})
}
