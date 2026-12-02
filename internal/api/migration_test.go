package api

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/credentials"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/integration"
	"github.com/OpenSlash/tandemesh/internal/store"
)

type migrationPlane struct {
	url   string
	store *store.Store
	vault *credentials.Vault
}

// newMigrationPlane is a plane with its own database and master key.
func newMigrationPlane(t *testing.T, masterKey string) migrationPlane {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "plane.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	vault, err := credentials.New(st, masterKey, log)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(New(config.Config{User: "me"}, st, nil, hub.New(), testRegistry(), vault, log).Router())
	t.Cleanup(ts.Close)
	return migrationPlane{url: ts.URL, store: st, vault: vault}
}

func migrationPost(t *testing.T, url, passphrase string, body []byte) (int, []byte) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if passphrase != "" {
		req.Header.Set(migrationPassphraseHeader, passphrase)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, out
}

func exportBundle(t *testing.T, from migrationPlane, history bool) []byte {
	t.Helper()
	req, _ := json.Marshal(migrationExportRequest{Passphrase: "correct horse", History: history})
	status, bundle := migrationPost(t, from.url+"/api/v1/migration/export", "", req)
	if status != http.StatusOK {
		t.Fatalf("export = %d %s", status, bundle)
	}
	return bundle
}

func TestMigrationMovesSetupAndCredentialsToAnotherPlane(t *testing.T) {
	ctx := t.Context()
	from := newMigrationPlane(t, "local-master-key")
	to := newMigrationPlane(t, "cloud-master-key")
	if err := from.store.UpsertAgent(ctx, &domain.Agent{ID: "agt_review", WorkspaceID: "ws_default", Name: "Reviewer"}); err != nil {
		t.Fatal(err)
	}
	if err := from.vault.Put(ctx, integration.Credential{Provider: "github", Subject: "default", AccessToken: "ghp_secret"}); err != nil {
		t.Fatal(err)
	}
	if err := from.store.CreateRun(ctx, &domain.Run{ID: "run_old", AgentID: "agt_review", Work: domain.WorkRef{Provider: "local", Type: "task", ID: "1"}}); err != nil {
		t.Fatal(err)
	}

	bundle := exportBundle(t, from, false)
	if bytes.Contains(bundle, []byte("ghp_secret")) {
		t.Fatal("the bundle carries a credential in the clear")
	}
	if status, out := migrationPost(t, to.url+"/api/v1/migration/import", "wrong passphrase", bundle); status != http.StatusUnauthorized {
		t.Fatalf("wrong passphrase = %d %s", status, out)
	}
	status, out := migrationPost(t, to.url+"/api/v1/migration/import", "correct horse", bundle)
	if status != http.StatusOK {
		t.Fatalf("import = %d %s", status, out)
	}

	if agent, _ := to.store.GetAgent(ctx, "agt_review"); agent == nil || agent.Name != "Reviewer" {
		t.Fatalf("agent = %+v", agent)
	}
	cred, ok, err := to.vault.Get(ctx, "github", "default")
	if err != nil || !ok || cred.AccessToken != "ghp_secret" {
		t.Fatalf("credential under the new master key = %+v %v %v", cred, ok, err)
	}
	if run, _ := to.store.GetRun(ctx, "run_old"); run != nil {
		t.Fatal("history moved without being asked for")
	}

	// Importing again changes nothing; history comes when asked for.
	status, out = migrationPost(t, to.url+"/api/v1/migration/import", "correct horse", bundle)
	var again struct{ Total int }
	_ = json.Unmarshal(out, &again)
	if status != http.StatusOK || again.Total != 0 {
		t.Fatalf("second import = %d %s", status, out)
	}
	migrationPost(t, to.url+"/api/v1/migration/import", "correct horse", exportBundle(t, from, true))
	if run, _ := to.store.GetRun(ctx, "run_old"); run == nil {
		t.Fatal("history was not imported")
	}
}

func TestMigrationImportRejectsTablesOutsideTheBundleFormat(t *testing.T) {
	to := newMigrationPlane(t, "cloud-master-key")
	bundle, _ := json.Marshal(migrationBundle{Format: migrationFormat, Version: 1,
		Tables: map[string][]map[string]any{"machines": {{"id": "mch_x"}}}})
	if status, out := migrationPost(t, to.url+"/api/v1/migration/import", "", bundle); status != http.StatusBadRequest {
		t.Fatalf("import = %d %s", status, out)
	}
}

func TestMigrationTablesExistInTheSchema(t *testing.T) {
	plane := newMigrationPlane(t, "k")
	for _, table := range append(append([]string{}, store.MigrationConfigTables...), store.MigrationHistoryTables...) {
		if _, err := plane.store.DumpTable(t.Context(), table); err != nil {
			t.Errorf("%s: %v", table, err)
		}
	}
}
