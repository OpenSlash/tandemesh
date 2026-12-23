//go:build unix

package dirlist

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestReadTextRefusesANamedPipe(t *testing.T) {
	root := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(root, "pipe"), 0o600); err != nil {
		t.Skip("named pipes unavailable:", err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := ReadText(root, "pipe", 100)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("read a named pipe")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("waited for a writer")
	}
}
