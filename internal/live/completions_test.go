package live

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/OpenSlash/agent-bridge/protocol"
)

func TestListDirStaysInSessionFolder(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main"), 0o644); err != nil {
		t.Fatal(err)
	}
	b := New(Config{WorkingDir: root}, nil)

	got := b.listDir(protocol.ListDirPayload{Query: "main", Recursive: true, RequestID: "r1"})
	if got.Error != "" || got.RequestID != "r1" || len(got.Entries) != 1 || got.Entries[0].Name != "main.go" {
		t.Fatalf("listing = %+v", got)
	}
	for _, path := range []string{"..", filepath.Dir(root), "../x"} {
		if got := b.listDir(protocol.ListDirPayload{Path: path}); got.Error == "" {
			t.Fatalf("%s listed: %+v", path, got)
		}
	}
}
