package main

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/releasesig"
)

// releaseKey signs test releases in place of the release pipeline's key.
func releaseKey(t *testing.T) string {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	old := releasesig.PublicKey
	releasesig.PublicKey = base64.StdEncoding.EncodeToString(pub)
	t.Cleanup(func() { releasesig.PublicKey = old })
	return base64.StdEncoding.EncodeToString(priv.Seed())
}

// releaseServer serves one signed release the way GitHub lays it out.
func releaseServer(t *testing.T, key, asset string, binary []byte, checksum string) *httptest.Server {
	t.Helper()
	sums := []byte(checksum + "  " + asset + "\n")
	sig, err := releasesig.Sign("1.2.3", sums, key)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1.2.3/agentd-checksums.txt":
			_, _ = w.Write(sums)
		case "/v1.2.3/agentd-checksums.txt.sig":
			_, _ = w.Write([]byte(sig))
		case "/v1.2.3/" + asset:
			_, _ = w.Write(binary)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(ts.Close)
	return ts
}

func sha(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestUpgradeDownloadsOnlyAVerifiedRelease(t *testing.T) {
	key := releaseKey(t)
	binary := []byte("new agentd")
	good := releaseServer(t, key, agentdAsset(), binary, sha(binary))
	data, err := fetchVerified(context.Background(), good.Client(), good.URL, "1.2.3", agentdAsset())
	if err != nil || string(data) != "new agentd" {
		t.Fatalf("verified download = %q, %v", data, err)
	}
	bad := releaseServer(t, key, agentdAsset(), binary, sha([]byte("something else")))
	if _, err := fetchVerified(context.Background(), bad.Client(), bad.URL, "1.2.3", agentdAsset()); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("tampered download = %v", err)
	}
	if _, err := fetchVerified(context.Background(), good.Client(), good.URL, "1.2.3", "tandemesh-agentd-plan9-mips"); err == nil {
		t.Fatal("an asset missing from the checksums was accepted")
	}
}

func TestUpgradeRefusesChecksumsTheReleaseKeyDidNotSign(t *testing.T) {
	releaseKey(t)
	// A mirror that rewrites both the binary and the checksums, signing with
	// a key of its own.
	_, otherPriv, _ := ed25519.GenerateKey(nil)
	binary := []byte("evil agentd")
	mirror := releaseServer(t, base64.StdEncoding.EncodeToString(otherPriv.Seed()), agentdAsset(), binary, sha(binary))
	if _, err := fetchVerified(context.Background(), mirror.Client(), mirror.URL, "1.2.3", agentdAsset()); err == nil || !strings.Contains(err.Error(), "not signed by the release key") {
		t.Fatalf("forged release = %v", err)
	}
}

func TestReplaceBinarySwapsTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tandemesh-agentd")
	if err := os.WriteFile(path, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := replaceBinary(path, []byte("new")); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != "new" {
		t.Fatalf("binary = %q", got)
	}
	if _, err := os.Stat(path + ".new"); !os.IsNotExist(err) {
		t.Fatal("temporary file left behind")
	}
}

func TestUpgradeRefusesAgentdTheInstallerDidNotSetUp(t *testing.T) {
	// The test binary is not ~/.local/bin/tandemesh-agentd, as a desktop
	// app's bundled agentd is not.
	raw, _ := json.Marshal(agentdUpgrade{Version: "9.9.9", ReleaseURL: "https://example.invalid/releases"})
	if _, err := runUpgrade(context.Background(), raw); err == nil || !strings.Contains(err.Error(), "not set up by the installer") {
		t.Fatalf("upgrade = %v", err)
	}
	for _, bad := range []agentdUpgrade{{Version: "../../x", ReleaseURL: "https://x"}, {Version: "1.0.0", ReleaseURL: "file:///etc"}} {
		raw, _ := json.Marshal(bad)
		if _, err := runUpgrade(context.Background(), raw); err == nil || !strings.Contains(err.Error(), "invalid") {
			t.Fatalf("upgrade %+v = %v", bad, err)
		}
	}
}
