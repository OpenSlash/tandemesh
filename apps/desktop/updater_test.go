package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"strings"
	"testing"
	"time"

	"changeme/updatesig"
)

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"0.1.0", "0.2.0", -1},
		{"1.0.0", "1.0.0", 0},
		{"2.0.0", "1.9.9", 1},
		{"v0.2.0", "0.1.0-8-g02029c9", 1},
		{"0.1.0", "0.1.0-8-g02029c9", 0},
		{"0.2.0", "0.2.0-rc.1", 1},
		{"0.2.0-rc.1", "0.2.0", -1},
		{"0.2.0-rc.2", "0.2.0-rc.1", 1},
		{"v0.2.0-rc.9", "0.2.0-rc.11", -1},
		{"0.2.0-rc.11-9-g02029c9", "0.2.0-rc.11", 0},
		{"0.2.0-rc.11-9-g02029c9", "0.2.0-rc.12", -1},
		{"0.2.0-rc.1", "0.1.0-77-g02029c9", 1},
	}
	for _, tt := range tests {
		if got := compareVersions(tt.a, tt.b); got != tt.want {
			t.Errorf("compareVersions(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

func withVersion(t *testing.T, v string) {
	old := version
	version = v
	t.Cleanup(func() { version = old })
}

func TestUpdateManifestURL(t *testing.T) {
	withVersion(t, "dev")
	t.Setenv("TANDEMESH_UPDATE_URL", "")
	if got := updateManifestURL(); got != "" {
		t.Fatalf("dev build checks %q", got)
	}
	t.Setenv("TANDEMESH_UPDATE_URL", "http://mirror/update.json")
	if got := updateManifestURL(); got != "http://mirror/update.json" {
		t.Fatalf("override ignored: %q", got)
	}
}

func TestFetchUpdate(t *testing.T) {
	withVersion(t, "0.2.0")
	pub, priv, err := updatesig.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	oldKey := updatePublicKey
	updatePublicKey = pub
	t.Cleanup(func() { updatePublicKey = oldKey })

	signed := func(v string) []byte {
		m := updatesig.Manifest{Version: v, URL: "http://x/a.zip", SHA256: "ab"}
		if err := updatesig.Sign(&m, priv); err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(m)
		return b
	}
	tampered := updatesig.Manifest{}
	_ = json.Unmarshal(signed("0.3.0"), &tampered)
	tampered.URL = "http://evil/a.zip"
	tamperedJSON, _ := json.Marshal(tampered)

	feeds := map[string][]byte{
		"/newer":    signed("0.3.0"),
		"/same":     signed("0.2.0"),
		"/unsigned": []byte(`{"version":"0.3.0","url":"http://x/a.zip","sha256":"ab"}`),
		"/tampered": tamperedJSON,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := feeds[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(body)
	}))
	defer srv.Close()
	ctx := context.Background()

	if m, err := fetchUpdate(ctx, srv.URL+"/newer"); err != nil || m == nil || m.Version != "0.3.0" {
		t.Fatalf("newer: %+v %v", m, err)
	}
	if m, err := fetchUpdate(ctx, srv.URL+"/same"); err != nil || m != nil {
		t.Fatalf("same: %+v %v", m, err)
	}
	if m, err := fetchUpdate(ctx, srv.URL+"/missing"); err != nil || m != nil {
		t.Fatalf("no release yet should be quiet: %+v %v", m, err)
	}
	for _, path := range []string{"/unsigned", "/tampered"} {
		if _, err := fetchUpdate(ctx, srv.URL+path); err == nil {
			t.Errorf("%s manifest accepted", path)
		}
	}
}

func TestPrereleaseIsOfferedTheNextOne(t *testing.T) {
	pub, priv, err := updatesig.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	oldKey, oldBase := updatePublicKey, releaseBase
	t.Cleanup(func() { updatePublicKey, releaseBase = oldKey, oldBase })
	updatePublicKey = pub
	published := map[string]bool{"/releases/download/v0.1.0-rc.11/": true, "/releases/download/v0.1.0-rc.10/": true, "/releases/latest/download/": false}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/releases.atom" {
			// A moved tag out of order, and one still being published.
			for _, tag := range []string{"v0.1.0-rc.9", "v0.1.0-rc.10", "v0.1.0-rc.12", "v0.1.0-rc.11"} {
				_, _ = w.Write([]byte(`<link rel="alternate" type="text/html" href="https://github.com/o/r/releases/tag/` + tag + `"/>`))
			}
			return
		}
		dir, name := path.Split(r.URL.Path)
		if !published[dir] || name != manifestName() {
			http.NotFound(w, r)
			return
		}
		m := updatesig.Manifest{Version: strings.TrimPrefix(path.Base(dir), "v"), URL: "http://x/a.zip", SHA256: "ab"}
		if err := updatesig.Sign(&m, priv); err != nil {
			t.Error(err)
		}
		_ = json.NewEncoder(w).Encode(m)
	}))
	defer srv.Close()
	releaseBase = srv.URL + "/releases"
	t.Setenv("TANDEMESH_UPDATE_URL", "")
	for from, want := range map[string]string{"0.1.0-rc.9": "0.1.0-rc.11", "0.1.0-rc.11": "", "0.1.0-rc.11-9-g02029c9": "", "0.1.0": ""} {
		withVersion(t, from)
		m, err := findUpdate(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		if m != nil {
			got = m.Version
		}
		if got != want {
			t.Errorf("from %s: offered %q, want %q", from, got, want)
		}
	}
}

func ignoreProgress(int64, int64) {}

func TestDownloadUpdateChecksum(t *testing.T) {
	body := []byte("package")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(body) }))
	defer srv.Close()
	sum := sha256.Sum256(body)
	ctx := context.Background()

	path, err := downloadUpdate(ctx, &updateManifest{URL: srv.URL + "/Tandemesh.zip", SHA256: hex.EncodeToString(sum[:])}, ignoreProgress)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != "package" {
		t.Fatalf("downloaded %q", got)
	}
	if _, err := downloadUpdate(ctx, &updateManifest{URL: srv.URL + "/Tandemesh.zip", SHA256: "00"}, ignoreProgress); err == nil {
		t.Fatal("bad checksum accepted")
	}
}

func TestDownloadUpdateGivesUpWhenStalled(t *testing.T) {
	old := downloadStall
	downloadStall = 50 * time.Millisecond
	t.Cleanup(func() { downloadStall = old })
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "10")
		_, _ = w.Write([]byte("pack"))
		w.(http.Flusher).Flush()
		<-release
	}))
	defer srv.Close()
	defer close(release)
	_, err := downloadUpdate(context.Background(), &updateManifest{URL: srv.URL + "/a.zip"}, ignoreProgress)
	if !errors.Is(err, errDownloadStalled) {
		t.Fatalf("got %v", err)
	}
}
