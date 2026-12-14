package api

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestFlowsAreSavedCheckedAndListed(t *testing.T) {
	ts, _, _ := newGroupTestServer(t)
	templates := getJSON[struct{ Items []domain.Flow }](t, ts.URL+"/api/v1/flow-templates")
	if len(templates.Items) == 0 || templates.Items[0].ID != "one-agent" {
		t.Fatalf("templates = %+v", templates.Items)
	}
	review := templates.Items[1]

	created := postJSON[domain.Flow](t, ts.URL+"/api/v1/flows", map[string]any{
		"workspaceId": "ws_default", "name": " Fix with a check ", "steps": review.Steps,
	})
	if created.ID == "" || created.Name != "Fix with a check" || len(created.Steps) != 3 {
		t.Fatalf("created = %+v", created)
	}

	// A broken flow is refused with every problem it has.
	status, refused := doAs[struct {
		Error struct {
			Code   string   `json:"code"`
			Errors []string `json:"errors"`
		} `json:"error"`
	}](t, http.MethodPut, ts.URL+"/api/v1/flows/"+created.ID, "", map[string]any{
		"name": "Broken", "steps": []domain.FlowStep{{ID: "check", Kind: domain.FlowAgent, Slot: "r", Result: domain.ResultVerdict}, {ID: "p", Kind: domain.FlowPublish}, {ID: "x", Kind: domain.FlowAgent, Slot: "a"}},
	})
	if status != http.StatusUnprocessableEntity || refused.Error.Code != "E_FLOW" || len(refused.Error.Errors) < 2 {
		t.Fatalf("broken flow: %d %+v", status, refused)
	}

	steps := append([]domain.FlowStep(nil), review.Steps...)
	steps[2].PullRequest = true
	status, updated := doAs[domain.Flow](t, http.MethodPut, ts.URL+"/api/v1/flows/"+created.ID, "", map[string]any{"name": "Fix and open a draft", "steps": steps})
	if status != http.StatusOK || !updated.OpensPullRequest() {
		t.Fatalf("update: %d %+v", status, updated)
	}
	list := getJSON[struct{ Items []domain.Flow }](t, ts.URL+"/api/v1/flows?workspace=ws_default")
	if len(list.Items) != 1 || list.Items[0].Name != "Fix and open a draft" || !list.Items[0].OpensPullRequest() {
		t.Fatalf("list = %+v", list.Items)
	}

	if status, _ := doAs[any](t, http.MethodDelete, ts.URL+"/api/v1/flows/"+created.ID, "", nil); status != http.StatusNoContent {
		t.Fatalf("delete = %d", status)
	}
	if status, _ := doAs[any](t, http.MethodGet, ts.URL+"/api/v1/flows/"+created.ID, "", nil); status != http.StatusNotFound {
		t.Fatalf("deleted flow still found: %d", status)
	}
	if status, _ := doAs[any](t, http.MethodPost, ts.URL+"/api/v1/flows", "", map[string]any{"name": "", "steps": review.Steps}); status != http.StatusBadRequest {
		t.Fatalf("nameless flow = %d", status)
	}
}

func TestOneAgentRunsAFlowWithAReviewer(t *testing.T) {
	ts, st, srv := newGroupTestServer(t)
	ctx := t.Context()
	task := importTask(t, ts.URL, "701")
	gr := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+task.ID+"/group-runs", map[string]any{
		"flowId": "work-and-review", "agentId": "codex", "slots": map[string]string{"reviewer": "gemini"}, "repo": "acme/api",
	})
	if gr.GroupID != "" || gr.Spec == nil || gr.Phase != domain.GroupPhaseWork || len(gr.Assignments) != 1 {
		t.Fatalf("started = %+v", gr)
	}
	work, _ := st.GetRun(ctx, gr.Assignments[0].RunID)
	if work.AgentID != "codex" || !strings.Contains(work.Prompt, "gemini: reviewer") || !strings.Contains(work.Prompt, "they check your changes") || strings.Contains(work.Prompt, "pull request") {
		t.Fatalf("work run = %s %q", work.AgentID, work.Prompt)
	}
	if got, _ := st.GetTask(ctx, task.ID); got.AssigneeAgentID != "codex" {
		t.Fatalf("assignee = %q", got.AssigneeAgentID)
	}

	finishRun(t, st, work.ID, domain.RunSucceeded, "Fixed.\nREPORT: fixed")
	srv.AdvanceGroupRuns(ctx)
	review, _ := st.GetGroupRun(ctx, gr.ID)
	if review.Phase != domain.GroupPhaseReview || review.ReviewRunID == "" {
		t.Fatalf("review = %+v", review)
	}
	if run, _ := st.GetRun(ctx, review.ReviewRunID); run.AgentID != "gemini" {
		t.Fatalf("reviewed by %s", run.AgentID)
	}
	finishRun(t, st, review.ReviewRunID, domain.RunSucceeded, "VERDICT: CHANGES add a test")
	srv.AdvanceGroupRuns(ctx)
	again, _ := st.GetGroupRun(ctx, gr.ID)
	if again.Phase != domain.GroupPhaseWork || again.Round != 1 {
		t.Fatalf("second round = %+v", again)
	}
	retry, _ := st.GetRun(ctx, again.Assignments[0].RunID)
	if !strings.Contains(retry.Prompt, "add a test") || strings.Contains(retry.Prompt, reworkReport) {
		t.Fatalf("retry prompt = %q", retry.Prompt)
	}
	finishRun(t, st, retry.ID, domain.RunSucceeded, "Fixed with a test.")
	srv.AdvanceGroupRuns(ctx)
	last, _ := st.GetGroupRun(ctx, gr.ID)
	finishRun(t, st, last.ReviewRunID, domain.RunSucceeded, "VERDICT: APPROVED")
	srv.AdvanceGroupRuns(ctx)
	done, _ := st.GetGroupRun(ctx, gr.ID)
	if done.Status != domain.GroupRunSucceeded || done.PublishJobID != "" {
		t.Fatalf("done = %+v", done)
	}
	notes, _ := st.ListTaskNotes(ctx, task.ID)
	if !slices.ContainsFunc(notes, func(n *domain.TaskNote) bool { return strings.Contains(n.Body, "were not pushed") }) {
		t.Fatalf("notes = %+v", notes)
	}
}

