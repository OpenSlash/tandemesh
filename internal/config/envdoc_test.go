package config

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestEnvExampleListsEveryVariable keeps .env.example the complete reference:
// every TANDEMESH_* key read by a binary must be documented, and every
// documented key must still be read somewhere.
func TestEnvExampleListsEveryVariable(t *testing.T) {
	root := filepath.Join("..", "..")
	doc, err := os.ReadFile(filepath.Join(root, ".env.example"))
	if err != nil {
		t.Fatal(err)
	}
	documented := set(regexp.MustCompile(`TANDEMESH_[A-Z0-9_]+`).FindAllString(string(doc), -1))

	// A quoted key that is not followed by "=" is read, not set for a child.
	read := regexp.MustCompile(`"(TANDEMESH_[A-Z0-9_]+)"`)
	used := map[string]bool{}
	for _, dir := range []string{"cmd", "internal", "apps/desktop", "pkg"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && (d.Name() == "node_modules" || d.Name() == "build" || d.Name() == "frontend") {
				return filepath.SkipDir
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, m := range read.FindAllStringSubmatch(string(src), -1) {
				used[m[1]] = true
			}
			return nil
		})
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}

	for key := range used {
		if !documented[key] {
			t.Errorf("%s is read by code but missing from .env.example", key)
		}
	}
	for key := range documented {
		// OAuth apps are discovered by pattern, not read by name.
		if strings.HasSuffix(key, "_CLIENT_ID") || strings.HasSuffix(key, "_CLIENT_SECRET") {
			continue
		}
		if !used[key] {
			t.Errorf("%s is documented in .env.example but no longer read", key)
		}
	}
}

func set(items []string) map[string]bool {
	out := make(map[string]bool, len(items))
	for _, item := range items {
		out[item] = true
	}
	return out
}

func TestCheckSecretsRejectsShortPairingCode(t *testing.T) {
	cfg := Config{Listen: "127.0.0.1:8080", MobilePairingCode: "AB-12"}
	if err := cfg.CheckSecrets(); err == nil {
		t.Fatal("short fixed pairing code accepted")
	}
	cfg.MobilePairingCode = "ABCD-1234"
	if err := cfg.CheckSecrets(); err != nil {
		t.Fatal(err)
	}
}

func TestPostgresDSNIsNotAPath(t *testing.T) {
	cfg := Config{DBPath: "postgresql://owner:s3cret@db.example.com/tandemesh?sslmode=require"}
	if got := cfg.DataDir(); got != "." {
		t.Errorf("DataDir = %q, want the working directory", got)
	}
	if got := cfg.DBLabel(); strings.Contains(got, "s3cret") {
		t.Errorf("DBLabel = %q leaks the password", got)
	}
	sqlite := Config{DBPath: "/data/tandemesh.db"}
	if got := sqlite.DataDir(); got != "/data" {
		t.Errorf("SQLite DataDir = %q, want /data", got)
	}
}
