package store

import (
	"path/filepath"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestConnectionSyncDirectionRoundTrip(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "connections.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := t.Context()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	conn := &domain.Connection{
		ID: "conn_test", Provider: "linear",
		Name: "Linear", Status: domain.ConnectionConnected, SyncDirection: "read", Enabled: true,
	}
	if err := st.UpsertConnection(ctx, conn); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetConnection(ctx, "conn_test")
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.SyncDirection != "read" {
		t.Fatalf("connection = %+v", got)
	}
}

func TestDeleteConnectionRemovesItsBindings(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "cascade.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := t.Context()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"conn_a", "conn_b"} {
		if err := st.UpsertConnection(ctx, &domain.Connection{ID: id, Provider: "plane", Name: id, Instance: id, Enabled: true}); err != nil {
			t.Fatal(err)
		}
		if err := st.UpsertBinding(ctx, &domain.ResourceBinding{
			ID: "bind_" + id, WorkspaceID: "ws_default", ConnectionID: id, Provider: "plane",
			ExternalID: "ws/" + id, Name: id, Kind: "project", Direction: "read", Enabled: false,
		}); err != nil {
			t.Fatal(err)
		}
	}
	if ok, err := st.DeleteConnection(ctx, "conn_a"); err != nil || !ok {
		t.Fatalf("delete ok=%v err=%v", ok, err)
	}
	left, err := st.ListBindings(ctx, "ws_default", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 1 || left[0].ConnectionID != "conn_b" {
		t.Fatalf("bindings after delete = %+v", left)
	}

	// Rows orphaned before the cascade existed are pruned on migrate.
	if _, err := st.DB().ExecContext(ctx, `DELETE FROM connections WHERE id = 'conn_b'`); err != nil {
		t.Fatal(err)
	}
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if left, _ := st.ListBindings(ctx, "ws_default", ""); len(left) != 0 {
		t.Fatalf("orphaned bindings survived migrate: %+v", left)
	}
}

// Settings survive code that saves a connection rebuilt without them, and
// an emptied set stays empty.
func TestConnectionSettingsPersist(t *testing.T) {
	st := testStore(t)
	ctx := t.Context()
	c := &domain.Connection{ID: "conn_doc", Provider: "outline", Name: "Wiki", Enabled: true, Settings: map[string]string{"writeParent": "https://wiki.test/collection/eng"}}
	if err := st.UpsertConnection(ctx, c); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertConnection(ctx, &domain.Connection{ID: "conn_doc", Provider: "outline", Name: "Wiki", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	got, _ := st.GetConnection(ctx, "conn_doc")
	if got.Settings["writeParent"] != "https://wiki.test/collection/eng" {
		t.Fatalf("settings = %v", got.Settings)
	}
	got.Settings = map[string]string{}
	_ = st.UpsertConnection(ctx, got)
	if again, _ := st.GetConnection(ctx, "conn_doc"); len(again.Settings) != 0 {
		t.Fatalf("cleared settings = %v", again.Settings)
	}
}
