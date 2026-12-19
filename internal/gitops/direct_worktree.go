package gitops

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// DirectWorktree uses the user's local checkout, not the managed run cache.
// Never reset an existing branch or remove a checkout on session close.
func (s *Service) DirectWorktree(ctx context.Context, dir string) (string, error) {
	if !filepath.IsAbs(dir) {
		return "", errors.New("choose an absolute Git working folder")
	}
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", fmt.Errorf("resolve working folder: %w", err)
	}
	query := func(args ...string) (string, error) {
		val, cut, err := s.readGit(ctx, dir, 32768, args...)
		if err != nil {
			return "", err
		}
		if cut {
			return "", errors.New("Git response too long")
		}
		return strings.TrimSuffix(val, "\n"), nil
	}
	root, err := query("rev-parse", "--show-toplevel")
	if err != nil {
		return "", fmt.Errorf("locate checkout: %w", err)
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("resolve checkout: %w", err)
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil || !filepath.IsLocal(rel) || filepath.Dir(root) == root {
		return "", errors.New("expected a folder inside a Git checkout")
	}
	head, err := query("rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return "", fmt.Errorf("resolve committed HEAD: %w", err)
	}
	if rel != "." {
		kind, err := query("cat-file", "-t", head+":"+filepath.ToSlash(rel))
		if err != nil || kind != "tree" {
			return "", errors.New("choose a directory committed at HEAD")
		}
	}
	target, err := os.MkdirTemp(filepath.Dir(root), "tandemesh-direct-")
	if err != nil {
		return "", fmt.Errorf("reserve sibling checkout: %w", err)
	}
	branch := "tandemesh/" + strings.TrimPrefix(filepath.Base(target), "tandemesh-")
	cmd := exec.CommandContext(ctx, s.Git, "-C", root, "-c", "core.hooksPath="+os.DevNull, "-c", "core.fsmonitor=false", "-c", "submodule.recurse=false", "worktree", "add", "--no-track", "-b", branch, target, head)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_NO_LAZY_FETCH=1", "GIT_LFS_SKIP_SMUDGE=1")
	cmd.WaitDelay = time.Second
	if err := cmd.Run(); err != nil {
		// Remove only an empty reservation. A partial checkout may have work to recover.
		if cleanup := os.Remove(target); cleanup != nil && !os.IsNotExist(cleanup) {
			return "", fmt.Errorf("create checkout: %w; retained %s", err, target)
		}
		return "", fmt.Errorf("create checkout: %w", err)
	}
	cwd := filepath.Join(target, rel)
	actual, err := filepath.EvalSymlinks(cwd)
	if err != nil || actual != cwd {
		return "", errors.New("working folder unavailable in new checkout")
	}
	return cwd, nil
}
