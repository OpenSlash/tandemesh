package api

import (
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestScheduledAutomationUsesSharedTaskRun(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx := t.Context()
	if err := st.UpsertAgent(ctx, &domain.Agent{
		ID: "agt_sched", WorkspaceID: "ws_default", Name: "Scheduler",
		Instructions: "Follow repo rules.",
	}); err != nil {
		t.Fatal(err)
	}
	created := postJSON[unifiedAutomation](t, ts.URL+"/api/v1/automations", map[string]any{
		"workspaceId": "ws_default", "kind": "schedule", "name": "Nightly",
		"schedule": "0 9 * * *", "agentId": "agt_sched", "prompt": "Do nightly.",
		"repo": "acme/web", "base": "develop", "enabled": true,
	})
	run := postJSON[domain.Run](t, ts.URL+"/api/v1/automations/"+created.ID+"/run", map[string]any{})
	if run.AutomationID != created.ID || run.AgentID != "agt_sched" || run.Repo != "acme/web" || run.Base != "develop" || run.TaskID == "" {
		t.Fatalf("run = %+v", run)
	}
	for _, want := range []string{"Do nightly.", "Follow repo rules.", "Nightly"} {
		if !strings.Contains(run.Prompt, want) {
			t.Fatalf("prompt missing %q: %q", want, run.Prompt)
		}
	}
	if task, _ := st.GetTask(ctx, run.TaskID); task == nil || task.AssigneeAgentID != "agt_sched" {
		t.Fatalf("task = %+v", task)
	}
}

func TestScheduledAutomationReusesSession(t *testing.T) {
	ts, _ := newTestServerWithStore(t)
	created := postJSON[unifiedAutomation](t, ts.URL+"/api/v1/automations", map[string]any{
		"workspaceId": "ws_default", "kind": "schedule", "name": "Reuse",
		"schedule": "0 9 * * *", "agentId": "claude", "prompt": "Run.",
		"repo": "acme/web", "reuseSession": true, "enabled": true,
	})
	first := postJSON[domain.Run](t, ts.URL+"/api/v1/automations/"+created.ID+"/run", map[string]any{})
	second := postJSON[domain.Run](t, ts.URL+"/api/v1/automations/"+created.ID+"/run", map[string]any{})
	if first.SessionID == "" || first.SessionID != second.SessionID {
		t.Fatalf("sessions = %q, %q", first.SessionID, second.SessionID)
	}
	if first.Repo != "" || first.Branch != "" {
		t.Fatalf("reused session run has repo/branch: %+v", first)
	}
}
