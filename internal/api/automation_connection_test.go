package api

import (
	"net/http"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestEventAutomationResolvesConnectionFromBinding(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx := t.Context()
	if err := st.UpsertConnection(ctx, &domain.Connection{ID: "conn_gh", Provider: "github", Enabled: true, Status: domain.ConnectionConnected}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertBinding(ctx, &domain.ResourceBinding{
		ID: "bind_gh", ConnectionID: "conn_gh", WorkspaceID: "ws_default",
		Provider: "github", ExternalID: "acme/api", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	body := map[string]any{
		"workspaceId": "ws_default", "kind": "event", "name": "Fix labels",
		"agentId": "claude", "provider": "github", "instance": "acme/api",
		"triggerKind": "label", "triggerValue": "agent:fix", "enabled": true,
	}
	created := postJSON[unifiedAutomation](t, ts.URL+"/api/v1/automations", body)
	if created.ConnectionID != "conn_gh" {
		t.Fatalf("created automation connection = %q, want conn_gh", created.ConnectionID)
	}
	body["instance"] = "acme/other"
	status, updated := doAs[unifiedAutomation](t, http.MethodPut, ts.URL+"/api/v1/automations/"+created.ID, "", body)
	if status != http.StatusOK {
		t.Fatalf("update status = %d", status)
	}
	if updated.ConnectionID != "" {
		t.Fatalf("unbound project kept connection %q", updated.ConnectionID)
	}
}
