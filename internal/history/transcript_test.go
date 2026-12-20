package history

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadCodexTranscript(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rollout-test.jsonl")
	content := `{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"<environment_context>skip</environment_context>"}]}}
{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"fix login"}]}}
{"type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"looking"}]}}
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	items, err := readCodexTranscript(path, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Role != "user" || items[0].Text != "fix login" || items[1].Role != "assistant" {
		t.Fatalf("items = %#v", items)
	}
}

func TestTranscriptForSessionOpensTheSessionFile(t *testing.T) {
	home := t.TempDir()
	codexDir := filepath.Join(home, ".codex", "sessions", "2026", "12", "20")
	claudeDir := filepath.Join(home, ".claude", "projects", "-tmp-repo")
	for _, dir := range []string{codexDir, claudeDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	codex := `{"type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"from codex"}]}}` + "\n"
	if err := os.WriteFile(filepath.Join(codexDir, "rollout-2026-12-20T01-52-33-01a29126-7d45.jsonl"), []byte(codex), 0o600); err != nil {
		t.Fatal(err)
	}
	claude := `{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"from claude"}]}}` + "\n"
	if err := os.WriteFile(filepath.Join(claudeDir, "5f0c.jsonl"), []byte(claude), 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		agent, id, want string
	}{
		{"codex", "01a29126-7d45", "from codex"},
		{"claude", "5f0c", "from claude"},
		{"claude", "../-tmp-repo/5f0c", ""},
	}
	for _, tt := range tests {
		items, err := TranscriptForSession(home, tt.agent, tt.id, 10)
		if err != nil {
			t.Fatalf("%s %s: %v", tt.agent, tt.id, err)
		}
		got := ""
		if len(items) > 0 {
			got = items[len(items)-1].Text
		}
		if got != tt.want {
			t.Fatalf("%s %s: got %q, want %q (items %#v)", tt.agent, tt.id, got, tt.want, items)
		}
	}
}
