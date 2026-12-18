package tailnet

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Through Funnel the internet reaches webhook deliveries and nothing else,
// and the handler can tell those requests apart.
func TestFunnelServesOnlyWebhooks(t *testing.T) {
	var reached, via bool
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached, via = true, ViaFunnel(r.Context())
	})
	h := FunnelOnlyWebhooks(inner)
	for _, tc := range []struct {
		method, path string
		open         bool
	}{
		{http.MethodPost, "/webhooks/plane/conn_1", true},
		{http.MethodGet, "/webhooks/plane/conn_1", false},
		{http.MethodGet, "/", false},
		{http.MethodPost, "/api/v1/runs", false},
		{http.MethodGet, "/api/v1/tasks", false},
		{http.MethodPost, "/webhooksx/plane", false},
	} {
		reached, via = false, false
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
		if reached != tc.open {
			t.Errorf("%s %s reached the plane: %v", tc.method, tc.path, reached)
		}
		if tc.open && !via {
			t.Errorf("%s %s not marked as through Funnel", tc.method, tc.path)
		}
		if !tc.open && rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, want 404", tc.method, tc.path, rec.Code)
		}
	}
	if ViaFunnel(httptest.NewRequest(http.MethodPost, "/webhooks/x/y", nil).Context()) {
		t.Fatal("a request from elsewhere counted as through Funnel")
	}
}
