package api

import (
	"net/http"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestUnifiedAutomations(t *testing.T) {
	ts := newTestServer(t)
	postJSON[domain.Automation](t, ts.URL+"/api/v1/automations", map[string]any{
		"workspaceId": "ws_default", "name": "Daily", "schedule": "0 9 * * *",
		"agentId": "claude", "repo": "acme/api", "prompt": "triage", "enabled": true,
	})
	agent := postJSON[domain.Agent](t, ts.URL+"/api/v1/agents", map[string]any{
		"workspaceId": "ws_default", "name": "event agent", "backend": "claude",
	})
	binding := postJSON[unifiedAutomation](t, ts.URL+"/api/v1/automations", map[string]any{
		"kind": "event", "workspaceId": "ws_default", "name": "On label", "provider": "github",
		"instance": "acme/api", "agentId": agent.ID, "triggerKind": "label",
		"triggerValue": "agent:fix",
	})
	items := getJSON[struct {
		Items []unifiedAutomation `json:"items"`
	}](t, ts.URL+"/api/v1/automations?workspace=ws_default")
	if len(items.Items) != 2 {
		t.Fatalf("items = %+v", items.Items)
	}
	var event unifiedAutomation
	for _, item := range items.Items {
		if item.Kind == "event" {
			event = item
		}
	}
	if event.ID != binding.ID || event.TriggerValue != "agent:fix" {
		t.Fatalf("event = %+v", event)
	}
	status, updated := doAs[unifiedAutomation](t, http.MethodPut,
		ts.URL+"/api/v1/automations/"+binding.ID, "alice",
		map[string]any{"kind": "event", "enabled": false})
	if status != http.StatusOK || updated.Enabled {
		t.Fatalf("expected disabled event automation: %d %+v", status, updated)
	}
}

func TestUpdatingAnAutomationKeepsWhatIsLeftOut(t *testing.T) {
	ts := newTestServer(t)
	url := ts.URL + "/api/v1/automations"
	scheduled := postJSON[unifiedAutomation](t, url, map[string]any{
		"name": "Daily", "schedule": "0 9 * * *", "agentId": "claude", "repo": "acme/api", "prompt": "triage",
	})
	status, got := doAs[unifiedAutomation](t, http.MethodPut, url+"/"+scheduled.ID, "alice", map[string]any{"enabled": false})
	if status != http.StatusOK || got.Enabled || got.NextRun != nil || got.Prompt != "triage" || got.Repo != "acme/api" {
		t.Fatalf("paused: %d %+v", status, got)
	}
	status, got = doAs[unifiedAutomation](t, http.MethodPut, url+"/"+scheduled.ID, "alice",
		map[string]any{"enabled": true, "schedule": "0 10 * * *", "repo": ""})
	if status != http.StatusOK || got.Schedule != "0 10 * * *" || got.NextRun == nil || got.Repo != "" {
		t.Fatalf("rescheduled: %d %+v", status, got)
	}

	event := postJSON[unifiedAutomation](t, url, map[string]any{
		"kind": "event", "name": "Deploy", "provider": "github", "instance": "acme", "agentId": "claude",
		"triggerKind": "pull_request_merged", "triggerValue": "deploy", "prompt": "Deploy it.",
		"writeback": map[string]any{"customFields": "x=y"},
	})
	// The kind need not be repeated, and a field can be emptied.
	status, got = doAs[unifiedAutomation](t, http.MethodPut, url+"/"+event.ID, "alice",
		map[string]any{"instance": "acme/site", "triggerValue": "", "writeback": map[string]any{"status": true}})
	if status != http.StatusOK || got.Instance != "acme/site" || got.TriggerValue != "" || got.Prompt != "Deploy it." ||
		got.Writeback["customFields"] != "x=y" || got.Writeback["status"] != true {
		t.Fatalf("event: %d %+v", status, got)
	}
}
