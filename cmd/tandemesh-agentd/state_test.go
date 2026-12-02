package main

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func noWait(time.Duration)        {}
func noLog(string, ...any)        {}
func rejected() (*machine, error) { return nil, errRejected }

func TestRestartRegistersWithTheSavedMachineToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agentd.json")
	var used []string
	reg := func(tok string) (*machine, error) {
		used = append(used, tok)
		if tok == "mjt_once" && len(used) > 1 {
			return rejected() // single use
		}
		return &machine{ID: "mch_1", Token: "mtk_1"}, nil
	}
	for range 2 {
		if _, err := registerWithState(path, "http://plane/", "mjt_once", reg, noWait, noLog); err != nil {
			t.Fatal(err)
		}
	}
	if len(used) != 2 || used[0] != "mjt_once" || used[1] != "mtk_1" {
		t.Fatalf("tokens used = %v", used)
	}
}

func TestRejectedSavedTokenFallsBackToJoinToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agentd.json")
	if err := saveMachineToken(path, "http://plane", "mtk_gone"); err != nil {
		t.Fatal(err)
	}
	reg := func(tok string) (*machine, error) {
		if tok == "mtk_gone" {
			return rejected()
		}
		return &machine{Token: "mtk_new"}, nil
	}
	if _, err := registerWithState(path, "http://plane", "join", reg, noWait, noLog); err != nil {
		t.Fatal(err)
	}
	if got := loadState(path).Planes["http://plane"]; got != "mtk_new" {
		t.Fatalf("saved = %q", got)
	}
}

func TestUnreachablePlaneIsRetriedButRejectionIsNot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agentd.json")
	calls := 0
	reg := func(string) (*machine, error) {
		if calls++; calls < 3 {
			return nil, errors.New("connection refused")
		}
		return &machine{Token: "mtk"}, nil
	}
	if _, err := registerWithState(path, "http://plane", "join", reg, noWait, noLog); err != nil || calls != 3 {
		t.Fatalf("err = %v after %d calls", err, calls)
	}
	calls = 0
	_, err := registerWithState(filepath.Join(t.TempDir(), "x.json"), "http://plane", "bad", func(string) (*machine, error) {
		calls++
		return rejected()
	}, noWait, noLog)
	if !errors.Is(err, errRejected) || calls != 1 {
		t.Fatalf("err = %v after %d calls", err, calls)
	}
}
