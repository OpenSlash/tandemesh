package api

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestBindingBelongsToOneWorkspace(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx := t.Context()
	if err := st.CreateWorkspace(ctx, &domain.Workspace{ID: "ws_other", Name: "Other", Slug: "other"}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []*domain.Connection{
		{ID: "conn_a", Provider: "plane", Instance: "acme/p1", Enabled: true},
		{ID: "conn_b", Provider: "plane", Instance: "acme/p2", Enabled: true},
	} {
		if err := st.UpsertConnection(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	bind := func(conn, externalID, workspace string) int {
		resp, err := http.Post(ts.URL+"/api/v1/connections/"+conn+"/bindings", "application/json",
			bytes.NewReader([]byte(`{"externalId":"`+externalID+`","workspaceId":"`+workspace+`"}`)))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := bind("conn_a", "acme/p1", "ws_default"); code != http.StatusCreated {
		t.Fatalf("first binding: %d", code)
	}
	if code := bind("conn_b", "acme/p1", "ws_other"); code != http.StatusConflict {
		t.Fatalf("same project in another workspace: %d", code)
	}
	if code := bind("conn_b", "acme", "ws_other"); code != http.StatusConflict {
		t.Fatalf("whole workspace overlapping a bound project: %d", code)
	}
	// Connections belong to no workspace: one connection binds projects into
	// different workspaces.
	if code := bind("conn_a", "acme/p2", "ws_other"); code != http.StatusCreated {
		t.Fatalf("same connection, other project, other workspace: %d", code)
	}
	bindings, _ := st.ListConnectionBindings(ctx, "conn_a")
	if len(bindings) != 2 || bindings[0].WorkspaceID != "ws_default" || bindings[1].WorkspaceID != "ws_other" {
		t.Fatalf("bindings = %+v", bindings)
	}
}

func TestBindingOnlySyncsAndUnbindingDropsItsAutomations(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx := t.Context()
	if err := st.UpsertConnection(ctx, &domain.Connection{ID: "conn_a", Provider: "plane", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(ts.URL+"/api/v1/connections/conn_a/bindings", "application/json",
		bytes.NewReader([]byte(`{"externalId":"acme/p1","workspaceId":"ws_default"}`)))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("bind: %d", resp.StatusCode)
	}
	if automations, _ := st.ListConnectionAutomations(ctx, "conn_a"); len(automations) != 0 {
		t.Fatalf("binding made automations: %+v", automations)
	}
	// An automation set up for the resource goes with its binding.
	if err := st.UpsertAutomation(ctx, &domain.Automation{ID: "auto_1", WorkspaceID: "ws_default", Provider: "plane",
		Instance: "acme/p1", ConnectionID: "conn_a", AgentID: "codex", TriggerKind: domain.TriggerCreated, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	bindings, _ := st.ListConnectionBindings(ctx, "conn_a")
	req, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/v1/bindings/"+bindings[0].ID, nil)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if automations, _ := st.ListConnectionAutomations(ctx, "conn_a"); len(automations) != 0 {
		t.Fatalf("automation kept after unbinding: %+v", automations)
	}
}

func TestUnbindingPrunesItsTasks(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx := t.Context()
	if err := st.UpsertConnection(ctx, &domain.Connection{ID: "conn_a", Provider: "plane", Instance: "acme/p1", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	for _, b := range []*domain.ResourceBinding{
		{ID: "bind_p1", WorkspaceID: "ws_default", ConnectionID: "conn_a", Provider: "plane", ExternalID: "acme/p1", Enabled: true},
		{ID: "bind_p2", WorkspaceID: "ws_default", ConnectionID: "conn_a", Provider: "plane", ExternalID: "acme/p2", Enabled: true},
	} {
		if err := st.UpsertBinding(ctx, b); err != nil {
			t.Fatal(err)
		}
	}
	p1, _ := st.EnsureTaskIn(ctx, "ws_default", domain.WorkRef{Provider: "plane", Instance: "acme/p1", Type: "issue", ID: "i1"}, domain.Snapshot{Title: "one"})
	p2, _ := st.EnsureTaskIn(ctx, "ws_default", domain.WorkRef{Provider: "plane", Instance: "acme/p2", Type: "issue", ID: "i2"}, domain.Snapshot{Title: "two"})

	req, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/v1/bindings/bind_p1", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if got, _ := st.GetTask(ctx, p1.ID); got != nil {
		t.Fatalf("task of the unbound project kept: %+v", got)
	}
	if got, _ := st.GetTask(ctx, p2.ID); got == nil {
		t.Fatal("task of a still-bound project was removed")
	}
}
