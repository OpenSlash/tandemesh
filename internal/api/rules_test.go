package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestAssignmentRulesAutoDispatch(t *testing.T) {
	ts := newTestServer(t)

	high := postJSON[domain.Agent](t, ts.URL+"/api/v1/agents", map[string]any{
		"workspaceId": "ws_default", "name": "high priority", "backend": "claude",
	})
	low := postJSON[domain.Agent](t, ts.URL+"/api/v1/agents", map[string]any{
		"workspaceId": "ws_default", "name": "low priority", "backend": "codex",
	})

	postJSON[domain.AssignmentRule](t, ts.URL+"/api/v1/assignment-rules", map[string]any{
		"workspaceId": "ws_default", "name": "low", "provider": "github",
		"label": "agent:fix", "agentId": low.ID, "autoDispatch": true, "priority": 1,
	})
	postJSON[domain.AssignmentRule](t, ts.URL+"/api/v1/assignment-rules", map[string]any{
		"workspaceId": "ws_default", "name": "high", "provider": "github",
		"label": "agent:fix", "agentId": high.ID, "repo": "acme/api",
		"autoDispatch": true, "priority": 10,
	})
	postJSON[domain.AssignmentRule](t, ts.URL+"/api/v1/assignment-rules", map[string]any{
		"workspaceId": "ws_default", "name": "disabled", "provider": "github",
		"label": "skip", "agentId": low.ID, "autoDispatch": true, "enabled": false,
	})

	rules := getJSON[struct {
		Items []domain.AssignmentRule `json:"items"`
	}](t, ts.URL+"/api/v1/assignment-rules?workspace=ws_default")
	if len(rules.Items) != 3 || rules.Items[0].Name != "high" {
		t.Fatalf("rules = %+v", rules.Items)
	}

	task := postJSON[domain.Task](t, ts.URL+"/api/v1/work/import", map[string]any{
		"provider": "github", "instance": "acme/api", "type": "issue", "id": "501",
		"title": "auto dispatched task", "body": "fix the flaky test",
		"labels": []string{"agent:fix"}, "author": "alice", "assignee": "bob",
	})
	if task.AssigneeAgentID != high.ID {
		t.Fatalf("assignee = %q, want %q", task.AssigneeAgentID, high.ID)
	}
	if task.AutoDispatchedAt == nil {
		t.Fatalf("task was not marked auto dispatched: %+v", task)
	}

	detail := getJSON[struct {
		Task domain.Task  `json:"task"`
		Runs []domain.Run `json:"runs"`
	}](t, ts.URL+"/api/v1/tasks/"+task.ID)
	if len(detail.Runs) != 1 {
		t.Fatalf("runs = %d, want 1", len(detail.Runs))
	}
	run := detail.Runs[0]
	if run.AgentID != high.ID || run.TaskID != task.ID || run.Role != domain.RoleLead || run.Repo != "acme/api" {
		t.Fatalf("run = %+v", run)
	}
	if !strings.Contains(run.Prompt, "auto dispatched task") {
		t.Fatalf("prompt = %q", run.Prompt)
	}
	if detail.Task.Status != domain.TaskInProgress || detail.Task.ActiveRuns != 1 {
		t.Fatalf("dispatched task = %+v", detail.Task)
	}

	// Re-importing the same work item must not dispatch it twice.
	again := postJSON[domain.Task](t, ts.URL+"/api/v1/work/import", map[string]any{
		"provider": "github", "instance": "acme/api", "type": "issue", "id": "501",
		"title": "auto dispatched task", "labels": []string{"agent:fix"},
	})
	after := getJSON[struct {
		Task domain.Task  `json:"task"`
		Runs []domain.Run `json:"runs"`
	}](t, ts.URL+"/api/v1/tasks/"+again.ID)
	if len(after.Runs) != 1 {
		t.Fatalf("re-import created %d runs, want 1", len(after.Runs))
	}

	// A task that matches no enabled rule stays unassigned and undispatched.
	plain := postJSON[domain.Task](t, ts.URL+"/api/v1/work/import", map[string]any{
		"provider": "github", "instance": "acme/api", "type": "issue", "id": "502",
		"title": "plain task", "labels": []string{"bug"},
	})
	if plain.AssigneeAgentID != "" || plain.AutoDispatchedAt != nil {
		t.Fatalf("unmatched task = %+v", plain)
	}
	plainDetail := getJSON[struct {
		Task domain.Task  `json:"task"`
		Runs []domain.Run `json:"runs"`
	}](t, ts.URL+"/api/v1/tasks/"+plain.ID)
	if len(plainDetail.Runs) != 0 || plainDetail.Task.RunCount != 0 {
		t.Fatalf("unmatched task runs = %+v", plainDetail)
	}

	// A disabled rule never assigns or dispatches.
	skipped := postJSON[domain.Task](t, ts.URL+"/api/v1/work/import", map[string]any{
		"provider": "github", "instance": "acme/api", "type": "issue", "id": "503",
		"title": "skipped task", "labels": []string{"skip"},
	})
	if skipped.AssigneeAgentID != "" || skipped.AutoDispatchedAt != nil {
		t.Fatalf("disabled rule applied: %+v", skipped)
	}
}

