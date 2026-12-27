package agent

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

type archived struct {
	name, text string
	mode       os.FileMode
}

func tarGz(t *testing.T, entries ...archived) []byte {
	t.Helper()
	var out bytes.Buffer
	gz := gzip.NewWriter(&out)
	w := tar.NewWriter(gz)
	for _, e := range entries {
		header := &tar.Header{Name: e.name, Mode: int64(e.mode.Perm()), Typeflag: tar.TypeReg, Size: int64(len(e.text))}
		switch {
		case e.mode.IsDir():
			header.Typeflag = tar.TypeDir
		case e.mode&os.ModeSymlink != 0:
			header.Typeflag, header.Linkname, header.Size = tar.TypeSymlink, e.text, 0
		}
		if err := w.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if header.Typeflag == tar.TypeReg {
			if _, err := w.Write([]byte(e.text)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func zipped(t *testing.T, entries ...archived) []byte {
	t.Helper()
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for _, e := range entries {
		header := &zip.FileHeader{Name: e.name}
		header.SetMode(e.mode)
		file, err := w.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(e.text)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func unpack(t *testing.T, name string, archive []byte) (string, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "archive")
	if err := os.WriteFile(path, archive, 0o600); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	return target, extractArchive(path, "https://example.com/"+name, target)
}

// Archives list their folders too, as those of Cursor, Kiro and Devin do.
func TestExtractArchive(t *testing.T) {
	entries := []archived{{"./", "", os.ModeDir | 0o755}, {"bin/", "", os.ModeDir | 0o755}, {"bin/agent", "hi", 0o755}, {"lib/data.txt", "data", 0o644}}
	if runtime.GOOS != "windows" { // where links need a privilege
		entries = append(entries, archived{"bin/link", "../lib/data.txt", os.ModeSymlink | 0o777})
	}
	for name, archive := range map[string][]byte{"a.tar.gz": tarGz(t, entries...), "a.zip": zipped(t, entries[1:]...)} {
		t.Run(name, func(t *testing.T) {
			dir, err := unpack(t, name, archive)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range entries {
				want := e.text
				switch {
				case e.mode.IsDir():
					continue
				case e.mode&os.ModeSymlink != 0:
					want = "data"
				}
				if got, err := os.ReadFile(filepath.Join(dir, e.name)); err != nil || string(got) != want {
					t.Errorf("%s = %q, %v", e.name, got, err)
				}
			}
			if info, err := os.Stat(filepath.Join(dir, "bin", "agent")); err != nil || runtime.GOOS != "windows" && info.Mode().Perm()&0o100 == 0 {
				t.Errorf("the agent cannot be run: %v %v", info, err)
			}
		})
	}
}

// Goose comes as .tar.bz2, which the standard library only reads.
func TestExtractBzip2(t *testing.T) {
	archive, err := base64.StdEncoding.DecodeString("QlpoOTFBWSZTWd0DxlAAAGP7gMmAAAFAAfOAACFi4R4ACAggAHUJSj1PUA00PKDQCSkaNNNNNAAejfRnJPSA7vSQilPSBiGT3ESAhDgHKbaGrAjFQIPCiD2GkKsXzGGYuEeDvqdKKfH7DEhIKi7kinChIboHjKA=")
	if err != nil {
		t.Fatal(err)
	}
	dir, err := unpack(t, "a.tar.bz2", archive)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "agent")); err != nil || string(got) != "hi" {
		t.Errorf("agent = %q, %v", got, err)
	}
}

func TestExtractStaysInside(t *testing.T) {
	link := os.ModeSymlink | 0o777
	for name, entries := range map[string][]archived{
		"a path up":          {{"../out", "x", 0o644}},
		"an absolute path":   {{"/out", "x", 0o644}},
		"a link up":          {{"link", "..", link}, {"link/out", "x", 0o644}},
		"an absolute link":   {{"link", "/", link}, {"link/out", "x", 0o644}},
		"links that lead up": {{"a/b/", "", os.ModeDir | 0o755}, {"here", "a/b", link}, {"up", "here/../../..", link}, {"up/out", "x", 0o644}},
	} {
		t.Run(name, func(t *testing.T) {
			for kind, archive := range map[string][]byte{"a.tar.gz": tarGz(t, entries...), "a.zip": zipped(t, entries...)} {
				dir, err := unpack(t, kind, archive)
				if err == nil {
					t.Errorf("%s was unpacked", kind)
				}
				if _, err := os.Lstat(filepath.Join(dir, "..", "out")); err == nil {
					t.Errorf("%s wrote outside", kind)
				}
			}
		})
	}
}

func TestRegistryArgs(t *testing.T) {
	if got := registryArgs(map[string]any{"cmd": "./agent", "args": []any{"agent", "stdio"}}); !slices.Equal(got, []string{"agent", "stdio"}) {
		t.Errorf("args = %q", got)
	}
	if got := registryArgs(map[string]any{"cmd": "./agent"}); len(got) != 0 {
		t.Errorf("args = %q", got)
	}
}

// Each link looks harmless by itself; followed one after the other they leave.
func TestExtractRefusesLinksThatLeaveTogether(t *testing.T) {
	archive := tarGz(t, archived{name: "here", mode: os.ModeSymlink | 0o777, text: "."},
		archived{name: "manifest.json", mode: os.ModeSymlink | 0o777, text: "here/../out"})
	if _, err := unpack(t, "agent.tar.gz", archive); err == nil {
		t.Fatal("a link out of the folder was accepted")
	}
}

func TestManifestReplacesALink(t *testing.T) {
	parent := t.TempDir()
	dir, out := filepath.Join(parent, "agent"), filepath.Join(parent, "out")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../out", filepath.Join(dir, "manifest.json")); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	if err := writeManifest(dir, &ACPInstall{ID: "agent"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(out); string(got) != "mine" {
		t.Fatalf("the manifest was written through the link: %s", got)
	}
}
