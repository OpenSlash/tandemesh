package history

import (
	"os"
	"path/filepath"
	"strings"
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

// CODEX_HOME and CLAUDE_CONFIG_DIR move the conversations.
func TestScanFollowsTheCLIsFolders(t *testing.T) {
	codex, claude := t.TempDir(), t.TempDir()
	t.Setenv("CODEX_HOME", codex)
	t.Setenv("CLAUDE_CONFIG_DIR", claude)
	for path, lines := range map[string]string{
		filepath.Join(codex, "sessions", "2026", "01", "01", "rollout-1-c1.jsonl"): `{"type":"session_meta","payload":{"id":"c1","cwd":"/w"}}
{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"hello"}]}}`,
		filepath.Join(claude, "projects", "w", "s1.jsonl"): `{"type":"user","sessionId":"s1","cwd":"/w","message":{"role":"user","content":[{"type":"text","text":"hello"}]}}`,
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(lines+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	home := t.TempDir()
	for agent, id := range map[string]string{"codex": "c1", "claude": "s1"} {
		if path, _ := sessionFile(home, agent, id); path == "" {
			t.Errorf("%s: no file for %s", agent, id)
		}
	}
	if items, err := ScanCodex(home, 10); err != nil || len(items) != 1 || items[0].ID != "c1" {
		t.Errorf("Codex: %+v, %v", items, err)
	}
	if items, err := ScanClaude(home, 10); err != nil || len(items) != 1 || items[0].ID != "s1" {
		t.Errorf("Claude: %+v, %v", items, err)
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

func writeRollout(t *testing.T, home, id string, lines ...string) {
	t.Helper()
	dir := filepath.Join(home, ".codex", "sessions", "2026", "01", "01")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rollout-"+id+".jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func codexMeta(id, source string) string {
	return `{"type":"session_meta","payload":{"id":"` + id + `","cwd":"/w","source":` + source + `}}`
}

func codexAsk(text string) string {
	return `{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"` + text + `"}]}}`
}

// The list is the one `codex resume` shows on the machine itself.
func TestScanCodexKeepsWhatCodexOffers(t *testing.T) {
	home := t.TempDir()
	writeRollout(t, home, "cli", codexMeta("cli", `"cli"`), codexAsk("fix it"))
	writeRollout(t, home, "app", codexMeta("app", `"vscode"`), codexAsk("fix it"))
	writeRollout(t, home, "picture", codexMeta("picture", `"cli"`), `{"type":"event_msg","payload":{"type":"user_message","message":""}}`)
	writeRollout(t, home, "sub", codexMeta("sub", `{"subagent":{"thread_spawn":{"parent_thread_id":"cli"}}}`), codexMeta("cli", `"cli"`), codexAsk("fix it"))
	writeRollout(t, home, "exec", codexMeta("exec", `"exec"`), codexAsk("fix it"))
	writeRollout(t, home, "empty", codexMeta("empty", `"vscode"`))
	writeRollout(t, home, "context", codexMeta("context", `"vscode"`), codexAsk("<environment_context> cwd"))
	items, err := ScanCodex(home, 10)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, item := range items {
		got[item.ID] = true
	}
	if len(got) != 3 || !got["cli"] || !got["app"] || !got["picture"] {
		t.Fatalf("listed %v", got)
	}
}

func TestScanCodexPassesOverAnOverlongLine(t *testing.T) {
	home := t.TempDir()
	output := `{"type":"response_item","payload":{"type":"function_call_output","output":"` + strings.Repeat("x", codexLong) + `"}}`
	writeRollout(t, home, "long", codexMeta("long", `"cli"`), output, codexAsk("first"), output, codexAsk("last"))
	items, err := ScanCodex(home, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Title != "first" || items[0].Preview != "last" {
		t.Fatalf("items = %+v", items)
	}
}

func TestPreviewKeepsWholeCharacters(t *testing.T) {
	if got := preview("naïveté", 3); got != "na…" {
		t.Fatalf("preview = %q", got)
	}
}
