package store

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestClearWebhookBodies(t *testing.T) {
	now := time.Now().UTC()
	old, recent := now.Add(-8*24*time.Hour), now.Add(-6*24*time.Hour)
	for _, tc := range []struct {
		name     string
		status   string
		attempts int
		created  time.Time
		kept     bool
	}{
		{"old accepted", "accepted", 0, old, false},
		{"recent accepted", "accepted", 0, recent, true},
		{"old error still to retry", "error", MaxDeliveryAttempts - 1, old, true},
		{"old error given up", "error", MaxDeliveryAttempts, old, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			st := openDeliveryStore(t)
			d := &domain.WebhookDelivery{ID: "whd_1", Provider: "plane", AutomationID: "conn_1", Status: tc.status, Body: "{}", CreatedAt: tc.created}
			if err := st.CreateWebhookDelivery(ctx, d); err != nil {
				t.Fatal(err)
			}
			if _, err := st.DB().ExecContext(ctx, `UPDATE webhook_deliveries SET attempts = ?`, tc.attempts); err != nil {
				t.Fatal(err)
			}
			if _, err := st.ClearWebhookBodies(ctx, now.Add(-7*24*time.Hour)); err != nil {
				t.Fatal(err)
			}
			// The entry always stays: sync status reads the latest one.
			got, err := st.LatestWebhookDelivery(ctx, "plane", "conn_1")
			if err != nil || got == nil {
				t.Fatalf("delivery = %+v err=%v", got, err)
			}
			if kept := got.Body != ""; kept != tc.kept {
				t.Fatalf("body kept = %v, want %v", kept, tc.kept)
			}
		})
	}
}

func TestClearWebhookBodiesGoesPastOneBatch(t *testing.T) {
	ctx := context.Background()
	st := openDeliveryStore(t)
	total := clearBodiesBatch*2 + 1
	for i := range total {
		d := &domain.WebhookDelivery{ID: fmt.Sprintf("whd_%d", i), Provider: "plane", Status: "accepted", Body: "{}", CreatedAt: time.Now().Add(-time.Hour)}
		if err := st.CreateWebhookDelivery(ctx, d); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := st.ClearWebhookBodies(ctx, time.Now()); err != nil || n != int64(total) {
		t.Fatalf("cleared = %d err=%v, want %d", n, err, total)
	}
}

func openDeliveryStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(t.TempDir() + "/test.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	return st
}
