package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"changeme/updatesig"
)

func TestUpdateControllerRequiresHeader(t *testing.T) {
	c := &updateController{}
	rec := httptest.NewRecorder()
	c.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/desktop/update/install", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("install without header: %d", rec.Code)
	}
}

func TestUpdateControllerCheck(t *testing.T) {
	withVersion(t, "0.2.0")
	pub, priv, _ := updatesig.GenerateKey()
	oldKey := updatePublicKey
	updatePublicKey = pub
	t.Cleanup(func() { updatePublicKey = oldKey })
	m := updatesig.Manifest{Version: "0.3.0", URL: "http://x/a.zip", SHA256: "ab", Notes: "notes"}
	if err := updatesig.Sign(&m, priv); err != nil {
		t.Fatal(err)
	}
	feed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _ = json.NewEncoder(w).Encode(m) }))
	defer feed.Close()
	t.Setenv("TANDEMESH_UPDATE_URL", feed.URL)

	c := &updateController{}
	req := httptest.NewRequest(http.MethodGet, "/desktop/update", nil)
	req.Header.Set("X-Tandemesh-Desktop", "1")
	rec := httptest.NewRecorder()
	c.ServeHTTP(rec, req)
	var got updateStatus
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusOK || !got.Supported || got.Available != "0.3.0" || got.Version != "0.2.0" || c.pending == nil {
		t.Fatalf("status %d %+v pending=%v", rec.Code, got, c.pending)
	}
}

func TestUpdateReportsProgress(t *testing.T) {
	body := []byte("half-done!")
	half := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "10")
		_, _ = w.Write(body[:4])
		w.(http.Flusher).Flush()
		<-half
		_, _ = w.Write(body[4:])
	}))
	defer srv.Close()
	sum := sha256.Sum256(body)
	m := &updateManifest{Version: "0.3.0", URL: srv.URL + "/a.zip", SHA256: hex.EncodeToString(sum[:])}

	installed := 0
	c := &updateController{pending: m, installPackage: func(string) error { installed++; return errors.New("disk full") }}
	request := func(method, path string) updateProgress {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("X-Tandemesh-Desktop", "1")
		rec := httptest.NewRecorder()
		c.ServeHTTP(rec, req)
		var got updateProgress
		_ = json.NewDecoder(rec.Body).Decode(&got)
		return got
	}
	wait := func(what string, ok func(updateProgress) bool) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			got := request(http.MethodGet, "/desktop/update/progress")
			if ok(got) {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s: got %+v", what, got)
			}
		}
	}

	if got := request(http.MethodGet, "/desktop/update/progress"); got.Phase != "" {
		t.Fatalf("before starting: %+v", got)
	}
	request(http.MethodPost, "/desktop/update/install")
	wait("downloading", func(p updateProgress) bool {
		return p.Phase == updateDownloading && p.Version == "0.3.0" && p.Received == 4 && p.Total == 10
	})
	request(http.MethodPost, "/desktop/update/install")
	close(half)
	wait("failed", func(p updateProgress) bool { return p.Phase == updateFailed && p.Error == "disk full" })
	if installed != 1 {
		t.Fatalf("installed %d times", installed)
	}

	c.installPackage = func(string) error { return nil }
	request(http.MethodPost, "/desktop/update/install")
	wait("restarting", func(p updateProgress) bool { return p.Phase == updateRestarting && p.Error == "" })
}
