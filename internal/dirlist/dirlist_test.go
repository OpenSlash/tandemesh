package dirlist

import (
	"os"
	"path/filepath"
	"testing"
)

func TestListShowsVisibleFoldersSorted(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"b", "A", ".hidden"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := List(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Entries) != 2 || got.Entries[0].Name != "A" || got.Entries[1].Name != "b" {
		t.Fatalf("entries = %+v", got.Entries)
	}
	if got.Parent != filepath.Dir(dir) {
		t.Fatalf("parent = %q", got.Parent)
	}
}

func TestListRejectsFiles(t *testing.T) {
	file := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := List(file); err != ErrNotDir {
		t.Fatalf("err = %v", err)
	}
}
