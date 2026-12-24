package main

import "testing"

func TestWorktreesAreOnUnlessTurnedOff(t *testing.T) {
	for value, want := range map[string]bool{"": true, "on": true, "off": false} {
		t.Setenv("TANDEMESH_WORKSPACE", value)
		if got := workspaceByDefault(); got != want {
			t.Errorf("TANDEMESH_WORKSPACE=%q: got %v, want %v", value, got, want)
		}
	}
}
