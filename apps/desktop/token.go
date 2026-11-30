package main

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
)

// planeSecrets are generated once per install and kept in the data directory,
// so the managed plane never runs on the public development defaults.
type planeSecrets struct {
	Local  string // browser and API access
	Join   string // agent registration
	Master string // credential encryption
}

func loadPlaneSecrets(dataDir string) (planeSecrets, error) {
	var s planeSecrets
	var err error
	if s.Local, err = loadOrCreateSecret(dataDir, "local.token"); err != nil {
		return s, err
	}
	if s.Join, err = loadOrCreateSecret(dataDir, "join.token"); err != nil {
		return s, err
	}
	if s.Master, err = loadOrCreateSecret(dataDir, "master.key"); err != nil {
		return s, err
	}
	return s, nil
}

func loadOrCreateSecret(dataDir, name string) (string, error) {
	path := filepath.Join(dataDir, name)
	if raw, err := os.ReadFile(path); err == nil {
		if token := strings.TrimSpace(string(raw)); token != "" {
			return token, nil
		}
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	token := hex.EncodeToString(buf)
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(token), 0o600); err != nil {
		return "", err
	}
	return token, nil
}
