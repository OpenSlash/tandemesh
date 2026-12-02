package main

import (
	"os"
	"path/filepath"
	"slices"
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

func TestTerminalOffIsAdvertisedAsALabel(t *testing.T) {
	if got := machineLabels("os=linux", true); slices.Contains(got, terminalOffLabel) {
		t.Fatalf("labels = %v", got)
	}
	if got := machineLabels("os=linux", false); !slices.Equal(got, []string{"os=linux", terminalOffLabel}) {
		t.Fatalf("labels = %v", got)
	}
}
