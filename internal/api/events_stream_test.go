package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// A run that finishes while a client is streaming must end the stream, or
// `tandemesh wait` would hang until the stream's own deadline.
func TestRunEventStreamEndsWhenRunFinishes(t *testing.T) {
	srv, st, _, _ := attentionServer(t)
	ctx := context.Background()
	if err := st.CreateRun(ctx, &domain.Run{ID: "run_s", Status: domain.RunRunning}); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Router())
	defer ts.Close()

	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(reqCtx, http.MethodGet, ts.URL+"/api/v1/runs/run_s/events", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	time.Sleep(700 * time.Millisecond)
	if _, err := st.CancelRun(ctx, "run_s"); err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("stream did not end: %v", err)
	}
	if !strings.Contains(string(body), "event: end") {
		t.Fatalf("body = %q", body)
	}
}
