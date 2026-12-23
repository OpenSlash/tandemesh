package main

import (
	"os"
	"path/filepath"
)

// existingDir is dir or its nearest parent that exists: the data directory
// is only created by the first run, but its disk can be measured before.
func existingDir(dir string) string {
	if dir == "" {
		return "."
	}
	for {
		if _, err := os.Stat(dir); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return dir
		}
		dir = parent
	}
}