func TestOneAgentAloneReadsOnlyTheTask(t *testing.T) {
	ts, st, _ := newGroupTestServer(t)
	task := importTask(t, ts.URL, "702")
	gr := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+task.ID+"/group-runs", map[string]any{"flowId": "one-agent", "agentId": "codex"})
	run, _ := st.GetRun(t.Context(), gr.Assignments[0].RunID)
	if !strings.HasPrefix(run.Prompt, "\nTask:\n") || strings.Contains(run.Prompt, "MEMORY") {
		t.Fatalf("prompt = %q", run.Prompt)
	}
}

func TestFlowNeedsEverySlotFilled(t *testing.T) {
	ts, _, _ := newGroupTestServer(t)
	task := importTask(t, ts.URL, "703")
	status, _ := doAs[any](t, http.MethodPost, ts.URL+"/api/v1/tasks/"+task.ID+"/group-runs", "", map[string]any{"flowId": "work-and-review"})
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("unfilled flow = %d", status)
	}
	status, _ = doAs[any](t, http.MethodPost, ts.URL+"/api/v1/tasks/"+task.ID+"/group-runs", "", map[string]any{"flowId": "flow_missing", "agentId": "codex"})
	if status != http.StatusBadRequest {
		t.Fatalf("unknown flow = %d", status)
	}
}

func TestGroupWorksASharedFlow(t *testing.T) {
	ts, st, srv := newGroupTestServer(t)
	ctx := t.Context()
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"}, [2]string{"codex", "implementer"}, [2]string{"gemini", "reviewer"})
	status, _ := doAs[any](t, http.MethodPut, ts.URL+"/api/v1/groups/"+group.ID+"/shared-flow", "", map[string]any{"flowId": "work-and-review", "slots": map[string]string{"reviewer": "stranger"}})
	if status != http.StatusBadRequest {
		t.Fatalf("a stranger took a slot: %d", status)
	}
	status, saved := doAs[domain.Group](t, http.MethodPut, ts.URL+"/api/v1/groups/"+group.ID+"/shared-flow", "", map[string]any{"flowId": "work-and-review"})
	if status != http.StatusOK || saved.FlowID != "work-and-review" {
		t.Fatalf("shared flow: %d %+v", status, saved)
	}

	task := importTask(t, ts.URL, "711")
	gr := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+task.ID+"/group-runs", map[string]any{"groupId": group.ID, "repo": "acme/api"})
	if gr.GroupID != group.ID || gr.Spec == nil || gr.Slots["implementer"] != "codex" || gr.Slots["reviewer"] != "gemini" {
		t.Fatalf("started = %+v", gr)
	}
	work, _ := st.GetRun(ctx, gr.Assignments[0].RunID)
	// Members still read the charter and keep the group's lessons.
	if work.AgentID != "codex" || !strings.Contains(work.Prompt, "Ship small, tested changes.") || !strings.Contains(work.Prompt, "MEMORY:") {
		t.Fatalf("work run = %s %q", work.AgentID, work.Prompt)
	}
	finishRun(t, st, work.ID, domain.RunSucceeded, "Fixed.\nMEMORY: checkout tests need a clock")
	srv.AdvanceGroupRuns(ctx)
	review, _ := st.GetGroupRun(ctx, gr.ID)
	if run, _ := st.GetRun(ctx, review.ReviewRunID); run == nil || run.AgentID != "gemini" {
		t.Fatalf("review = %+v", review)
	}
	finishRun(t, st, review.ReviewRunID, domain.RunSucceeded, "VERDICT: APPROVED")
	srv.AdvanceGroupRuns(ctx)
	if done, _ := st.GetGroupRun(ctx, gr.ID); done.Status != domain.GroupRunSucceeded || done.PublishJobID != "" {
		t.Fatalf("done = %+v", done)
	}
	if memories, _ := st.ListGroupMemories(ctx, group.ID, 10); len(memories) != 1 {
		t.Fatalf("memories = %+v", memories)
	}

	// Back to its own flow.
	if status, saved := doAs[domain.Group](t, http.MethodPut, ts.URL+"/api/v1/groups/"+group.ID+"/shared-flow", "", map[string]any{"flowId": ""}); status != http.StatusOK || saved.FlowID != "" {
		t.Fatalf("own flow again: %d %+v", status, saved)
	}
}

