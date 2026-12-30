package api

import (
	"net/http"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestReplayRefusesClearedDelivery(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	if err := st.UpsertConnection(t.Context(), &domain.Connection{ID: "conn_1", Provider: "plane"}); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateWebhookDelivery(t.Context(), &domain.WebhookDelivery{
		ID: "whd_1", Provider: "plane", AutomationID: "conn_1", Status: "accepted",
	}); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(ts.URL+"/api/v1/webhook-deliveries/whd_1/replay", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusGone {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusGone)
	}
}
