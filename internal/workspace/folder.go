package workspace

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// maxFolder is how much a folder may hold to be copied. Git keeps it twice
// more, so this is a multiple of it on the disk.
const maxFolder = 2 << 30

// CopyFolder is CopyOut for a folder the user works in: the workspace's own,
// or one without a repository. Only files come back from its copy. Runs in
// the same folder share the copy and take turns, until Release.
func (m *Manager) CopyFolder(ctx context.Context, dir string, guest bool) (*Box, error) {
	real, err := m.projectFolder(dir)
	if err != nil {
		return nil, err
	}
	b, err := m.box(real)
	if err != nil {
		return nil, err
	}
	b.files = true
	if b.unlock, err = lock(ctx, filepath.Join(b.root, "lock")); err != nil {
		return nil, fmt.Errorf("wait for the isolated agent that works in %s: %w", dir, err)
	}
	copied, err := m.copyFolder(ctx, b, guest)
	if err != nil {
		b.Release()
		return nil, err
	}
	return copied, nil
}

func (m *Manager) copyFolder(ctx context.Context, b *Box, guest bool) (*Box, error) {
	if _, err := os.Lstat(filepath.Join(b.worktree, ".git")); err == nil {
		// One without a commit has nothing to start from.
		if _, err := m.at(ctx, b, nil, "rev-parse", "--verify", "--quiet", "HEAD"); err == nil {
			return m.copyOut(ctx, b, guest)
		}
	}
	_, size, err := plainFiles(b.worktree)
	if err != nil {
		return nil, err
	}
	if size > maxFolder {
		return nil, fmt.Errorf("%s holds more than %d GB, too much to copy for an isolated agent; choose a smaller folder or a Git repository", b.worktree, maxFolder>>30)
	}
	b.shadow = filepath.Join(b.root, "shadow")
	if err := m.initShadow(ctx, b); err != nil {
		return nil, err
	}
	return m.copyOut(ctx, b, guest)
}

// initShadow makes the git folder that stands in for the one b's folder does
// not have, with an empty first commit.
func (m *Manager) initShadow(ctx context.Context, b *Box) error {
	if _, err := m.at(ctx, b, nil, "rev-parse", "--verify", "--quiet", "HEAD"); err == nil {
		return nil
	}
	if err := os.RemoveAll(b.shadow); err != nil {
		return err
	}
	if _, err := m.out(ctx, b.root, "init", "--quiet", "--template=", "-b", "main", b.shadow); err != nil {
		return err
	}
	if err := asIs(filepath.Join(b.shadow, ".git")); err != nil {
		return err
	}
	for _, key := range [][2]string{{"core.autocrlf", "false"}, {"core.longpaths", "true"}} {
		if _, err := m.at(ctx, b, nil, "config", key[0], key[1]); err != nil {
			return err
		}
	}
	tree, err := m.at(ctx, b, nil, "mktree")
	if err != nil {
		return err
	}
	commit, err := m.at(ctx, b, nil, "-c", "user.name=tandemesh", "-c", "user.email=tandemesh@localhost", "commit-tree", tree, "-m", "empty")
	if err != nil {
		return err
	}
	_, err = m.at(ctx, b, nil, "update-ref", "HEAD", commit)
	return err
}

// asIs has git keep every file as it is, whatever a .gitattributes in the
// folder says.
func asIs(gitDir string) error {
	info := filepath.Join(gitDir, "info")
	if err := os.MkdirAll(info, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(info, "attributes"), []byte("* -text -filter -ident -working-tree-encoding\n"), 0o600)
}

// plainFiles lists a folder's files for git, each ended by a zero byte, and
// their size. It leaves out git folders: an agent must not get to write one.
func plainFiles(dir string) (string, int64, error) {
	var list strings.Builder
	var size int64
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path != dir && strings.EqualFold(entry.Name(), ".git") {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		link := entry.Type()&fs.ModeSymlink != 0
		if !entry.Type().IsRegular() && !link {
			return nil
		}
		if !link {
			info, err := entry.Info()
			if errors.Is(err, fs.ErrNotExist) { // removed meanwhile
				return nil
			}
			if err != nil {
				return err
			}
			size += info.Size()
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		list.WriteString(filepath.ToSlash(rel) + "\x00")
		return nil
	})
	return list.String(), size, err
}

// holdsGit reports whether there is a git folder anywhere in dir. One that
// cannot be read may hold one.
func holdsGit(dir string) bool {
	found := errors.New("found")
	return filepath.WalkDir(dir, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.EqualFold(entry.Name(), ".git") {
			return found
		}
		return nil
	}) != nil
}

// lock waits for the file's lock, which other processes honor too and which
// ends with this one.
func lock(ctx context.Context, path string) (func(), error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	for {
		busy, err := tryLock(file)
		if err == nil && !busy {
			return func() { _ = file.Close() }, nil // which unlocks it
		}
		if err == nil {
			select {
			case <-ctx.Done():
				err = ctx.Err()
			case <-time.After(300 * time.Millisecond):
				continue
			}
		}
		return nil, errors.Join(err, file.Close())
	}
}
