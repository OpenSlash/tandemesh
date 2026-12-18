package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/store"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

type stubReader struct{}

func (stubReader) ListAssigned(context.Context, integration.Credential, integration.ListOptions) ([]integration.WorkItem, error) {
	return []integration.WorkItem{{
		Ref: domain.WorkRef{
			Provider: "github", Instance: "acme/api", Type: "issue", ID: "11",
			URL: "https://github.com/acme/api/issues/11", Revision: "r1",
		},
		Title: "sync me", Body: "see ![image](asset:7f0c)", Labels: []string{"agent:fix"}, Assignee: "alice", Updated: time.Now().UTC(),
	}}, nil
}

func TestSyncWork(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "sync.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	reg := integration.NewRegistry()
	if err := reg.Register(&integration.Integration{
		Manifest: integration.Manifest{ID: "github", Kind: integration.KindTask},
		Reader:   stubReader{},
	}); err != nil {
		t.Fatal(err)
	}
	srv := New(config.Config{}, st, nil, hub.New(), reg, testVault(t, st, integration.Credential{Provider: "github", AccessToken: "tok"}), slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)

	body, _ := json.Marshal(map[string]string{"provider": "github"})
	resp, err := http.Post(ts.URL+"/api/v1/work/sync", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !bytes.Contains(raw, []byte(`"synced":1`)) {
		t.Fatalf("status = %d body=%s", resp.StatusCode, raw)
	}
	tasks, _ := st.ListTasks(t.Context(), store.TaskFilter{Limit: 10})
	if len(tasks) != 1 || tasks[0].Title != "sync me" {
		t.Fatalf("tasks = %+v", tasks)
	}
}

// Syncing again refreshes a task whose text was read differently before,
// such as images an older sync dropped, even at the same revision.
func TestSyncWorkRefreshesTextAtTheSameRevision(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "sync.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	item, _ := stubReader{}.ListAssigned(t.Context(), integration.Credential{}, integration.ListOptions{})
	if _, err := st.EnsureTaskIn(t.Context(), "ws_default", item[0].Ref, domain.Snapshot{Title: "sync me", Body: "old text"}); err != nil {
		t.Fatal(err)
	}
	reg := integration.NewRegistry()
	if err := reg.Register(&integration.Integration{
		Manifest: integration.Manifest{ID: "github", Kind: integration.KindTask},
		Reader:   stubReader{},
	}); err != nil {
		t.Fatal(err)
	}
	srv := New(config.Config{}, st, nil, hub.New(), reg, testVault(t, st, integration.Credential{Provider: "github", AccessToken: "tok"}), slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	body, _ := json.Marshal(map[string]string{"provider": "github"})
	resp, err := http.Post(ts.URL+"/api/v1/work/sync", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	task, _ := st.GetTask(t.Context(), store.TaskID(item[0].Ref))
	if task == nil || task.Body != item[0].Body {
		t.Fatalf("body after sync = %+v, want %q", task, item[0].Body)
	}
}

// twoRepoReader returns issues from two repositories whatever it is asked,
// as a platform that ignores the project filter would.
type twoRepoReader struct{}

func (twoRepoReader) ListAssigned(context.Context, integration.Credential, integration.ListOptions) ([]integration.WorkItem, error) {
	item := func(repo, id string) integration.WorkItem {
		return integration.WorkItem{
			Ref:   domain.WorkRef{Provider: "github", Instance: repo, Type: "issue", ID: id, Revision: "r1"},
			Title: repo + "#" + id, Updated: time.Now().UTC(),
		}
	}
	return []integration.WorkItem{item("acme/api", "1"), item("acme/web", "2")}, nil
}

func TestSyncKeepsOnlyBoundResources(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "sync.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	reg := integration.NewRegistry()
	if err := reg.Register(&integration.Integration{
		Manifest: integration.Manifest{ID: "github", Kind: integration.KindTask},
		Reader:   twoRepoReader{},
	}); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	if err := st.UpsertConnection(ctx, &domain.Connection{ID: "conn_gh", Provider: "github", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertBinding(ctx, &domain.ResourceBinding{
		ID: "bind_api", WorkspaceID: "ws_default", ConnectionID: "conn_gh", Provider: "github", ExternalID: "acme/api", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	vault := testVault(t, st, integration.Credential{Provider: "github", Subject: "conn_gh", AccessToken: "tok"})
	srv := New(config.Config{}, st, nil, hub.New(), reg, vault, slog.New(slog.NewTextHandler(io.Discard, nil)))
	srv.SyncConnections(ctx)
	tasks, _ := st.ListTasks(ctx, store.TaskFilter{Limit: 10})
	if len(tasks) != 1 || tasks[0].Instance != "acme/api" {
		t.Fatalf("tasks = %+v", tasks)
	}
}

// sinceReader records the Since each sync asks for.
type sinceReader struct{ since *[]time.Time }

func (r sinceReader) ListAssigned(_ context.Context, _ integration.Credential, opts integration.ListOptions) ([]integration.WorkItem, error) {
	*r.since = append(*r.since, opts.Since)
	return nil, nil
}

// A cursor written before full passes existed (closed issues were not synced)
// is read from the start once, then synced incrementally again.
func TestOldBindingCursorGetsOneFullPass(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "sync.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	var since []time.Time
	reg := integration.NewRegistry()
	if err := reg.Register(&integration.Integration{
		Manifest: integration.Manifest{ID: "github", Kind: integration.KindTask},
		Reader:   sinceReader{since: &since},
	}); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	if err := st.UpsertConnection(ctx, &domain.Connection{ID: "conn_gh", Provider: "github", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertBinding(ctx, &domain.ResourceBinding{
		ID: "bind_api", WorkspaceID: "ws_default", ConnectionID: "conn_gh", Provider: "github", ExternalID: "acme/api", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	old := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if err := st.SaveBindingSyncCursor(ctx, &domain.SyncCursor{ConnectionID: "conn_gh", BindingID: "bind_api", Cursor: old}); err != nil {
		t.Fatal(err)
	}
	vault := testVault(t, st, integration.Credential{Provider: "github", Subject: "conn_gh", AccessToken: "tok"})
	srv := New(config.Config{}, st, nil, hub.New(), reg, vault, slog.New(slog.NewTextHandler(io.Discard, nil)))
	srv.SyncConnections(ctx)
	srv.SyncConnections(ctx)
	if len(since) != 2 || !since[0].IsZero() {
		t.Fatalf("since = %v, want a full pass first", since)
	}
	cursor, _ := st.GetBindingSyncCursor(ctx, "conn_gh", "bind_api")
	if cursor.LastFullAt.IsZero() {
		t.Fatal("full pass not recorded")
	}
}
