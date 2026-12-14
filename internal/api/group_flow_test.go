package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestGroupWithoutAReviewerPassesTheReview(t *testing.T) {
	ts, st, srv := newGroupTestServer(t)
	ctx := t.Context()
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"}, [2]string{"codex", "implementer"})
	flow := domain.Flow{Steps: []domain.FlowStep{
		{ID: "work", Kind: domain.FlowAgent, Slot: "implementer"},
		{ID: "review", Kind: domain.FlowAgent, Slot: "reviewer", Access: domain.AccessRead, Result: domain.ResultVerdict},
		{ID: "publish", Kind: domain.FlowPublish},
	}}
	if status, _ := doAs[any](t, http.MethodPut, ts.URL+"/api/v1/groups/"+group.ID+"/own-flow", "", flow); status != http.StatusOK {
		t.Fatalf("own flow: %d", status)
	}
	task := importTask(t, ts.URL, "712")
	gr := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+task.ID+"/group-runs", map[string]any{"groupId": group.ID})
	finishRun(t, st, gr.Assignments[0].RunID, domain.RunSucceeded, "Done.")
	srv.AdvanceGroupRuns(ctx)
	if done, _ := st.GetGroupRun(ctx, gr.ID); done.Status != domain.GroupRunSucceeded || done.ReviewRunID != "" {
		t.Fatalf("done = %+v", done)
	}
}

// A group's own flow in generic steps runs the same prompts as the flow it
// was converted from, step by step.
func TestGroupOwnFlowRunsLikeTheFlowItCameFrom(t *testing.T) {
	ts, st, srv := newGroupTestServer(t)
	ctx := t.Context()
	members := [][2]string{{"claude", "lead"}, {"codex", "implementer"}, {"gemini", "reviewer"}}
	before := groupWithMembers(t, ts.URL, members...)
	after := groupWithMembers(t, ts.URL, members...)
	_, view := doAs[groupFlowView](t, http.MethodGet, ts.URL+"/api/v1/groups/"+before.ID+"/flow", "", nil)
	if status, saved := doAs[groupFlowView](t, http.MethodPut, ts.URL+"/api/v1/groups/"+after.ID+"/own-flow", "", view.Spec); status != http.StatusOK || !saved.Custom {
		t.Fatalf("own flow: %d %+v", status, saved)
	}

	prompts := func(group domain.Group, issue string) []string {
		task := importTask(t, ts.URL, issue)
		gr := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+task.ID+"/group-runs", map[string]any{"groupId": group.ID, "repo": "acme/api"})
		clean := func(runID string) string {
			run, _ := st.GetRun(ctx, runID)
			return strings.NewReplacer(task.ID, "TASK", issue, "N", group.ID, "GROUP").Replace(run.Prompt)
		}
		out := []string{clean(gr.PlanRunID)}
		finishRun(t, st, gr.PlanRunID, domain.RunSucceeded, "Split it.\n```json\n"+
			`{"kind": "bug", "assignments": [{"agentId": "codex", "task": "fix the API"}]}`+"\n```")
		srv.AdvanceGroupRuns(ctx)
		work, _ := st.GetGroupRun(ctx, gr.ID)
		out = append(out, clean(work.Assignments[0].RunID))
		finishRun(t, st, work.Assignments[0].RunID, domain.RunSucceeded, "API fixed.")
		srv.AdvanceGroupRuns(ctx)
		review, _ := st.GetGroupRun(ctx, gr.ID)
		out = append(out, clean(review.ReviewRunID))
		finishRun(t, st, review.ReviewRunID, domain.RunSucceeded, "VERDICT: CHANGES add a test")
		srv.AdvanceGroupRuns(ctx)
		rework, _ := st.GetGroupRun(ctx, gr.ID)
		return append(out, clean(rework.Assignments[0].RunID))
	}
	old, now := prompts(before, "801"), prompts(after, "802")
	for i := range old {
		if old[i] != now[i] {
			t.Fatalf("prompt %d differs:\n--- before\n%s\n--- after\n%s", i, old[i], now[i])
		}
	}
}

