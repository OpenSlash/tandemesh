package ports

import (
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestListFindsOwnListener(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, folder string
		here         bool
	}{
		{"its folder", cwd, true},
		{"a folder above", filepath.Dir(cwd), true},
		{"another folder", t.TempDir(), false},
		{"no folder", "", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := List(t.Context(), tt.folder)
			if err != nil {
				t.Fatal(err)
			}
			at := slices.IndexFunc(got, func(p domain.LocalPort) bool { return p.Port == port })
			if at < 0 {
				t.Fatalf("port %d is missing from %+v", port, got)
			}
			// Windows goes by the command line, which for a test names a
			// temporary folder.
			if runtime.GOOS != "windows" && got[at].Here != tt.here {
				t.Fatalf("here = %v, want %v", got[at].Here, tt.here)
			}
		})
	}
}

func TestMarkPutsTheFolderFirst(t *testing.T) {
	got := mark([]listener{{1, 80, "a"}, {2, 5173, "node"}, {3, 5173, "other"}, {2, 5173, "node"}, {3, 3000, "other"}}, map[int]bool{2: true})
	want := []domain.LocalPort{{Port: 5173, Process: "node", Here: true}, {Port: 80, Process: "a"}, {Port: 3000, Process: "other"}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v", got)
	}
}
