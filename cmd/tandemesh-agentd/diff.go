package main

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// maxDiff caps the diff a run reports.
const maxDiff = 1 << 20

// captureDiff returns a unified diff for the run worktree relative to its
// base: what the run committed, staged, changed or created, since a pull
// request would carry all of it. Ignored files stay out.
func captureDiff(ctx context.Context, dir, base string) (string, bool) {
	if strings.TrimSpace(dir) == "" {
		return "", false
	}
	runCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	git := func(args ...string) *exec.Cmd {
		return exec.CommandContext(runCtx, "git", append([]string{"-C", dir}, args...)...)
	}
	if out, err := git("rev-parse", "--is-inside-work-tree").Output(); err != nil || strings.TrimSpace(string(out)) != "true" {
		return "", false
	}
	base = strings.TrimSpace(base)
	if base == "" {
		base = "main"
	}
	baseRef := base
	// As when the worktree was made: a clone has only its default branch
	// under its own name.
	for _, ref := range []string{"origin/" + base, base} {
		if out, err := git("merge-base", "HEAD", ref).Output(); err == nil {
			baseRef = strings.TrimSpace(string(out))
			break
		}
	}
	if _, err := git("rev-parse", "--verify", "--quiet", baseRef+"^{commit}").Output(); err != nil {
		baseRef = "HEAD"
	}
	diff := git("diff", "--no-color", baseRef)
	if index, err := indexWithNewFiles(git); err == nil {
		defer os.RemoveAll(filepath.Dir(index))
		diff.Env = append(os.Environ(), "GIT_INDEX_FILE="+index)
	}
	return readDiff(diff)
}

// indexWithNewFiles copies the worktree's index and lists new files in the
// copy, because git diff leaves out files the index does not know. The
// worktree's own index stays as the agent left it. The caller removes the
// directory the copy is in.
func indexWithNewFiles(git func(args ...string) *exec.Cmd) (string, error) {
	out, err := git("rev-parse", "--path-format=absolute", "--git-path", "index").Output()
	if err != nil {
		return "", err
	}
	// A repository without an index yet has nothing to copy.
	data, err := os.ReadFile(strings.TrimSpace(string(out)))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	tmp, err := os.MkdirTemp("", "tandemesh-diff-")
	if err != nil {
		return "", err
	}
	index := filepath.Join(tmp, "index")
	if len(data) > 0 {
		err = os.WriteFile(index, data, 0o600)
	}
	if err == nil {
		add := git("add", "--intent-to-add", "--", ":/")
		add.Env = append(os.Environ(), "GIT_INDEX_FILE="+index)
		err = add.Run()
	}
	if err != nil {
		os.RemoveAll(tmp)
		return "", err
	}
	return index, nil
}

// readDiff runs cmd and keeps the first maxDiff bytes of its output, so a
// folder of generated files does not fill the memory.
func readDiff(cmd *exec.Cmd) (string, bool) {
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", false
	}
	if err := cmd.Start(); err != nil {
		return "", false
	}
	out, readErr := io.ReadAll(io.LimitReader(stdout, maxDiff+1))
	truncated := len(out) > maxDiff
	if truncated {
		// Git would wait for a reader of the rest.
		_ = cmd.Process.Kill()
	}
	if err := cmd.Wait(); !truncated && (err != nil || readErr != nil) {
		return "", false
	}
	if truncated {
		return string(out[:maxDiff]) + "\n\n[truncated]\n", true
	}
	return strings.TrimSpace(string(out)), false
}
