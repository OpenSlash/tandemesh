package store

import (
	"path/filepath"
	"testing"
)

func TestTerminalOutputReceiptSurvivesRestart(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "test.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	seq, added, err := db.AppendTerminalOutputOnce(ctx, "terminal-a", "first", "01ARZ3NDEKTSV4RRFFQ69G5FAV")
	if err != nil || seq != 1 || !added {
		t.Fatalf("append %d %v %v", seq, added, err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	seq, added, err = db.AppendTerminalOutputOnce(ctx, "terminal-a", "first", "01ARZ3NDEKTSV4RRFFQ69G5FAV")
	if err != nil || seq != 1 || added {
		t.Fatalf("retry %d %v %v", seq, added, err)
	}
	if _, _, err := db.AppendTerminalOutputOnce(ctx, "terminal-a", "different", "01ARZ3NDEKTSV4RRFFQ69G5FAV"); err == nil {
		t.Fatal("receipt reused with different data")
	}
	seq, added, err = db.AppendTerminalOutputOnce(ctx, "terminal-b", "second", "01ARZ3NDEKTSV4RRFFQ69G5FAV")
	if err != nil || seq != 1 || !added {
		t.Fatalf("independent terminal %d %v %v", seq, added, err)
	}
	out, err := db.TerminalOutputSince(ctx, "terminal-a", 0)
	if err != nil || len(out) != 1 || out[0].Data != "first" {
		t.Fatalf("history %+v %v", out, err)
	}
}
