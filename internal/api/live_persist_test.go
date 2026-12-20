package api

import (
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/store"
)

func liveTranscript(t *testing.T) (*Server, *store.Store) {
	t.Helper()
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
	return srv, st
}

// A failed turn leaves its reason in the transcript.
func TestLiveErrorFrameIsKept(t *testing.T) {
	srv, st := liveTranscript(t)
	srv.persistLiveFrame("host", []byte(`{"type":"error","payload":{"code":"acp_prompt","message":"rpc session/prompt: Authentication Fails"}}`))
	msgs, err := st.ListConversationMessages(t.Context(), "conv-1", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 1 || msgs[0].Kind != "error" || msgs[0].Text != "rpc session/prompt: Authentication Fails" {
		t.Fatalf("messages = %+v", msgs)
	}
}

func TestDirectActivityReplay(t *testing.T) {
	srv, st := liveTranscript(t)
	srv.live.setTurn("host", "t1")
	frame := `{"type":"activity","payload":{"id":"01H00000000000000000000000","revision":1,"kind":"tool","title":"Read","source":"native","status":"started","rawInput":"private"}}`
	done := strings.NewReplacer(`"revision":1`, `"revision":2`, "started", "returned").Replace(frame)
	for _, f := range []string{frame, done, frame} {
		wire := srv.directActivity("host", []byte(f))
		if wire == nil || strings.Contains(string(wire), "private") {
			t.Fatalf("unexpected frame %s", wire)
		}
	}
	if srv.directActivity("host", []byte(strings.Replace(frame, "started", "invented", 1))) != nil {
		t.Fatal("relayed invalid status")
	}
	msgs, err := st.ListConversationMessages(t.Context(), "conv-1", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 1 || msgs[0].Kind != "activity" || msgs[0].TurnID != "t1" || !strings.Contains(msgs[0].Text, "returned") || strings.Contains(msgs[0].Text, "private") {
		t.Fatalf("messages=%+v", msgs)
	}
}
