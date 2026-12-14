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
