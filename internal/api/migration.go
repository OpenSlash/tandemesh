package api

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/store"
)

// A migration bundle moves one plane's setup (and optionally its history)
// to another, e.g. from the desktop's local plane to a cloud plane.
// Credentials leave the plane re-encrypted with a passphrase, never in the
// clear and never under this plane's master key.
type migrationBundle struct {
	Format       string                      `json:"format"`
	Version      int                         `json:"version"`
	PlaneVersion string                      `json:"planeVersion"`
	CreatedAtMs  int64                       `json:"createdAtMs"`
	History      bool                        `json:"history"`
	Salt         string                      `json:"salt"`
	Iterations   int                         `json:"iterations"`
	Tables       map[string][]map[string]any `json:"tables"`
}

const (
	migrationFormat     = "tandemesh-migration"
	migrationIterations = 600_000
	// migrationPassphraseHeader carries the import passphrase; the body is the bundle.
	migrationPassphraseHeader = "X-Tandemesh-Passphrase"
)

type migrationExportRequest struct {
	Passphrase string `json:"passphrase"`
	History    bool   `json:"history"`
}

func migrationKey(passphrase string, salt []byte, iterations int) (cipher.AEAD, error) {
	if len(passphrase) < 8 {
		return nil, errors.New("passphrase must be at least 8 characters")
	}
	key, err := pbkdf2.Key(sha256.New, passphrase, salt, iterations, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func (s *Server) exportMigration(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "ws_default") {
		return
	}
	var req migrationExportRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_RAND", err.Error())
		return
	}
	aead, err := migrationKey(req.Passphrase, salt, migrationIterations)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "E_PASSPHRASE", err.Error())
		return
	}
	tables := store.MigrationConfigTables
	if req.History {
		tables = append(append([]string{}, tables...), store.MigrationHistoryTables...)
	}
	bundle := migrationBundle{
		Format: migrationFormat, Version: 1, PlaneVersion: Version, CreatedAtMs: time.Now().UnixMilli(),
		History: req.History, Salt: base64.StdEncoding.EncodeToString(salt), Iterations: migrationIterations,
		Tables: map[string][]map[string]any{},
	}
	for _, table := range tables {
		rows, err := s.store.DumpTable(r.Context(), table)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return
		}
		if len(rows) > 0 {
			bundle.Tables[table] = rows
		}
	}
	for _, row := range bundle.Tables["credentials"] {
		ciphertext, _ := row["ciphertext"].(string)
		if s.vault == nil {
			writeErr(w, http.StatusInternalServerError, "E_VAULT", "credential vault unavailable")
			return
		}
		plain, err := s.vault.Open(ciphertext)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "E_VAULT", fmt.Sprintf("credential %v: %v", row["provider"], err))
			return
		}
		nonce := make([]byte, aead.NonceSize())
		if _, err := rand.Read(nonce); err != nil {
			writeErr(w, http.StatusInternalServerError, "E_RAND", err.Error())
			return
		}
		row["ciphertext"] = "p1:" + base64.StdEncoding.EncodeToString(aead.Seal(nonce, nonce, plain, nil))
	}
	w.Header().Set("Content-Disposition", `attachment; filename="tandemesh-migration.json"`)
	writeJSON(w, http.StatusOK, bundle)
}

// migrationValue keeps only plain column values from the untrusted bundle.
func migrationValue(v any) (any, error) {
	switch x := v.(type) {
	case nil, string, bool:
		return x, nil
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return n, nil
		}
		return x.Float64()
	}
	return nil, fmt.Errorf("unsupported value %T", v)
}

func (s *Server) importMigration(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "ws_default") {
		return
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<30))
	dec.UseNumber()
	var bundle migrationBundle
	if err := dec.Decode(&bundle); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if bundle.Format != migrationFormat || bundle.Version != 1 {
		writeErr(w, http.StatusBadRequest, "E_FORMAT", "not a Tandemesh migration bundle")
		return
	}
	for table, rows := range bundle.Tables {
		for _, row := range rows {
			for col, v := range row {
				value, err := migrationValue(v)
				if err != nil {
					writeErr(w, http.StatusBadRequest, "E_FORMAT", fmt.Sprintf("%s.%s: %v", table, col, err))
					return
				}
				row[col] = value
			}
		}
	}
	if creds := bundle.Tables["credentials"]; len(creds) > 0 {
		salt, err := base64.StdEncoding.DecodeString(bundle.Salt)
		if err != nil || bundle.Iterations < 100_000 {
			writeErr(w, http.StatusBadRequest, "E_FORMAT", "bundle key parameters are invalid")
			return
		}
		aead, err := migrationKey(r.Header.Get(migrationPassphraseHeader), salt, bundle.Iterations)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "E_PASSPHRASE", err.Error())
			return
		}
		if s.vault == nil {
			writeErr(w, http.StatusInternalServerError, "E_VAULT", "credential vault unavailable")
			return
		}
		for _, row := range creds {
			ciphertext, _ := row["ciphertext"].(string)
			raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(ciphertext, "p1:"))
			if err != nil || len(raw) < aead.NonceSize() {
				writeErr(w, http.StatusBadRequest, "E_FORMAT", "credential is malformed")
				return
			}
			plain, err := aead.Open(nil, raw[:aead.NonceSize()], raw[aead.NonceSize():], nil)
			if err != nil {
				writeErr(w, http.StatusUnauthorized, "E_PASSPHRASE", "wrong passphrase")
				return
			}
			if row["ciphertext"], err = s.vault.Seal(plain); err != nil {
				writeErr(w, http.StatusInternalServerError, "E_VAULT", err.Error())
				return
			}
		}
	}
	order := append(append([]string{}, store.MigrationConfigTables...), store.MigrationHistoryTables...)
	for table := range bundle.Tables {
		if !slices.Contains(order, table) {
			writeErr(w, http.StatusBadRequest, "E_FORMAT", fmt.Sprintf("table %q is not part of a migration", table))
			return
		}
	}
	inserted, err := s.store.LoadTables(r.Context(), order, bundle.Tables)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	total := 0
	for _, n := range inserted {
		total += n
	}
	s.log.Info("migration imported", "rows", total, "from", bundle.PlaneVersion, "history", bundle.History)
	writeJSON(w, http.StatusOK, map[string]any{"imported": inserted, "total": total})
}
