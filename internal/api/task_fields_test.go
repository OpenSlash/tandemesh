package api

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/store"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

type fakeFieldWork struct {
	got      integration.FieldUpdate
	metadata []integration.FieldMetadata
}

func (f *fakeFieldWork) Comment(context.Context, domain.WorkRef, integration.Credential, string) (string, error) {
	return "", nil
}
func (f *fakeFieldWork) Transition(context.Context, domain.WorkRef, integration.Credential, string) error {
	return nil
}
func (f *fakeFieldWork) Attach(context.Context, domain.WorkRef, integration.Credential, string, string) error {
	return nil
}
func (f *fakeFieldWork) UpdateFields(_ context.Context, _ domain.WorkRef, _ integration.Credential, update integration.FieldUpdate) error {
	f.got = update
	return nil
}
func (f *fakeFieldWork) ListFieldMetadata(context.Context, integration.Credential, string, string) ([]integration.FieldMetadata, error) {
	return f.metadata, nil
}

func TestTaskFieldsGenericUpdate(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "fields.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := t.Context()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	work := &fakeFieldWork{metadata: []integration.FieldMetadata{{ID: "customfield_1", Name: "Story Points", Type: "number"}}}
	reg := integration.NewRegistry()
	if err := reg.Register(&integration.Integration{
		Manifest: integration.Manifest{
			ID: "fakefields", Kind: integration.KindTask,
			FieldSchema: []integration.FieldSchema{
				{Key: "priority", LabelPrefix: "priority:"},
				{Key: "components", Multi: true, LabelPrefix: "component:"},
				{Key: "fixVersions", Multi: true, LabelPrefix: "fixVersion:"},
			},
		},
		Work: work,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertConnection(ctx, &domain.Connection{ID: "conn_ff", Provider: "fakefields", Instance: "acme", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertBinding(ctx, &domain.ResourceBinding{
		ID: "bind_ff", WorkspaceID: "ws_default", ConnectionID: "conn_ff",
		Provider: "fakefields", ExternalID: "acme/p1", Enabled: true, Direction: "read_write",
	}); err != nil {
		t.Fatal(err)
	}
	task, err := st.EnsureTaskIn(ctx, "ws_default", domain.WorkRef{
		Provider: "fakefields", Instance: "acme/p1", Type: "issue", ID: "1",
	}, domain.Snapshot{Title: "Fields", Labels: []string{"bug", "priority:High", "component:API", "fixVersion:1.2"}})
	if err != nil || task == nil {
		t.Fatalf("ensure task: %+v %v", task, err)
	}
	if err := st.UpsertAutomation(ctx, &domain.Automation{
		ID: "auto_ff", WorkspaceID: "ws_default", Provider: "fakefields", Instance: "acme/p1",
		ConnectionID: "conn_ff", AgentID: "claude", TriggerKind: domain.TriggerAny,
		Writeback: map[string]any{"customFields": "customfield_1=Story Points"}, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	srv := New(config.Config{User: "alice"}, st, nil, hub.New(), reg, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	status, _ := doAs[map[string]any](t, http.MethodPatch, ts.URL+"/api/v1/tasks/"+task.ID+"/fields", "alice", map[string]any{
		"fields": map[string][]string{"priority": {"High", "Low"}},
	})
	if status != http.StatusBadRequest {
		t.Fatalf("multi-value scalar status = %d", status)
	}
	status, _ = doAs[map[string]any](t, http.MethodPatch, ts.URL+"/api/v1/tasks/"+task.ID+"/fields", "alice", map[string]any{
		"fields": map[string][]string{"priority": {"High"}, "components": {"API"}, "fixVersions": {}, "Story Points": {"5"}},
	})
	if status != http.StatusOK {
		t.Fatalf("update status = %d", status)
	}
	if got := work.got.Values; got["priority"][0] != "High" || got["components"][0] != "API" || len(got["fixVersions"]) != 0 || got["customfield_1"][0] != "5" {
		t.Fatalf("provider got = %+v", got)
	}
	if work.got.Types["customfield_1"] != "number" {
		t.Fatalf("provider field types = %+v", work.got.Types)
	}
	detail := getAt[struct {
		Task domain.Task `json:"task"`
	}](t, ts.URL+"/api/v1/tasks/"+task.ID)
	if detail.Task.Fields["priority"][0] != "High" || detail.Task.Fields["components"][0] != "API" || len(detail.Task.Fields["fixVersions"]) != 0 || detail.Task.Fields["Story Points"][0] != "5" {
		t.Fatalf("projection = %+v", detail.Task.Fields)
	}
	for _, label := range detail.Task.Labels {
		if label == "fixVersion:1.2" {
			t.Fatalf("cleared field left derived label: %v", detail.Task.Labels)
		}
	}
	hasPriority := false
	for _, label := range detail.Task.Labels {
		if label == "priority:High" || label == "component:API" || label == "bug" {
			hasPriority = true
		}
	}
	if !hasPriority {
		t.Fatalf("labels = %v", detail.Task.Labels)
	}
}
