package releasesig

import (
	"crypto/ed25519"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// useTestKey swaps in a fresh key pair and returns its private seed.
func useTestKey(t *testing.T) string {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	old := PublicKey
	PublicKey = base64.StdEncoding.EncodeToString(pub)
	t.Cleanup(func() { PublicKey = old })
	return base64.StdEncoding.EncodeToString(priv.Seed())
}

func TestSignedChecksumsVerifyOnlyForTheirRelease(t *testing.T) {
	key := useTestKey(t)
	sums := []byte("abc  tandemesh-agentd-linux-amd64\n")
	sig, err := Sign("0.2.0", sums, key)
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify("0.2.0", sums, sig); err != nil {
		t.Fatalf("verify = %v", err)
	}
	if Verify("0.2.0", []byte("evil  tandemesh-agentd-linux-amd64\n"), sig) == nil {
		t.Fatal("tampered checksums verified")
	}
	if Verify("0.3.0", sums, sig) == nil {
		t.Fatal("an older release's checksums passed for a newer one")
	}
	if Verify("0.2.0", sums, "not base64!") == nil {
		t.Fatal("malformed signature verified")
	}
}

func TestTheEmbeddedKeyIsUsable(t *testing.T) {
	raw, err := base64.StdEncoding.DecodeString(PublicKey)
	if err != nil || len(raw) != ed25519.PublicKeySize {
		t.Fatalf("PublicKey = %q", PublicKey)
	}
}

// The shell installer checks the signature with openssl, which takes the
// key as SubjectPublicKeyInfo; it must be the same key.
func TestInstallScriptEmbedsTheSameKey(t *testing.T) {
	raw, _ := base64.StdEncoding.DecodeString(PublicKey)
	spki := base64.StdEncoding.EncodeToString(append([]byte{0x30, 0x2a, 0x30, 0x05, 0x06, 0x03, 0x2b, 0x65, 0x70, 0x03, 0x21, 0x00}, raw...))
	script, err := os.ReadFile(filepath.Join("..", "..", "scripts", "install-agentd.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(script), "RELEASE_KEY="+spki+"\n") {
		t.Fatalf("install-agentd.sh does not embed %s", spki)
	}
}
