package api

import (
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/domain"
)

func msg(text string, payload map[string]any) domain.Event {
	if payload == nil {
		payload = map[string]any{}
	}
	payload["text"] = text
	return domain.Event{Type: "agent.message", Payload: payload}
}

func TestLastAgentReply(t *testing.T) {
	events := []domain.Event{
		msg("old ", map[string]any{"chunk": true, "messageId": "m1"}),
		msg("answer", map[string]any{"chunk": true, "messageId": "m1"}),
		{Type: "tool.call"},
		msg("thinking", map[string]any{"chunk": true, "role": "thought"}),
		msg("Fixed ", map[string]any{"chunk": true, "messageId": "m2"}),
		msg("the bug.", map[string]any{"chunk": true, "messageId": "m2"}),
		msg("prompt finished: end_turn", nil),
	}
	if got := lastAgentReply(events); got != "Fixed the bug." {
		t.Fatalf("reply = %q", got)
	}
	if got := lastAgentReply(nil); got != "" {
		t.Fatalf("empty reply = %q", got)
	}
}

func TestSummaryMarkdown(t *testing.T) {
	run := &domain.Run{ID: "run_1", Status: domain.RunSucceeded, Branch: "tandemesh/abc"}
	got := commentMarkdown(run, writebackDetail{Agent: "Codex", Reply: "Done."}, "", nil)
	for _, want := range []string{"成功", "Codex", "Done.", "<!-- tandemesh:run=run_1 -->"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
	for _, unwanted := range []string{"仓库", "查看执行详情", "  \n"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("unexpected %q in %q", unwanted, got)
		}
	}
	long := commentMarkdown(run, writebackDetail{Reply: strings.Repeat("字", maxReplyRunes+10)}, "", nil)
	if !strings.Contains(long, "…") {
		t.Errorf("long reply not truncated")
	}
}

func TestPublicRunURL(t *testing.T) {
	for _, tc := range []struct {
		cfg  config.Config
		want string
	}{
		{config.Config{BaseURL: "http://localhost:8080"}, ""},
		{config.Config{AppURL: "http://127.0.0.1:5173"}, ""},
		{config.Config{BaseURL: "http://localhost:8080", PublicURL: "https://mesh.example.com/"}, "https://mesh.example.com/runs/run_1"},
		{config.Config{AppURL: "https://app.example.com"}, "https://app.example.com/runs/run_1"},
	} {
		s := &Server{cfg: tc.cfg}
		if got := s.publicRunURL("run_1"); got != tc.want {
			t.Errorf("%+v: got %q, want %q", tc.cfg, got, tc.want)
		}
	}
}
