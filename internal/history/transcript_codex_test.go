package history

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func codexMessageLine(role, text string) string {
	return fmt.Sprintf(`{"type":"response_item","payload":{"type":"message","role":%q,"content":[{"type":"output_text","text":%q}]}}`+"\n", role, text)
}

func TestCodexTranscriptPassesOverLongLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rollout.jsonl")
	long := `{"type":"response_item","payload":{"type":"function_call_output","output":"` + strings.Repeat("x", codexLong+1) + `"}}` + "\n"
	if err := os.WriteFile(path, []byte(codexMessageLine("user", "first")+long+codexMessageLine("assistant", "last")), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := readCodexTranscript(path, 200)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Text != "first" || got[1].Text != "last" {
		t.Fatalf("messages = %d", len(got))
	}
}

func TestCodexTranscriptReadsTheEndOfALongSession(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rollout.jsonl")
	var body strings.Builder
	filler := strings.Repeat("y", 1<<20)
	for i := range 20 {
		body.WriteString(codexMessageLine("user", fmt.Sprintf("m%d", i)))
		body.WriteString(`{"type":"event_msg","payload":"` + filler + `"}` + "\n")
	}
	if err := os.WriteFile(path, []byte(body.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, limit := range []int{3, 15, 200} {
		got, err := readCodexTranscript(path, limit)
		if err != nil {
			t.Fatal(err)
		}
		if want := min(limit, 20); len(got) != want || got[want-1].Text != "m19" || got[0].Text != fmt.Sprintf("m%d", 20-want) {
			t.Fatalf("limit %d: got %d messages", limit, len(got))
		}
	}
}

func TestCodexWorkingFollowsTheLastTurnMark(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".codex", "sessions", "2026", "01", "02")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "rollout-2026-01-02T00-00-00-abc.jsonl")
	mark := func(kind string) string { return `{"type":"event_msg","payload":{"type":"` + kind + `"}}` + "\n" }
	filler := `{"type":"event_msg","payload":{"type":"token_count","x":"` + strings.Repeat("y", 1<<20) + `"}}` + "\n"
	for _, tt := range []struct {
		name, body string
		age        time.Duration
		want       bool
	}{
		{"running", mark("task_started") + codexMessageLine("user", "hi"), 0, true},
		{"finished", mark("task_started") + codexMessageLine("user", "hi") + mark("task_complete"), 0, false},
		{"stopped", mark("task_started") + codexMessageLine("user", "hi") + mark("turn_aborted"), 0, false},
		{"killed long ago", mark("task_started") + codexMessageLine("user", "hi"), time.Hour, false},
		{"start out of reach", mark("task_started") + strings.Repeat(filler, 9) + codexMessageLine("assistant", "hi"), 0, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(tt.body), 0o600); err != nil {
				t.Fatal(err)
			}
			at := time.Now().Add(-tt.age)
			if err := os.Chtimes(path, at, at); err != nil {
				t.Fatal(err)
			}
			if got := CodexWorking(home, "abc"); got != tt.want {
				t.Fatalf("working = %t", got)
			}
		})
	}
}
