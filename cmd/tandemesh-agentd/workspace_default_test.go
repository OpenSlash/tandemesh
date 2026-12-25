package main

import (
	"path/filepath"
	"testing"
)

func TestWorktreesAreOnUnlessTurnedOff(t *testing.T) {
	for value, want := range map[string]bool{"": true, "on": true, "off": false} {
		t.Setenv("TANDEMESH_WORKSPACE", value)
		if got := workspaceByDefault(); got != want {
			t.Errorf("TANDEMESH_WORKSPACE=%q: got %v, want %v", value, got, want)
		}
	}
}

func TestSessionDirIsAbsolute(t *testing.T) {
	for _, workdir := range []string{"", "relative", t.TempDir()} {
		if dir := sessionDir(workdir, "ses_1"); !filepath.IsAbs(dir) || filepath.Base(dir) != "ses_1" {
			t.Errorf("sessionDir(%q) = %q", workdir, dir)
		}
	}
}
