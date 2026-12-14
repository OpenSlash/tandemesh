package api

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/integration/plane"
	"github.com/OpenSlash/tandemesh/internal/store"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func TestPlanePollingDispatchesNewCommentsOnUnchangedWorkItem(t *testing.T) {
	t.Run("new binding", func(t *testing.T) { testPlanePollingComments(t, false) })
	t.Run("existing binding", func(t *testing.T) { testPlanePollingComments(t, true) })
}

func testPlanePollingComments(t *testing.T, existingBinding bool) {
	ctx := t.Context()
	now := time.Now().UTC().Truncate(time.Millisecond)
	type comment struct {
		ID        string    `json:"id"`
		Body      string    `json:"comment_stripped"`
		Author    string    `json:"created_by"`
		Source    string    `json:"external_source,omitempty"`
		CreatedAt time.Time `json:"created_at"`
	}
	historical := comment{ID: "old", Body: "/run historical", Author: "alice", CreatedAt: now.Add(-time.Hour)}
	var mu sync.Mutex
	var recent []comment
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/work-items/"):
			_ = json.NewEncoder(w).Encode([]map[string]any{{"id": "work", "name": "Example", "updated_at": now.Add(-time.Hour)}})
		case strings.HasSuffix(r.URL.Path, "/issues/work/comments/"):
			if r.URL.Query().Get("cursor") == "next" {
				_ = json.NewEncoder(w).Encode(map[string]any{"results": recent})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []comment{historical}, "next_cursor": "next", "next_page_results": true,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(remote.Close)

	st, err := store.Open(filepath.Join(t.TempDir(), "sync.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertConnection(ctx, &domain.Connection{ID: "conn_plane", Provider: "plane", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertBinding(ctx, &domain.ResourceBinding{
		ID: "bind_plane", ConnectionID: "conn_plane", WorkspaceID: "ws_default",
		Provider: "plane", ExternalID: "acme/p1", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	wantInitialSync := 1
	if existingBinding {
		ref := domain.WorkRef{Provider: "plane", Instance: "acme/p1", Type: "issue", ID: "work"}
		if _, err := st.EnsureTaskIn(ctx, "ws_default", ref, domain.Snapshot{Title: "Example"}); err != nil {
			t.Fatal(err)
		}
		if err := st.SaveBindingSyncCursor(ctx, &domain.SyncCursor{
			ConnectionID: "conn_plane", BindingID: "bind_plane",
			Cursor: now.Add(-time.Hour), LastFullAt: now.Add(-3 * time.Hour),
		}); err != nil {
			t.Fatal(err)
		}
		wantInitialSync = 0
	}
	a := domain.Automation{
		ID: "comment", ConnectionID: "conn_plane", WorkspaceID: "ws_default", Provider: "plane",
		Instance: "acme/p1", Enabled: true, TriggerKind: domain.TriggerComment, TriggerValue: "/run",
		AgentID: "agent1", Writeback: map[string]any{"commentUsers": "alice"}, CreatedAt: now.Add(-2 * time.Hour),
	}
	if err := st.UpsertAutomation(ctx, &a); err != nil {
		t.Fatal(err)
	}
	a.ID, a.Instance = "other_project", "acme/p2"
	if err := st.UpsertAutomation(ctx, &a); err != nil {
		t.Fatal(err)
	}
	a.ID, a.Instance, a.Enabled = "disabled", "acme/p1", false
	if err := st.UpsertAutomation(ctx, &a); err != nil {
		t.Fatal(err)
	}
	reg := integration.NewRegistry()
	if err := reg.Register(plane.New("")); err != nil {
		t.Fatal(err)
	}
	vault := testVault(t, st, integration.Credential{
		Provider: "plane", Subject: "conn_plane", AccessToken: "token", BaseURL: remote.URL,
	})
	srv := New(config.Config{WebhookDebounce: time.Hour}, st, nil, hub.New(), reg, vault, slog.New(slog.NewTextHandler(io.Discard, nil)))
	checkRuns := func(want int) []*domain.Run {
		t.Helper()
		runs, err := st.ListRuns(ctx, "ws_default", "", 20)
		if err != nil || len(runs) != want {
			t.Fatalf("got %d runs, want %d: %v", len(runs), want, err)
		}
		return runs
	}
	if count := srv.SyncConnections(ctx); count != wantInitialSync {
		t.Fatalf("initial sync imported %d items, want %d", count, wantInitialSync)
	}
	checkRuns(0)

	mu.Lock()
	fresh := time.Now().UTC().Add(time.Second)
	recent = []comment{
		{ID: "new1", Body: "/run first", Author: "alice", CreatedAt: fresh},
		{ID: "new2", Body: "/run second", Author: "alice", CreatedAt: fresh},
		{ID: "wrong-command", Body: "ordinary comment", Author: "alice", CreatedAt: fresh},
		{ID: "wrong-author", Body: "/run rejected", Author: "bob", CreatedAt: fresh},
		{ID: "echo", Body: "/run echo", Author: "alice", Source: "tandemesh", CreatedAt: fresh},
	}
	mu.Unlock()
	if count := srv.SyncConnections(ctx); count != 0 {
		t.Fatalf("unchanged work item was refreshed: %d", count)
	}
	runs := checkRuns(2)
	prompts := map[string]bool{}
	for _, run := range runs {
		if run.AutomationID != "comment" || run.Work.ID != "work" || run.TaskID == "" {
			t.Fatalf("run is not linked to the matching automation and parent work item: %+v", run)
		}
		_, body, _ := strings.Cut(run.Prompt, "\n\n> ")
		prompts[body] = true
	}
	if !prompts["/run first"] || !prompts["/run second"] {
		t.Fatalf("run prompts = %v", prompts)
	}

	mu.Lock()
	recent[0].Body = "/run edited"
	recent[2].Body = "/run edited to match"
	mu.Unlock()
	srv.SyncConnections(ctx)
	checkRuns(2)
}
