package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/history"
)

// A native conversation whose session file is gone still lists an empty
// transcript; mobile clients read items.length.
func TestConversationTranscriptWithoutSessionFileIsEmptyList(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	srv, st := liveTranscript(t)
	now := time.Now()
	if err := st.CreateConversation(t.Context(), &domain.Conversation{ID: "conv-native", WorkspaceID: "ws_default", Title: "n", Provider: "codex", Transport: "native", BackendSessionID: "missing-session", Status: "disconnected", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", "conv-native")
	req := httptest.NewRequest(http.MethodGet, "/api/v1/conversations/conv-native/transcript", nil)
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	rec := httptest.NewRecorder()
	srv.conversationTranscript(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

// Frames carry the bridge session id, but Codex names its file after its own
// thread id, which only the keepalive reports.
func TestConversationTranscriptUsesRuntimeSessionID(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".codex", "sessions", "2026", "12", "20")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	line := `{"type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"from codex"}]}}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "rollout-2026-12-20T01-52-33-thread-1.jsonl"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	srv, st := liveTranscript(t)
	now := time.Now()
	if err := st.CreateConversation(t.Context(), &domain.Conversation{ID: "conv-native", WorkspaceID: "ws_default", Title: "n", Provider: "codex", Transport: "native", Status: "active", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	srv.live.conversations["native-host"] = "conv-native"
	srv.persistLiveFrame("native-host", []byte(`{"type":"keepalive","sid":"bridge-1","payload":{"runtime_session_id":"thread-1"}}`))
	srv.persistLiveFrame("native-host", []byte(`{"type":"output","sid":"bridge-1","payload":{}}`))

	conversation, err := st.GetConversation(t.Context(), "conv-native")
	if err != nil || conversation.BackendSessionID != "bridge-1" {
		t.Fatalf("resume id = %+v, %v", conversation, err)
	}
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", "conv-native")
	req := httptest.NewRequest(http.MethodGet, "/api/v1/conversations/conv-native/transcript", nil)
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	rec := httptest.NewRecorder()
	srv.conversationTranscript(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "from codex") {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

// Resume hands the bridge the agent's own thread id, not the bridge session
// id the frames carried, so Codex reopens the same thread.
func TestResumeNativeConversationUsesRuntimeSessionID(t *testing.T) {
	srv, st := liveTranscript(t)
	now := time.Now()
	if err := st.CreateConversation(t.Context(), &domain.Conversation{ID: "conv-native", WorkspaceID: "ws_default", Title: "n", Provider: "codex", Transport: "native", BackendSessionID: "bridge-1", Status: "disconnected", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetConversationRuntimeSession(t.Context(), "conv-native", "thread-1"); err != nil {
		t.Fatal(err)
	}
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", "conv-native")
	req := httptest.NewRequest(http.MethodPost, "/api/v1/conversations/conv-native/resume", nil)
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	// No machine is bound, so the start fails after the binding is saved.
	srv.resumeConversation(httptest.NewRecorder(), req)
	conversation, err := st.GetConversation(t.Context(), "conv-native")
	if err != nil || conversation.BackendSessionID != "thread-1" {
		t.Fatalf("resume id = %+v, %v", conversation, err)
	}
}

func TestWithNativeMessagesFillsWhatWasNotRelayed(t *testing.T) {
	base := time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)
	at := func(minute int) time.Time { return base.Add(time.Duration(minute) * time.Minute) }
	stored := func() []*domain.ConversationMessage {
		return []*domain.ConversationMessage{
			{ID: "1", Role: "user", Kind: "text", Text: "go on", CreatedAt: at(30)},
			{ID: "2", Role: "assistant", Kind: "activity", Text: "{}", CreatedAt: at(31)},
			{ID: "3", Role: "assistant", Kind: "text", Text: "First part.Sec", CreatedAt: at(32)},
			{ID: "3b", Role: "assistant", Kind: "text", Text: "ond part.", CreatedAt: at(45)},
			{ID: "3c", Role: "assistant", Kind: "activity", Text: "{}", CreatedAt: at(46)},
			{ID: "4", Role: "assistant", Kind: "text", Text: "the connection went away here", CreatedAt: at(50)},
		}
	}
	say := func(minute int, role, text string) history.TranscriptMessage {
		return history.TranscriptMessage{Role: role, Text: text, At: at(minute).Format(time.RFC3339Nano)}
	}
	native := []history.TranscriptMessage{
		say(0, "user", "go on"),
		say(1, "assistant", "Earlier one."),
		say(2, "assistant", "Earlier two."),
		say(30, "user", "go on"),
		say(32, "assistant", "First part."),
		say(52, "assistant", "Second part."),
		say(53, "assistant", "Before the connection went away here, and after."),
		say(80, "user", "<command-name>/clear</command-name>"),
		say(90, "user", "typed in the terminal"),
	}
	var got []string
	for _, message := range withNativeMessages(stored(), native, "c") {
		got = append(got, message.Role+":"+message.Text)
	}
	want := []string{
		"user:go on", "assistant:Earlier one.", "assistant:\n\nEarlier two.",
		"user:go on", "assistant:{}", "assistant:First part.Second part.", "assistant:{}",
		"assistant:Before the connection went away here, and after.",
		"user:typed in the terminal",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	if same := withNativeMessages(stored(), nil, "c"); len(same) != 6 {
		t.Fatalf("without a session file: %d messages", len(same))
	}
}

func TestCompleteReply(t *testing.T) {
	const reply = "The tests pass now, and the build is clean again."
	for _, tt := range []struct{ name, relayed, want string }{
		{"left early", "Done before. The tests pass now, and", "Done before. " + reply},
		{"came late", "and the build is clean again. Next one.", reply + " Next one."},
		{"unrelated", "Something else entirely was said here.", ""},
		{"only a few letters alike", "Look at this: The te", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got, _ := completeReply(tt.relayed, reply); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}
