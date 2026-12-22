package dirlist

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func browseRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for path, body := range map[string]string{
		"README.md":       "hello",
		"src/main.go":     "package main",
		".git/HEAD":       "ref",
		".env.example":    "KEY=",
		"assets/logo.bin": "\x00\x01",
		"assets/logo.png": "\x89PNG",
	} {
		full := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestBrowseListsFoldersFirstAndHidesGit(t *testing.T) {
	root := browseRoot(t)
	got, err := Browse(root, "")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, n := range got.Entries {
		names = append(names, n.Name)
	}
	if strings.Join(names, ",") != "assets,src,.env.example,README.md" {
		t.Fatalf("entries %v", names)
	}
	sub, err := Browse(root, "src")
	if err != nil || len(sub.Entries) != 1 || sub.Entries[0].Path != "src/main.go" || sub.Entries[0].Size != 12 {
		t.Fatalf("src %+v %v", sub, err)
	}
}

func TestBrowseRefusesPathsOutsideTheFolder(t *testing.T) {
	root := browseRoot(t)
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	for _, rel := range []string{"..", "../x", "src/../../x", outside, "escape"} {
		if _, err := Browse(root, rel); !errors.Is(err, ErrOutside) {
			t.Errorf("%q: %v", rel, err)
		}
	}
	if _, err := Browse("relative/root", ""); !errors.Is(err, ErrNotDir) {
		t.Errorf("relative root: %v", err)
	}
}

func TestReadText(t *testing.T) {
	root := browseRoot(t)
	tests := []struct {
		name, rel   string
		limit       int
		text        string
		binary, cut bool
	}{
		{name: "text", rel: "README.md", limit: 100, text: "hello"},
		{name: "cut", rel: "README.md", limit: 3, text: "hel", cut: true},
		{name: "binary", rel: "assets/logo.bin", limit: 100, binary: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ReadText(root, tt.rel, tt.limit)
			if err != nil {
				t.Fatal(err)
			}
			if got.Text != tt.text || got.Binary != tt.binary || got.Truncated != tt.cut || got.Path != tt.rel {
				t.Fatalf("got %+v", got)
			}
		})
	}
	img, err := ReadText(root, "assets/logo.png", 1)
	if err != nil || img.Mime != "image/png" || string(img.Data) != "\x89PNG" || !img.Binary || img.Truncated {
		t.Fatalf("image %+v %v", img, err)
	}
	if _, err := ReadText(root, "src", 100); err == nil {
		t.Error("read a folder")
	}
}

func TestReadTextKeepsWholeCharactersWhenCut(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("abécd"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := ReadText(root, "notes.txt", 3)
	if err != nil || got.Binary || got.Text != "ab" || !got.Truncated {
		t.Fatalf("got %+v %v", got, err)
	}
}
