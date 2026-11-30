package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/credentials"
	"github.com/OpenSlash/tandemesh/internal/domain"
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

// testMachineToken registers machineID if needed and returns a machine token
// for it, as registration would.
func testMachineToken(t *testing.T, st *store.Store, machineID string) string {
	t.Helper()
	ctx := context.Background()
	if m, err := st.GetMachine(ctx, machineID); err != nil || m == nil {
		if err := st.UpsertMachine(ctx, &domain.Machine{ID: machineID, Name: machineID, Status: "online"}); err != nil {
			t.Fatal(err)
		}
	}
	token := "mtk_test_" + machineID
	if err := st.SetMachineTokenHash(ctx, machineID, hashMachineToken(token)); err != nil {
		t.Fatal(err)
	}
	return token
}

// machineDo sends a daemon request authenticated with a machine token.
func machineDo[T any](t *testing.T, method, url, token string, body any) T {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	}
	req, _ := http.NewRequest(method, url, reader)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(machineTokenHeader, token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		t.Fatalf("%s %s = %d %s", method, url, resp.StatusCode, out)
	}
	var result T
	if err := json.Unmarshal(out, &result); err != nil {
		t.Fatalf("decode %s: %v (%s)", url, err, out)
	}
	return result
}
