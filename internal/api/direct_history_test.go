package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/history"
)

func TestDirectMachineHistory(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	for _, id := range []string{"first", "second"} {
		if err := st.UpsertMachine(t.Context(), &domain.Machine{ID: id, Name: id, Status: "online"}); err != nil {
			t.Fatal(err)
		}
	}
	read := func(id string, code int) ([]history.Entry, bool) {
		t.Helper()
		res, err := http.Get(ts.URL + "/api/v1/session-history?all=1&machineId=" + id)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != code {
			t.Fatalf("%s: %d", id, res.StatusCode)
		}
		var body struct {
			Items      []history.Entry
			Refreshing bool
		}
		if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		return body.Items, body.Refreshing
	}
	read("missing", 404)
	if items, refresh := read("first", 200); len(items) != 0 || !refresh {
		t.Fatalf("expected cold miss: %v, %v", items, refresh)
	}
	other, err := st.PendingHistoryScans(t.Context(), "second", 1)
	if err != nil || len(other) > 0 {
		t.Fatalf("unrelated machine queried: %v %v", other, err)
	}
	scans, err := st.PendingHistoryScans(t.Context(), "first", 1)
	if err != nil || len(scans) != 1 {
		t.Fatalf("scan: %v %v", scans, err)
	}
	if err := st.FinishHistoryScan(t.Context(), scans[0].ID, "first", "done", `[{"agent":"codex","id":"test","cwd":"/shared"}]`, ""); err != nil {
		t.Fatal(err)
	}
	if items, refresh := read("first", 200); len(items) != 1 || items[0].MachineID != "first" || refresh {
		t.Fatalf("wrong cache: %v %v", items, refresh)
	}
	if items, _ := read("second", 200); len(items) > 0 {
		t.Fatal("first machine sessions leaked")
	}
}

// A failed scan ends a picker's polling with the cached items until it is
// worth trying again, and a blank machineId keeps the unscoped history.
func TestDirectMachineHistoryStopsAfterAFailedScan(t *testing.T) {
	// A blank machineId scans the plane's own home; keep it off the real one.
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("XDG_DATA_HOME", home)
	ts, st := newTestServerWithStore(t)
	if err := st.UpsertMachine(t.Context(), &domain.Machine{ID: "m", Name: "m", Status: "online"}); err != nil {
		t.Fatal(err)
	}
	refreshing := func(query string) bool {
		t.Helper()
		res, err := http.Get(ts.URL + "/api/v1/session-history?" + query)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d", query, res.StatusCode)
		}
		var body struct{ Refreshing bool }
		if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		return body.Refreshing
	}
	if refreshing("machineId=") {
		t.Fatal("a blank machineId went to a machine")
	}
	if !refreshing("machineId=m") || !refreshing("machineId=m") {
		t.Fatal("a pending scan stopped the polling")
	}
	scans, err := st.PendingHistoryScans(t.Context(), "m", 5)
	if err != nil || len(scans) != 1 {
		t.Fatalf("scans = %v, %v", scans, err)
	}
	if err := st.FinishHistoryScan(t.Context(), scans[0].ID, "m", "failed", "", "boom"); err != nil {
		t.Fatal(err)
	}
	if refreshing("machineId=m") {
		t.Fatal("a failed scan queued another at once")
	}
	if again, _ := st.PendingHistoryScans(t.Context(), "m", 5); len(again) != 0 {
		t.Fatalf("queued after a failure: %v", again)
	}
}

// A machine used for months has an index larger than other requests may be.
func TestHistoryScanResultTakesAFullIndex(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx := t.Context()
	if err := st.UpsertMachine(ctx, &domain.Machine{ID: "m", Name: "m", Status: "online"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateHistoryScans(ctx, []string{"m"}); err != nil {
		t.Fatal(err)
	}
	scans, err := st.PendingHistoryScans(ctx, "m", 1)
	if err != nil || len(scans) != 1 {
		t.Fatalf("scans = %v, %v", scans, err)
	}
	items := make([]history.Entry, history.Limit)
	for i := range items {
		items[i] = history.Entry{ID: fmt.Sprint(i), Agent: "codex", Cwd: "/w", Preview: strings.Repeat("x", 1500)}
	}
	res, _ := doJSON(t, http.MethodPost, ts.URL+"/api/v1/agentd/history-scans/m/"+scans[0].ID, map[string]any{"items": items}, testMachineToken(t, st, "m"))
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", res.StatusCode)
	}
}