func TestGroupWithoutAReviewerPassesTheReview(t *testing.T) {
	ts, st, srv := newGroupTestServer(t)
	ctx := t.Context()
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"}, [2]string{"codex", "implementer"})
	doAs[any](t, http.MethodPut, ts.URL+"/api/v1/groups/"+group.ID+"/shared-flow", "", map[string]any{"flowId": "work-and-review"})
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

func TestAssignmentRuleStartsAFlow(t *testing.T) {
	ts, st, _ := newGroupTestServer(t)
	ctx := t.Context()
	dev := postJSON[domain.Agent](t, ts.URL+"/api/v1/agents", map[string]any{"workspaceId": "ws_default", "name": "dev", "backend": "claude"})
	checker := postJSON[domain.Agent](t, ts.URL+"/api/v1/agents", map[string]any{"workspaceId": "ws_default", "name": "checker", "backend": "codex"})
	if status, _ := doAs[any](t, http.MethodPost, ts.URL+"/api/v1/assignment-rules", "", map[string]any{
		"provider": "github", "label": "bug", "agentId": dev.ID, "flowId": "no-such-flow", "autoDispatch": true,
	}); status != http.StatusBadRequest {
		t.Fatalf("a rule with an unknown flow: %d", status)
	}
	rule := postJSON[domain.AssignmentRule](t, ts.URL+"/api/v1/assignment-rules", map[string]any{
		"provider": "github", "agentId": dev.ID, "flowId": "work-and-review", "slots": map[string]string{"reviewer": checker.ID, "nobody": checker.ID},
		"autoDispatch": true, "repo": "acme/api",
	})
	if rule.FlowID != "work-and-review" || len(rule.Slots) != 1 || rule.Slots["reviewer"] != checker.ID {
		t.Fatalf("rule = %+v", rule)
	}
	task := importTask(t, ts.URL, "901")
	runs, _ := st.ListGroupRuns(ctx, task.ID, domain.GroupRunRunning)
	if len(runs) != 1 || runs[0].Spec == nil || runs[0].Slots["implementer"] != dev.ID || runs[0].Slots["reviewer"] != checker.ID {
		t.Fatalf("flow runs = %+v", runs)
	}
	if work, _ := st.GetRun(ctx, runs[0].Assignments[0].RunID); work == nil || work.AgentID != dev.ID {
		t.Fatalf("work = %+v", work)
	}
}

func TestDescriptionDraftsAFlowTheChecksAccept(t *testing.T) {
	ts, st, _ := newGroupTestServer(t)
	ctx := t.Context()
	agent := postJSON[domain.Agent](t, ts.URL+"/api/v1/agents", map[string]any{"workspaceId": "ws_default", "name": "drafter", "backend": "claude"})
	type draftView struct {
		ID, Status, RunID string
		Attempt           int
		Flow              *domain.Flow
		Errors            []string
	}
	draft := postJSON[draftView](t, ts.URL+"/api/v1/flows/draft", map[string]any{"agentId": agent.ID, "description": "Fix it, have another agent check, I push myself."})
	first, _ := st.GetRun(ctx, draft.RunID)
	if first.AgentID != agent.ID || first.TaskID != "" || !strings.Contains(first.Prompt, "I push myself.") {
		t.Fatalf("draft run = %s %q", first.AgentID, first.Prompt)
	}
	poll := func() draftView {
		_, out := doAs[draftView](t, http.MethodGet, ts.URL+"/api/v1/flows/draft/"+draft.ID, "", nil)
		return out
	}
	// A verdict with nothing to send back to fails the checks and goes back.
	finishRun(t, st, first.ID, domain.RunSucceeded, "```json\n"+`{"steps": [{"kind": "agent", "slot": "reviewer", "result": "verdict"}]}`+"\n```")
	retry := poll()
	if retry.Status != "drafting" || retry.Attempt != 2 {
		t.Fatalf("retry = %+v", retry)
	}
	if second, _ := st.GetRun(ctx, retry.RunID); !strings.Contains(second.Prompt, "no step before it that changes the work") {
		t.Fatalf("fix prompt lacks the problems: %q", second.Prompt)
	}
	finishRun(t, st, retry.RunID, domain.RunSucceeded, "Work, then review.\n```json\n"+
		`{"name": "Fix and check", "steps": [{"kind": "agent", "slot": "implementer"}, {"kind": "agent", "slot": "reviewer", "access": "read", "result": "verdict"}, {"kind": "publish"}]}`+"\n```")
	ready := poll()
	if ready.Status != "ready" || len(ready.Errors) != 0 || ready.Flow == nil || ready.Flow.Name != "Fix and check" || ready.Flow.Steps[0].ID == "" {
		t.Fatalf("ready = %+v", ready)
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
