package api

import (
	"encoding/json"
	"net/http"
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
