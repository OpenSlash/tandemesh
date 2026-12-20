package api

import (
	"context"
	"net/http"
	"net/http/httptest"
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
