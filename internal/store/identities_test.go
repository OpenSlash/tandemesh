package store

import (
	"path/filepath"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestExternalIdentityResolve(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "identities.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := t.Context()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	identity := &domain.ExternalIdentity{
		ID: "ext_1", WorkspaceID: "ws_default", Provider: "github",
		ExternalID: "12345", Login: "alice", Email: "alice@example.com", MemberID: "alice",
	}
	if err := st.UpsertExternalIdentity(ctx, identity); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"12345", "alice"} {
		got, err := st.ResolveExternalIdentity(ctx, "ws_default", "github", key)
		if err != nil || got == nil || got.MemberID != "alice" {
			t.Fatalf("resolve %s = %+v, %v", key, got, err)
		}
	}
	items, err := st.ListExternalIdentities(ctx, "ws_default", "github")
	if err != nil || len(items) != 1 {
		t.Fatalf("items = %+v, %v", items, err)
	}
}

func TestMemberIdentityRoundTrip(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "member-identities.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := t.Context()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	identity := &domain.MemberIdentity{
		ID: "mid_1", WorkspaceID: "ws_default", MemberID: "alice", Provider: "github",
		ExternalID: "123", Login: "alice", CredentialSubject: "mid:mid_1",
	}
	if err := st.UpsertMemberIdentity(ctx, identity); err != nil {
		t.Fatal(err)
	}
	items, err := st.ListMemberIdentities(ctx, "alice")
	if err != nil || len(items) != 1 || items[0].Provider != "github" {
		t.Fatalf("items = %+v, err = %v", items, err)
	}
}

func TestMemberIdentityIsOnePerServer(t *testing.T) {
	st := testStore(t)
	ctx := t.Context()
	link := func(id, workspace, server string) *domain.MemberIdentity {
		identity := &domain.MemberIdentity{ID: id, WorkspaceID: workspace, MemberID: "me", Provider: "plane",
			BaseURL: server, ExternalID: "u-1", Login: "alice", CredentialSubject: "mid:" + id}
		if err := st.UpsertMemberIdentity(ctx, identity); err != nil {
			t.Fatal(err)
		}
		return identity
	}
	first := link("mid_a", "ws_one", "https://plane.example.test")
	again := link("mid_b", "ws_two", "https://plane.example.test")
	if again.ID != first.ID {
		t.Fatalf("relinking from another workspace made %s, want %s", again.ID, first.ID)
	}
	link("mid_c", "ws_one", "https://other.example.test")
	items, err := st.ListMemberIdentities(ctx, "me")
	if err != nil || len(items) != 2 {
		t.Fatalf("items = %+v, %v", items, err)
	}
}

func TestMigrateMergesPerWorkspaceIdentities(t *testing.T) {
	st := testStore(t)
	ctx := t.Context()
	// Databases from before kept one copy of an account per workspace.
	if _, err := st.db.ExecContext(ctx, `DROP INDEX member_identities_account_idx`); err != nil {
		t.Fatal(err)
	}
	for i, id := range []string{"mid_old", "mid_new"} {
		if _, err := st.db.ExecContext(ctx, `INSERT INTO member_identities
			(id, workspace_id, member_id, provider, external_id, login, credential_subject, created_at_ms, updated_at_ms)
			VALUES (?, ?, 'me', 'plane', 'u-1', 'alice', ?, ?, ?)`, id, "ws_"+id, "mid:"+id, i, i); err != nil {
			t.Fatal(err)
		}
		if err := st.PutCredential(ctx, "plane", "mid:"+id, "token", "secret", nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	items, err := st.ListMemberIdentities(ctx, "me")
	if err != nil || len(items) != 1 || items[0].ID != "mid_new" {
		t.Fatalf("items = %+v, %v", items, err)
	}
	if _, _, _, _, ok, _ := st.GetCredential(ctx, "plane", "mid:mid_old"); ok {
		t.Fatal("the dropped copy's token was kept")
	}
	if _, _, _, _, ok, _ := st.GetCredential(ctx, "plane", "mid:mid_new"); !ok {
		t.Fatal("the kept copy lost its token")
	}
}
