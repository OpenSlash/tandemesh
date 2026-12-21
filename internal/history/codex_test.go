package history

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestScanCodex(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".codex", "sessions", "2026", "01", "01")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	lines := `{"timestamp":"2026-01-01T10:00:00Z","type":"session_meta","payload":{"id":"codex-123","cwd":"C:\\work\\api","model":"gpt-5-codex","git":{"branch":"feat/login"}}}
{"timestamp":"2026-01-01T10:01:00Z","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"Fix the login race"}]}}
`
	if err := os.WriteFile(filepath.Join(dir, "rollout-123.jsonl"), []byte(lines), 0o644); err != nil {
		t.Fatal(err)
	}
	items, err := ScanCodex(home, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("items = %+v", items)
	}
	item := items[0]
	if item.ID != "codex-123" || item.Title != "Fix the login race" || item.Model != "gpt-5-codex" || item.Branch != "feat/login" {
		t.Fatalf("entry = %+v", item)
	}
}

// Only the newest rollouts are read; older ones are ordered out by mtime.
func TestScanCodexReadsNewestRollouts(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".codex", "sessions", "2026", "01", "01")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	base := time.Now().Add(-time.Hour)
	for i, id := range []string{"old", "mid", "new"} {
		path := filepath.Join(dir, "rollout-"+id+".jsonl")
		line := `{"type":"session_meta","payload":{"id":"` + id + `","cwd":"/w"}}` + "\n" +
			`{"type":"response_item","payload":{"type":"function_call_output","output":"{\"role\":\"user\"}"}}` + "\n" +
			`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"ask ` + id + `"}]}}` + "\n"
		if err := os.WriteFile(path, []byte(line), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, base.Add(time.Duration(i)*time.Minute), base.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	items, err := ScanCodex(home, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].ID != "new" || items[1].ID != "mid" {
		t.Fatalf("items = %+v", items)
	}
	if items[0].Title != "ask new" || items[0].MessageCount != 1 {
		t.Fatalf("entry = %+v", items[0])
	}
}
