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
	for _, want := range []string{"✅ **Codex**", "Done.", "<!-- tandemesh:run=run_1 -->"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
	for _, unwanted := range []string{"Repository", "View the run", "  \n"} {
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
		{config.Config{Listen: ":8080"}, ""},
		{config.Config{AppURL: "http://127.0.0.1:5173"}, ""},
		{config.Config{Listen: ":8080", PublicURL: "https://mesh.example.com/"}, "https://mesh.example.com/runs/run_1"},
		{config.Config{AppURL: "https://app.example.com"}, "https://app.example.com/runs/run_1"},
	} {
		s := &Server{cfg: tc.cfg}
		if got := s.publicRunURL("run_1"); got != tc.want {
			t.Errorf("%+v: got %q, want %q", tc.cfg, got, tc.want)
		}
	}
}

// The project decides whether results go to the platform; a person who sent
// their own comment there with a mention gets the answer there regardless.
func TestProjectDecidesCommentWriteback(t *testing.T) {
	_, st, srv := newGroupTestServer(t)
	ctx := t.Context()
	auto := &domain.Automation{ID: "auto_c", Writeback: map[string]any{}}
	binding := &domain.ResourceBinding{Settings: map[string]string{}}
	ok := &domain.Run{ID: "run_ok", Status: domain.RunSucceeded}
	failed := &domain.Run{ID: "run_failed", Status: domain.RunFailed}
	for _, tc := range []struct {
		setting string
		auto    *domain.Automation
		run     *domain.Run
		want    bool
	}{
		{"", auto, ok, true},
		{"", nil, ok, false},
		{"off", auto, ok, false},
		{"success", auto, failed, false},
		{"success", nil, ok, true},
		{"always", nil, failed, true},
	} {
		binding.Settings[settingWritebackComment] = tc.setting
		if got := srv.writesComment(ctx, tc.run, tc.auto, binding); got != tc.want {
			t.Errorf("setting %q, automation %v, %s: got %v", tc.setting, tc.auto != nil, tc.run.Status, got)
		}
	}
	binding.Settings[settingWritebackComment] = "off"
	if _, err := st.ClaimIdempotency(ctx, explicitCommentKey+ok.ID, ok.ID); err != nil {
		t.Fatal(err)
	}
	if !srv.writesComment(ctx, ok, auto, binding) {
		t.Fatal("a reply asked for on the platform was not written back")
	}
}
