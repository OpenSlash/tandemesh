package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/OpenSlash/tandemesh/internal/domain"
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
