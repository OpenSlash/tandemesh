// Package releasesig signs and verifies agentd-checksums.txt with Ed25519,
// using the key that also signs desktop update manifests. The release
// pipeline holds the private key; agentd embeds the public key, so a mirror
// or a hijacked download cannot hand a machine binaries the release
// pipeline did not publish.
package releasesig

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

// PublicKey verifies release checksums. Builds of a fork set their own with
// -X github.com/OpenSlash/tandemesh/internal/releasesig.PublicKey=<base64>.
var PublicKey = "VVIEPM9Lw1JOnvNcOkeRRUNMWefUDBQKaCrkg3UVzYU="

// ChecksumsFile and SignatureFile are the release assets involved.
const (
	ChecksumsFile = "agentd-checksums.txt"
	SignatureFile = ChecksumsFile + ".sig"
)

// Message is what gets signed. The version is part of it, so an older
// release's checksums cannot be passed off as a newer one's.
// scripts/install-agentd.sh builds the same bytes.
func Message(version string, checksums []byte) ([]byte, error) {
	if version == "" || strings.ContainsAny(version, "\r\n") {
		return nil, errors.New("version must be a single non-empty line")
	}
	return append([]byte("tandemesh-agentd-checksums-v1\n"+version+"\n"), checksums...), nil
}

// Sign returns the base64 signature with a base64 Ed25519 private key (seed or full key).
func Sign(version string, checksums []byte, privateKey string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(privateKey))
	if err != nil {
		return "", fmt.Errorf("decode private key: %w", err)
	}
	var key ed25519.PrivateKey
	switch len(raw) {
	case ed25519.SeedSize:
		key = ed25519.NewKeyFromSeed(raw)
	case ed25519.PrivateKeySize:
		key = ed25519.PrivateKey(raw)
	default:
		return "", fmt.Errorf("private key is %d bytes, want %d or %d", len(raw), ed25519.SeedSize, ed25519.PrivateKeySize)
	}
	msg, err := Message(version, checksums)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(ed25519.Sign(key, msg)), nil
}

// Verify checks a base64 signature of a release's checksums against PublicKey.
func Verify(version string, checksums []byte, signature string) error {
	pub, err := base64.StdEncoding.DecodeString(PublicKey)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return errors.New("release public key is invalid")
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(signature))
	if err != nil || len(sig) != ed25519.SignatureSize {
		return errors.New("release signature is malformed")
	}
	msg, err := Message(version, checksums)
	if err != nil {
		return err
	}
	if !ed25519.Verify(ed25519.PublicKey(pub), msg, sig) {
		return fmt.Errorf("checksums of release %s are not signed by the release key", version)
	}
	return nil
}
