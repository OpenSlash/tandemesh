package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTerminalDirFallsBackToHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory")
	}
	dir := t.TempDir()
	cases := []struct{ requested, want string }{
		{dir, dir},
		{"", home},
		{filepath.Join(dir, "missing"), home},
	}
	for _, tc := range cases {
		if got := terminalDir(tc.requested); got != tc.want {
			t.Fatalf("terminalDir(%q) = %q, want %q", tc.requested, got, tc.want)
		}
	}
}
