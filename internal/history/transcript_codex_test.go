package history

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
