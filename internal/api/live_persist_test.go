package api

import (
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/store"
)

// A failed turn leaves its reason in the transcript.
func TestLiveErrorFrameIsKept(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	srv := New(config.Config{User: "alice", DBPath: dbPath}, st, nil, hub.New(), testRegistry(), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	now := time.Now()
	if err := st.CreateConversation(t.Context(), &domain.Conversation{ID: "conv-1", WorkspaceID: "ws_default", Title: "c", Provider: "deepseek", Status: "active", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	srv.live.conversations["host"] = "conv-1"
	srv.persistLiveFrame("host", []byte(`{"type":"error","payload":{"code":"acp_prompt","message":"rpc session/prompt: Authentication Fails"}}`))
	msgs, err := st.ListConversationMessages(t.Context(), "conv-1", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 1 || msgs[0].Kind != "error" || msgs[0].Text != "rpc session/prompt: Authentication Fails" {
		t.Fatalf("messages = %+v", msgs)
	}
}
