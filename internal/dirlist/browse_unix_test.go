//go:build unix

package dirlist

import (
	"os"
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

func TestReadTextKeepsSpacesInNames(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{"notes": "plain", "notes ": "spaced"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := ReadText(root, "notes ", 100)
	if err != nil || got.Text != "spaced" {
		t.Fatalf("got %+v %v", got, err)
	}
}
