package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

var skillChecksum = regexp.MustCompile(`^[0-9a-f]{64}$`)

// maxSkillJSON holds a skill's files as base64.
const maxSkillJSON = domain.MaxSkillBytes*4/3 + 1<<20

// skillFiles returns the files a skill brings. They come from the plane once
// and are kept by checksum: a run lists every skill of its workspace, and
// some bring megabytes.
func skillFiles(ctx context.Context, c *http.Client, plane, runID string, d skillDoc) ([]domain.SkillFile, error) {
	if !skillChecksum.MatchString(d.FilesChecksum) {
		return nil, fmt.Errorf("bad checksum %q", d.FilesChecksum)
	}
	cache := ""
	if dir, err := os.UserCacheDir(); err == nil {
		cache = filepath.Join(dir, "tandemesh", "skills", d.FilesChecksum+".json")
		if raw, err := os.ReadFile(cache); err == nil {
			if files, err := readSkillFiles(raw, d.FilesChecksum); err == nil {
				return files, nil
			}
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		plane+"/api/v1/agentd/runs/"+url.PathEscape(runID)+"/skills/"+url.PathEscape(d.ID), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("plane returned %s", resp.Status)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxSkillJSON))
	if err != nil {
		return nil, err
	}
	files, err := readSkillFiles(raw, d.FilesChecksum)
	if err != nil {
		return nil, err
	}
	if cache != "" {
		saveSkillFiles(cache, raw)
	}
	return files, nil
}

// readSkillFiles decodes files and checks that they are the ones expected.
func readSkillFiles(raw []byte, checksum string) ([]domain.SkillFile, error) {
	var out struct {
		Files []domain.SkillFile `json:"files"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("read skill files: %w", err)
	}
	for i := range out.Files {
		out.Files[i].Sum()
	}
	if got := domain.SkillFilesChecksum(out.Files); got != checksum {
		return nil, fmt.Errorf("the skill's files changed since the run started")
	}
	return out.Files, nil
}

// runSkillDir returns where a run's skills go and how to remove them. They go
// inside a git checkout, ignored by it: agents told to stay in the
// repository would not read them anywhere else.
func runSkillDir(runDir, runID string) (string, func()) {
	if _, err := os.Stat(filepath.Join(runDir, ".git")); runDir != "" && err == nil {
		root := filepath.Join(runDir, ".tandemesh")
		runs := filepath.Join(root, "run-skills")
		dir := filepath.Join(runs, runID)
		err := os.MkdirAll(dir, 0o700)
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("*\n"), 0o600)
		}
		remove := func() {
			_ = os.RemoveAll(dir)
			// Only when nothing else is in them.
			_ = os.Remove(runs)
			_ = os.Remove(root)
		}
		if err == nil {
			return dir, remove
		}
		remove()
	}
	dir := filepath.Join(os.TempDir(), "tandemesh-skills", runID)
	return dir, func() { _ = os.RemoveAll(dir) }
}

// saveSkillFiles keeps files for later runs. Failing only costs a download.
func saveSkillFiles(path string, raw []byte) {
	if os.MkdirAll(filepath.Dir(path), 0o700) != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "*.tmp")
	if err != nil {
		return
	}
	_, err = tmp.Write(raw)
	if closeErr := tmp.Close(); err != nil || closeErr != nil || os.Rename(tmp.Name(), path) != nil {
		_ = os.Remove(tmp.Name())
	}
}
