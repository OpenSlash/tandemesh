package store

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestResourceBindingRoundTrip(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "bindings.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := t.Context()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	binding := &domain.ResourceBinding{
		ID: "bind_test", WorkspaceID: "ws_default", ConnectionID: "conn_test",
		Provider: "github", ExternalID: "acme/api", Name: "acme/api",
		Kind: "repo", Direction: "read", Settings: map[string]string{"label": "agent"}, Enabled: true,
	}
	if err := st.UpsertBinding(ctx, binding); err != nil {
		t.Fatal(err)
	}
	items, err := st.ListBindings(ctx, "ws_default", "conn_test")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ExternalID != "acme/api" || items[0].Direction != "read" {
		t.Fatalf("bindings = %+v", items)
	}
	if items[0].Settings["label"] != "agent" {
		t.Fatalf("settings = %+v", items[0].Settings)
	}
}

func TestBindingSyncCursorRoundTrip(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "binding-cursor.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := t.Context()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	cursor, err := st.GetBindingSyncCursor(ctx, "conn_1", "bind_1")
	if err != nil || cursor.Cursor.IsZero() == false {
		t.Fatalf("empty cursor = %+v, %v", cursor, err)
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	cursor.Cursor = now
	cursor.LastSyncedAt = now
	if err := st.SaveBindingSyncCursor(ctx, cursor); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetBindingSyncCursor(ctx, "conn_1", "bind_1")
	if err != nil || !got.Cursor.Equal(now) {
		t.Fatalf("cursor = %+v, %v", got, err)
	}
}

func TestBindingThroughAnotherConnectionTakesItOver(t *testing.T) {
	st := testStore(t)
	ctx := t.Context()
	token := &domain.ResourceBinding{ID: "bind_token", WorkspaceID: "ws_default", ConnectionID: "conn_token", Provider: "github",
		ExternalID: "acme/api", Enabled: true, Settings: map[string]string{"backlink": "true"}}
	if err := st.UpsertBinding(ctx, token); err != nil {
		t.Fatal(err)
	}
	app := &domain.ResourceBinding{ID: "bind_app", WorkspaceID: "ws_default", ConnectionID: "conn_app", Provider: "github",
		ExternalID: "acme/api", Enabled: true}
	if err := st.UpsertBinding(ctx, app); err != nil {
		t.Fatal(err)
	}
	items, err := st.ListBindings(ctx, "ws_default", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ConnectionID != "conn_app" || items[0].ID != "bind_token" || items[0].Settings["backlink"] != "true" {
		t.Fatalf("bindings = %+v", items)
	}
	if app.ID != "bind_token" {
		t.Fatalf("caller sees id %q", app.ID)
	}
	// Another workspace may still bind the same repository separately.
	other := &domain.ResourceBinding{ID: "bind_other", WorkspaceID: "ws_other", ConnectionID: "conn_token", Provider: "github",
		ExternalID: "acme/api", Enabled: true}
	if err := st.UpsertBinding(ctx, other); err != nil {
		t.Fatal(err)
	}
	if found, err := st.FindBinding(ctx, "github", "acme/api"); err != nil || found == nil {
		t.Fatalf("find = %+v %v", found, err)
	}
}