func TestGroupOwnFlowCanKeepTheWorkLocal(t *testing.T) {
	ts, st, srv := newGroupTestServer(t)
	ctx := t.Context()
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"}, [2]string{"codex", "implementer"}, [2]string{"gemini", "reviewer"})
	flow := domain.Flow{Steps: []domain.FlowStep{
		{ID: "work", Kind: domain.FlowAgent, Slot: "codex"},
		{ID: "review", Kind: domain.FlowAgent, Slot: "reviewer", Access: domain.AccessRead, Result: domain.ResultVerdict},
		{ID: "publish", Kind: domain.FlowPublish},
	}}
	if status, _ := doAs[any](t, http.MethodPut, ts.URL+"/api/v1/groups/"+group.ID+"/own-flow", "", domain.Flow{Steps: []domain.FlowStep{{ID: "work", Kind: domain.FlowAgent, Slot: "security"}}}); status != http.StatusUnprocessableEntity {
		t.Fatalf("a slot nobody takes was saved: %d", status)
	}
	if status, _ := doAs[any](t, http.MethodPut, ts.URL+"/api/v1/groups/"+group.ID+"/own-flow", "", flow); status != http.StatusOK {
		t.Fatalf("own flow: %d", status)
	}
	task := importTask(t, ts.URL, "803")
	gr := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+task.ID+"/group-runs", map[string]any{"groupId": group.ID, "repo": "acme/api"})
	work, _ := st.GetRun(ctx, gr.Assignments[0].RunID)
	if work.AgentID != "codex" || !strings.Contains(work.Prompt, "Ship small, tested changes.") {
		t.Fatalf("work = %s %q", work.AgentID, work.Prompt)
	}
	finishRun(t, st, work.ID, domain.RunSucceeded, "Done.")
	srv.AdvanceGroupRuns(ctx)
	review, _ := st.GetGroupRun(ctx, gr.ID)
	finishRun(t, st, review.ReviewRunID, domain.RunSucceeded, "VERDICT: APPROVED")
	srv.AdvanceGroupRuns(ctx)
	if done, _ := st.GetGroupRun(ctx, gr.ID); done.Status != domain.GroupRunSucceeded || done.PublishJobID != "" {
		t.Fatalf("done = %+v", done)
	}
}

func TestScheduledAutomationHandsItsTaskToAGroup(t *testing.T) {
	ts, st, _ := newGroupTestServer(t)
	ctx := t.Context()
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"}, [2]string{"codex", "implementer"})
	if status, _ := doAs[any](t, http.MethodPost, ts.URL+"/api/v1/automations", "", map[string]any{
		"kind": "schedule", "name": "Nightly", "schedule": "0 3 * * *", "groupId": "grp_missing", "prompt": "x",
	}); status != http.StatusBadRequest {
		t.Fatalf("a missing group: %d", status)
	}
	auto := postJSON[unifiedAutomation](t, ts.URL+"/api/v1/automations", map[string]any{
		"kind": "schedule", "name": "Weekly dependencies", "schedule": "0 9 * * 1", "groupId": group.ID, "prompt": "Check for dependency updates.",
	})
	if auto.GroupID != group.ID || auto.AgentID != "" {
		t.Fatalf("automation = %+v", auto)
	}
	status, run := doAs[domain.Run](t, http.MethodPost, ts.URL+"/api/v1/automations/"+auto.ID+"/run", "", nil)
	if status != http.StatusAccepted || run.AgentID != "claude" || run.TaskID == "" {
		t.Fatalf("run now: %d %+v", status, run)
	}
	task, _ := st.GetTask(ctx, run.TaskID)
	if task.Title != "Weekly dependencies" || task.Body != "Check for dependency updates." || !strings.Contains(run.Prompt, "Check for dependency updates.") {
		t.Fatalf("task = %q %q, plan prompt = %q", task.Title, task.Body, run.Prompt)
	}
	if runs, _ := st.ListGroupRuns(ctx, task.ID, domain.GroupRunRunning); len(runs) != 1 || runs[0].GroupID != group.ID {
		t.Fatalf("group runs = %+v", runs)
	}
	// The same automation again, while the group still works on it, does not start twice.
	if status, _ := doAs[any](t, http.MethodPost, ts.URL+"/api/v1/automations/"+auto.ID+"/run", "", nil); status == http.StatusAccepted {
		t.Fatal("started a second group run on the same task")
	}
}

func TestEventAutomationHandsTheEventToAGroup(t *testing.T) {
	ts, st, _ := newGroupTestServer(t)
	ctx := t.Context()
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"}, [2]string{"codex", "implementer"})
	if err := st.UpsertAutomation(ctx, &domain.Automation{
		ID: "auto_group", WorkspaceID: "ws_default", Provider: "github", Instance: "acme/api", GroupID: group.ID,
		TriggerKind: domain.TriggerLabel, TriggerValue: "agent:fix", Prompt: "Add a regression test.", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(ts.URL+"/webhooks/github/auto_group", "application/json", strings.NewReader(issuePayload))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	runs, _ := st.ListRuns(ctx, "", "", 10)
	if len(runs) != 1 || runs[0].AgentID != "claude" || !strings.Contains(runs[0].Prompt, "Add a regression test.") || !strings.Contains(runs[0].Prompt, "flaky test") {
		t.Fatalf("runs = %+v", runs)
	}
}
