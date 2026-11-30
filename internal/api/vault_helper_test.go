package api

import (
	"io"
	"log/slog"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/credentials"
	"github.com/OpenSlash/tandemesh/internal/integration"
	"github.com/OpenSlash/tandemesh/internal/store"
)

// testVault returns a vault holding the given connection credentials.
func testVault(t *testing.T, st *store.Store, creds ...integration.Credential) *credentials.Vault {
	t.Helper()
	vault, err := credentials.New(st, "test-secret", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	for _, cred := range creds {
		if err := vault.Put(t.Context(), cred); err != nil {
			t.Fatal(err)
		}
	}
	return vault
}