func TestAssignmentRuleCanBeChanged(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	agent := postJSON[domain.Agent](t, ts.URL+"/api/v1/agents", map[string]any{"workspaceId": "ws_default", "name": "dev", "backend": "claude"})
	if err := st.CreateGroup(t.Context(), &domain.Group{ID: "grp_1", WorkspaceID: "ws_default", Name: "Team"}); err != nil {
		t.Fatal(err)
	}
	rule := postJSON[domain.AssignmentRule](t, ts.URL+"/api/v1/assignment-rules", map[string]any{
		"provider": "github", "instance": "acme", "label": "bug", "agentId": agent.ID, "autoDispatch": true,
	})
	if !rule.Enabled || rule.Policy != "conditional" {
		t.Fatalf("created: %+v", rule)
	}
	change := func(body map[string]any) domain.AssignmentRule {
		t.Helper()
		status, got := doAs[domain.AssignmentRule](t, http.MethodPut, ts.URL+"/api/v1/assignment-rules/"+rule.ID, "alice", body)
		if status != http.StatusOK {
			t.Fatalf("%v: %d", body, status)
		}
		return got
	}
	if got := change(map[string]any{"enabled": false}); got.Enabled || got.AgentID != agent.ID || got.Label != "bug" || !got.AutoDispatch {
		t.Fatalf("paused: %+v", got)
	}
	got := change(map[string]any{"enabled": true, "groupId": "grp_1", "label": "", "autoDispatch": false})
	if got.GroupID != "grp_1" || got.AgentID != "" || got.Label != "" || got.AutoDispatch || got.Policy != "manual" {
		t.Fatalf("to a group: %+v", got)
	}
	// An owner covers its repositories.
	task := postJSON[domain.Task](t, ts.URL+"/api/v1/work/import", map[string]any{
		"provider": "github", "instance": "acme/api", "type": "issue", "id": "7", "title": "Broken",
	})
	if task.AssigneeGroupID != "grp_1" {
		t.Fatalf("assigned to %q", task.AssigneeGroupID)
	}
	if status, _ := doAs[map[string]any](t, http.MethodPut, ts.URL+"/api/v1/assignment-rules/"+rule.ID, "alice", map[string]any{"groupId": ""}); status != http.StatusBadRequest {
		t.Fatalf("a rule for nobody: %d", status)
	}
}

func TestRoutingAutomationsBecomeAssignmentRules(t *testing.T) {
	_, st := newTestServerWithStore(t)
	ctx := t.Context()
	if err := st.UpsertAutomation(ctx, &domain.Automation{ID: "auto_old", WorkspaceID: "ws_default", Name: "Bugs", Provider: "github", Instance: "acme/api",
		AgentID: "claude", TriggerKind: "task.synced", TriggerValue: "bug", Writeback: map[string]any{"groupId": "grp_1", "autoDispatch": true}, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	rules, _ := st.ListAssignmentRules(ctx, "ws_default")
	if len(rules) != 1 || rules[0].GroupID != "grp_1" || rules[0].AgentID != "" || rules[0].Label != "bug" || !rules[0].AutoDispatch || !rules[0].Enabled {
		t.Fatalf("rules = %+v", rules)
	}
	if a, _ := st.GetAutomation(ctx, "auto_old"); a != nil {
		t.Fatal("the automation is still there")
	}
}

func TestAssignmentRuleSkipsItemsFailingTheCheck(t *testing.T) {
	ts := newTestServer(t)
	agent := postJSON[domain.Agent](t, ts.URL+"/api/v1/agents", map[string]any{
		"workspaceId": "ws_default", "name": "dev", "backend": "codex",
	})
	rule := postJSON[domain.AssignmentRule](t, ts.URL+"/api/v1/assignment-rules", map[string]any{
		"workspaceId": "ws_default", "name": "all issues", "provider": "github", "agentId": agent.ID,
		"skip": map[string]any{"labels": []string{"video", " "}, "words": []string{"video editor"}},
	})
	if len(rule.Skip.Labels) != 1 || len(rule.Skip.Words) != 1 {
		t.Fatalf("stored skip = %+v", rule.Skip)
	}
	for _, c := range []struct {
		id, title string
		labels    []string
		assigned  bool
	}{
		{"601", "Crop fails", []string{"Video"}, false},
		{"602", "Video Editor: crop fails", nil, false},
		{"603", "Skill upload fails", []string{"bug"}, true},
	} {
		task := postJSON[domain.Task](t, ts.URL+"/api/v1/work/import", map[string]any{
			"provider": "github", "instance": "acme/api", "type": "issue", "id": c.id,
			"title": c.title, "labels": c.labels,
		})
		if got := task.AssigneeAgentID == agent.ID; got != c.assigned {
			t.Errorf("%s assigned = %v, want %v", c.title, got, c.assigned)
		}
	}
}

func TestSkipReasonPrefersTheTask(t *testing.T) {
	skip := domain.Skip{Words: []string{"video editor"}}
	task := &domain.Task{Title: "Video editor: crop fails"}
	if skipReason(skip, task, domain.Snapshot{}) == "" {
		t.Fatal("a comment event on a skipped task must still be skipped")
	}
	if skipReason(skip, nil, domain.Snapshot{Title: "Skill upload fails"}) != "" {
		t.Fatal("an item that passes the check was skipped")
	}
	if skipReason(domain.Skip{}, task, domain.Snapshot{}) != "" {
		t.Fatal("an empty check skipped an item")
	}
}
