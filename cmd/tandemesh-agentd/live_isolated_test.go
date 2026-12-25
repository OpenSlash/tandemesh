package main

import (
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/OpenSlash/agent-bridge/protocol"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/sandbox"
)

func TestGitTop(t *testing.T) {
	dir := gitRepo(t, map[string]string{"a.txt": "a"})
	sub := filepath.Join(dir, "x", "y")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := gitTop(sub); got != dir {
		t.Fatalf("got %q, want %q", got, dir)
	}
	if got := gitTop(t.TempDir()); got != "" {
		t.Fatalf("a folder outside Git: %q", got)
	}
}

func TestIsolatedAgentInheritsNothing(t *testing.T) {
	t.Setenv("SOME_KEY", "secret")
	t.Setenv("LANG", "C")
	args := unsetOthers([]string{"LANG=C", "MODEL=x"})
	i := slices.Index(args, "SOME_KEY")
	if i < 1 || args[i-1] != "-u" {
		t.Fatalf("SOME_KEY stays: %v", args)
	}
	if slices.Contains(args, "LANG") {
		t.Fatalf("takes away what the agent gets: %v", args)
	}
}

func TestIsolatedSessionReturnsEachTurn(t *testing.T) {
	t.Run("repository", func(t *testing.T) { sessionReturnsEachTurn(t, true) })
	t.Run("folder", func(t *testing.T) {
		if sandbox.GuardsPatterns() {
			t.Skip("the agent works in the folder itself here")
		}
		sessionReturnsEachTurn(t, false)
	})
}

func sessionReturnsEachTurn(t *testing.T, repo bool) {
	mgr := isolationRoot(t)
	dir := t.TempDir()
	if repo {
		dir = gitRepo(t, nil)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	open := func() *liveBox {
		t.Helper()
		w, err := raiseWalls(t.Context(), &domain.Isolation{}, repo, dir, mgr)
		if err != nil {
			t.Fatal(err)
		}
		if err := w.box.Idle(); err != nil {
			t.Fatal(err)
		}
		w.box.Release()
		return &liveBox{mgr: mgr, top: dir, repo: repo, log: slog.Default(), walls: w}
	}
	b := open()
	defer func() { b.walls.box.Release() }() // Windows deletes no open file
	turn := func(script string) (restarted bool, status string) {
		t.Helper()
		restarted, err := b.beforeTurn()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := b.walls.sh(t.Context(), b.walls.rules, script); err != nil {
			t.Fatal(err)
		}
		end := protocol.Message{Type: protocol.TypeTurnEnd, Payload: protocol.TurnEndPayload{Status: "completed"}}
		if err := b.afterTurn(end, func(m protocol.Message) error {
			if m.Type == protocol.TypeTurnEnd {
				status = m.Payload.(protocol.TurnEndPayload).Status
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return restarted, status
	}
	read := func(name string) string {
		raw, _ := os.ReadFile(filepath.Join(dir, name)) // missing reads as empty
		return string(raw)
	}

	if restarted, status := turn("echo b > a.txt"); restarted || status != "completed" || read("a.txt") != "b\n" {
		t.Fatalf("first turn: restarted %v, %s, %q", restarted, status, read("a.txt"))
	}
	if restarted, _ := turn("echo c > c.txt"); restarted || read("c.txt") != "c\n" {
		t.Fatalf("second turn: restarted %v, %q", restarted, read("c.txt"))
	}

	// The user edits between turns: the agent goes on from there.
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if restarted, status := turn("cat a.txt > seen.txt"); !restarted || status != "completed" || read("seen.txt") != "mine\n" {
		t.Fatalf("after an edit: restarted %v, %s, %q", restarted, status, read("seen.txt"))
	}

	// The user edits while the agent works: nothing of theirs is lost, and
	// the next turn works again.
	if restarted, status := func() (bool, string) {
		restarted, err := b.beforeTurn()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("later\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		status := ""
		_ = b.afterTurn(protocol.Message{Type: protocol.TypeTurnEnd}, func(m protocol.Message) error {
			if m.Type == protocol.TypeTurnEnd {
				status = m.Payload.(protocol.TurnEndPayload).Status
			}
			return nil
		})
		return restarted, status
	}(); restarted || status != "failed" || read("a.txt") != "later\n" {
		t.Fatalf("a clash: restarted %v, %s, %q", restarted, status, read("a.txt"))
	}
	if restarted, status := turn("echo d > d.txt"); !restarted || status != "completed" || read("d.txt") != "d\n" {
		t.Fatalf("after a clash: restarted %v, %s", restarted, status)
	}

	// An edit before the first turn of a session leaves nothing to keep.
	b = open()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("again\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := b.beforeTurn(); err != nil || b.walls.box.Kept != "" {
		t.Fatalf("kept %q, %v", b.walls.box.Kept, err)
	}
}
