package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOpenLogAppends(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")
	for range 2 {
		file, err := openLog(dir)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = file.WriteString("line\n")
		_ = file.Close()
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, "tandemesh.log")); string(raw) != "line\nline\n" {
		t.Fatalf("got %q", raw)
	}
}

func TestOpenLogKeepsOnePrevious(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tandemesh.log")
	if err := os.WriteFile(path+".1", []byte("older"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, maxLogSize+1); err != nil {
		t.Fatal(err)
	}
	file, err := openLog(dir)
	if err != nil {
		t.Fatal(err)
	}
	_ = file.Close()
	now, _ := os.Stat(path)
	previous, _ := os.Stat(path + ".1")
	if now == nil || now.Size() != 0 || previous == nil || previous.Size() != maxLogSize+1 {
		t.Fatalf("now %v, previous %v", now, previous)
	}
}
