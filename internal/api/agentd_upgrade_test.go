package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/store"
)

func newUpgradeServer(t *testing.T, version string) (*httptest.Server, *store.Store) {
	t.Helper()
	old := Version
	Version = version
	t.Cleanup(func() { Version = old })
	st, err := store.Open(filepath.Join(t.TempDir(), "plane.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{User: "me", AgentdReleaseURL: defaultAgentdReleaseURL}
	ts := httptest.NewServer(New(cfg, st, nil, hub.New(), testRegistry(), nil, slog.New(slog.NewTextHandler(io.Discard, nil))).Router())
	t.Cleanup(ts.Close)
	for _, m := range []*domain.Machine{
		{ID: "mch_server", Name: "server", Status: "online", Concurrency: 1, Labels: []string{"os=linux"}},
		{ID: "mch_laptop", Name: "laptop", Status: "online", Concurrency: 1, Labels: []string{"os=darwin", "desktop"}},
	} {
		if err := st.UpsertMachine(t.Context(), m); err != nil {
			t.Fatal(err)
		}
	}
	return ts, st
}

func requestUpgrade(t *testing.T, ts *httptest.Server, machine string) (int, string, domain.MachineJob) {
	t.Helper()
	resp, err := http.Post(ts.URL+"/api/v1/machines/"+machine+"/agentd-upgrades", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var job domain.MachineJob
	_ = json.Unmarshal(raw, &job)
	return resp.StatusCode, string(raw), job
}

func TestAgentdUpgradeQueuesTheRelease(t *testing.T) {
	ts, _ := newUpgradeServer(t, "0.2.0")
	status, body, job := requestUpgrade(t, ts, "mch_server")
	if status != http.StatusAccepted || job.Kind != domain.MachineJobAgentdUpgrade {
		t.Fatalf("upgrade = %d %s", status, body)
	}
	var payload AgentdUpgradePayload
	if err := json.Unmarshal(job.Payload, &payload); err != nil || payload.Version != "0.2.0" || payload.ReleaseURL != defaultAgentdReleaseURL {
		t.Fatalf("payload = %+v %v", payload, err)
	}
}

func TestAgentdUpgradeIsRefusedWhereItCannotWork(t *testing.T) {
	ts, st := newUpgradeServer(t, "0.2.0")
	if status, body, _ := requestUpgrade(t, ts, "mch_laptop"); status != http.StatusConflict || !strings.Contains(body, "E_DESKTOP_AGENTD") {
		t.Fatalf("desktop machine = %d %s", status, body)
	}
	ctx := context.Background()
	if err := st.CreateRun(ctx, &domain.Run{ID: "run_busy", AgentID: "claude", Work: domain.WorkRef{Provider: "local", Type: "task", ID: "1"}}); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := st.AssignRun(ctx, "run_busy", "mch_server", time.Now().Add(time.Minute)); err != nil || !ok {
		t.Fatalf("assign = %v %v", ok, err)
	}
	if status, body, _ := requestUpgrade(t, ts, "mch_server"); status != http.StatusConflict || !strings.Contains(body, "E_MACHINE_BUSY") {
		t.Fatalf("busy machine = %d %s", status, body)
	}

	dev, _ := newUpgradeServer(t, "0.2.0-3-gabc1234")
	if status, body, _ := requestUpgrade(t, dev, "mch_server"); status != http.StatusConflict || !strings.Contains(body, "E_NO_RELEASE") {
		t.Fatalf("development plane = %d %s", status, body)
	}
}
