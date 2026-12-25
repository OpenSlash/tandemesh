package workspace

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The name has CI run it on Windows, where an open file is in the way.
func TestBoxFolderMovesOnceItsFilesAreClosed(t *testing.T) {
	dir := t.TempDir()
	from, to := filepath.Join(dir, "from"), filepath.Join(dir, "to")
	if err := os.Mkdir(from, 0o755); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(filepath.Join(from, "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	closed := make(chan error, 1)
	time.AfterFunc(300*time.Millisecond, func() { closed <- file.Close() })
	if err := rename(from, to); err != nil {
		t.Error(err)
	}
	if err := <-closed; err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(to, "a.txt")); err != nil {
		t.Error(err)
	}
}
