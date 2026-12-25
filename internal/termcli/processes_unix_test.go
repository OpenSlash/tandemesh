//go:build !windows

package termcli

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestRunningSeesOpenFiles(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "rollout.jsonl")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	p, err := Running(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if one, ok := p.byPID[os.Getpid()]; !ok || one.parent != os.Getppid() || len(one.args) == 0 {
		t.Fatalf("this process = %+v, %v", one, ok)
	}
	if paths, ok := p.files(os.Getpid()); !ok || !slices.Contains(paths, path) {
		t.Fatalf("open files = %v, %v", paths, ok)
	}
}
