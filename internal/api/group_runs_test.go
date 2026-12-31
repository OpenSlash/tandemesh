package api

import (
	"bytes"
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
	"github.com/OpenSlash/tandemesh/internal/scheduler"
	"github.com/OpenSlash/tandemesh/internal/store"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func newGroupTestServer(t *testing.T) (*httptest.Server, *store.Store, *Server) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	srv := New(config.Config{User: "alice", DBPath: dbPath}, st, nil, hub.New(), testRegistry(), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	return ts, st, srv
}

// finishRun ends a run with a reply, as an agent would.
func finishRun(t *testing.T, st *store.Store, runID string, status domain.RunStatus, reply string) {
	t.Helper()
	if _, err := st.AppendEvent(t.Context(), runID, "agent.message.complete", map[string]any{"role": "assistant", "text": reply}); err != nil {
		t.Fatal(err)
	}
	if ok, err := st.UpdateStatus(t.Context(), runID, domain.RunQueued, status, "", ""); err != nil || !ok {
		t.Fatalf("finish %s: ok=%v err=%v", runID, ok, err)
	}
}

func groupWithMembers(t *testing.T, url string, members ...[2]string) domain.Group {
	t.Helper()
	group := postJSON[domain.Group](t, url+"/api/v1/groups", map[string]string{
		"workspaceId": "ws_default", "name": "Launch crew", "description": "Ship small, tested changes.",
	})
	for _, m := range members {
		postJSON[domain.GroupMember](t, url+"/api/v1/groups/"+group.ID+"/members", map[string]string{"agentId": m[0], "role": m[1]})
	}
	return group
}

func importTask(t *testing.T, url, id string) domain.Task {
	t.Helper()
	return postJSON[domain.Task](t, url+"/api/v1/work/import", map[string]any{
		"provider": "github", "instance": "acme/api", "type": "issue", "id": id, "title": "fix checkout",
	})
}

func TestGroupLeadPlansMembersWorkReviewerLoops(t *testing.T) {
	ts, st, srv := newGroupTestServer(t)
	ctx := t.Context()
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"}, [2]string{"codex", "implementer"}, [2]string{"gemini", "reviewer"})
	task := importTask(t, ts.URL, "501")

	gr := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+task.ID+"/group-runs", map[string]any{"groupId": group.ID, "repo": "acme/api"})
	if gr.Phase != domain.GroupPhasePlan || gr.PlanRunID == "" {
		t.Fatalf("started = %+v", gr)
	}
	plan, _ := st.GetRun(ctx, gr.PlanRunID)
	if plan.AgentID != "claude" || !strings.Contains(plan.Prompt, "Ship small, tested changes.") {
		t.Fatalf("plan run = %s %q", plan.AgentID, plan.Prompt)
	}
	if got, _ := st.GetTask(ctx, task.ID); got.AssigneeGroupID != group.ID {
		t.Fatalf("task executor = %q", got.AssigneeGroupID)
	}

	finishRun(t, st, gr.PlanRunID, domain.RunSucceeded, "Split it.\n```json\n"+
		`{"sequential": false, "assignments": [{"agentId": "codex", "task": "fix the API"}, {"agentId": "claude", "task": "fix the UI"}, {"agentId": "stranger", "task": "x"}]}`+"\n```")
	srv.AdvanceGroupRuns(ctx)
	gr1, _ := st.GetGroupRun(ctx, gr.ID)
	if gr1.Phase != domain.GroupPhaseWork || len(gr1.Assignments) != 2 || gr1.Assignments[0].RunID == "" || gr1.Assignments[1].RunID == "" {
		t.Fatalf("work = %+v", gr1)
	}
	api, _ := st.GetRun(ctx, gr1.Assignments[0].RunID)
	if api.AgentID != "codex" || !strings.Contains(api.Prompt, "fix the API") {
		t.Fatalf("member run = %s %q", api.AgentID, api.Prompt)
	}

	finishRun(t, st, gr1.Assignments[0].RunID, domain.RunSucceeded, "API fixed.\nMEMORY: run make test before pushing")
	finishRun(t, st, gr1.Assignments[1].RunID, domain.RunSucceeded, "UI fixed.")
	srv.AdvanceGroupRuns(ctx)
	gr2, _ := st.GetGroupRun(ctx, gr.ID)
	if gr2.Phase != domain.GroupPhaseReview || gr2.ReviewRunID == "" {
		t.Fatalf("review = %+v", gr2)
	}
	review, _ := st.GetRun(ctx, gr2.ReviewRunID)
	if review.AgentID != "gemini" || !strings.Contains(review.Prompt, "API fixed.") || !strings.Contains(review.Prompt, "UI fixed.") {
		t.Fatalf("review prompt = %q", review.Prompt)
	}

	// The reviewer sends it back: every part runs again with the feedback.
	finishRun(t, st, gr2.ReviewRunID, domain.RunSucceeded, "Missing a test.\nVERDICT: CHANGES add a regression test")
	srv.AdvanceGroupRuns(ctx)
	gr3, _ := st.GetGroupRun(ctx, gr.ID)
	if gr3.Phase != domain.GroupPhaseWork || gr3.Round != 1 || gr3.Assignments[0].RunID == gr1.Assignments[0].RunID {
		t.Fatalf("second round = %+v", gr3)
	}
	retry, _ := st.GetRun(ctx, gr3.Assignments[0].RunID)
	if !strings.Contains(retry.Prompt, "add a regression test") || !strings.Contains(retry.Prompt, "run make test before pushing") {
		t.Fatalf("retry prompt lacks feedback or memory: %q", retry.Prompt)
	}
	// With a repo, the reworked report describes the whole pull request.
	if strings.Contains(retry.Prompt, reworkReport) != (gr.Repo != "") {
		t.Fatalf("rework report hint with repo %q: %q", gr.Repo, retry.Prompt)
	}

	finishRun(t, st, gr3.Assignments[0].RunID, domain.RunSucceeded, "API fixed with a test.")
	finishRun(t, st, gr3.Assignments[1].RunID, domain.RunSucceeded, "UI fixed.")
	srv.AdvanceGroupRuns(ctx)
	gr4, _ := st.GetGroupRun(ctx, gr.ID)
	finishRun(t, st, gr4.ReviewRunID, domain.RunSucceeded, "VERDICT: APPROVED")
	srv.AdvanceGroupRuns(ctx)
	gr5, _ := st.GetGroupRun(ctx, gr.ID)
	if gr5.Phase != domain.GroupPhaseSummary || gr5.SummaryRunID == "" {
		t.Fatalf("summary = %+v", gr5)
	}
	summary, _ := st.GetRun(ctx, gr5.SummaryRunID)
	if summary.AgentID != "claude" {
		t.Fatalf("summary by %s", summary.AgentID)
	}
	finishRun(t, st, gr5.SummaryRunID, domain.RunSucceeded, "Both fixed.\nMEMORY: checkout has UI and API halves")
	srv.AdvanceGroupRuns(ctx)
	done, _ := st.GetGroupRun(ctx, gr.ID)
	if done.Status != domain.GroupRunSucceeded {
		t.Fatalf("done = %+v", done)
	}
	// The summary, not the last member's report, describes the result.
	if got := srv.groupSummary(ctx, done); got != "Both fixed." {
		t.Fatalf("group summary = %q", got)
	}
	memories, _ := st.ListGroupMemories(ctx, group.ID, 10)
	if len(memories) != 2 {
		t.Fatalf("memories = %+v", memories)
	}
	notes, _ := st.ListTaskNotes(ctx, task.ID)
	if len(notes) == 0 || !strings.HasPrefix(notes[0].Body, "Plan (in parallel)") {
		t.Fatalf("notes = %+v", notes)
	}
}

func TestSingleMemberGroupWorksWithoutPlanning(t *testing.T) {
	ts, st, srv := newGroupTestServer(t)
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"})
	task := importTask(t, ts.URL, "502")
	gr := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+task.ID+"/group-runs", map[string]any{"groupId": group.ID})
	if gr.PlanRunID != "" || len(gr.Assignments) != 1 || gr.Assignments[0].RunID == "" {
		t.Fatalf("started = %+v", gr)
	}
	finishRun(t, st, gr.Assignments[0].RunID, domain.RunSucceeded, "done")
	srv.AdvanceGroupRuns(t.Context())
	if got, _ := st.GetGroupRun(t.Context(), gr.ID); got.Status != domain.GroupRunSucceeded {
		t.Fatalf("got = %+v", got)
	}
}

func TestSequentialPlanStartsPartsInOrder(t *testing.T) {
	ts, st, srv := newGroupTestServer(t)
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"}, [2]string{"codex", "implementer"})
	task := importTask(t, ts.URL, "503")
	gr := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+task.ID+"/group-runs", map[string]any{"groupId": group.ID})
	finishRun(t, st, gr.PlanRunID, domain.RunSucceeded, "```json\n"+
		`{"sequential": true, "assignments": [{"agentId": "codex", "task": "write the migration"}, {"agentId": "claude", "task": "use it"}]}`+"\n```")
	srv.AdvanceGroupRuns(t.Context())
	got, _ := st.GetGroupRun(t.Context(), gr.ID)
	if !got.Sequential || got.Assignments[0].RunID == "" || got.Assignments[1].RunID != "" {
		t.Fatalf("first part = %+v", got)
	}
	finishRun(t, st, got.Assignments[0].RunID, domain.RunSucceeded, "migration 0042 added")
	srv.AdvanceGroupRuns(t.Context())
	got, _ = st.GetGroupRun(t.Context(), gr.ID)
	second, _ := st.GetRun(t.Context(), got.Assignments[1].RunID)
	if second == nil || !strings.Contains(second.Prompt, "migration 0042 added") {
		t.Fatalf("second part = %+v", got)
	}
}

func TestFailedMemberRunFailsTheGroupRun(t *testing.T) {
	ts, st, srv := newGroupTestServer(t)
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"})
	task := importTask(t, ts.URL, "504")
	gr := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+task.ID+"/group-runs", map[string]any{"groupId": group.ID})
	finishRun(t, st, gr.Assignments[0].RunID, domain.RunFailed, "")
	srv.AdvanceGroupRuns(t.Context())
	got, _ := st.GetGroupRun(t.Context(), gr.ID)
	if got.Status != domain.GroupRunFailed || got.Error == "" {
		t.Fatalf("got = %+v", got)
	}
}

func TestCancelGroupRunStopsMemberRuns(t *testing.T) {
	ts, st, _ := newGroupTestServer(t)
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"})
	task := importTask(t, ts.URL, "505")
	gr := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+task.ID+"/group-runs", map[string]any{"groupId": group.ID})
	cancelled := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/group-runs/"+gr.ID+"/cancel", map[string]any{})
	if cancelled.Status != domain.GroupRunCancelled {
		t.Fatalf("cancelled = %+v", cancelled)
	}
	if run, _ := st.GetRun(t.Context(), gr.Assignments[0].RunID); run.Status != domain.RunCancelled {
		t.Fatalf("member run = %s", run.Status)
	}
}

func TestGroupHasOneLead(t *testing.T) {
	ts, _, _ := newGroupTestServer(t)
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"}, [2]string{"codex", "lead"})
	detail := getJSON[struct {
		Members []domain.GroupMember `json:"members"`
	}](t, ts.URL+"/api/v1/groups/"+group.ID)
	leads := 0
	for _, m := range detail.Members {
		if m.Role == domain.RoleLead {
			leads++
			if m.AgentID != "codex" {
				t.Fatalf("lead = %s", m.AgentID)
			}
		}
	}
	if leads != 1 {
		t.Fatalf("members = %+v", detail.Members)
	}
	req, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/v1/groups/"+group.ID, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete = %v %v", resp, err)
	}
	resp.Body.Close()
}

// A charter mentions members by id: the prompt shows their current names,
// flags anyone who left, and tells each member what is said about them.
func TestCharterMentionsRenderAsNames(t *testing.T) {
	tm := &team{
		group: &domain.Group{Name: "api", Description: "Ship fixes.\n- <@agt_fix>: fix confirmed bugs\n- <@agt_gone>: triage"},
		members: []*domain.GroupMember{
			{AgentID: "agt_fix", Role: domain.RoleImplementer},
			{AgentID: "agt_lead", Role: domain.RoleLead},
		},
		agents: map[string]*domain.Agent{
			"agt_fix": {ID: "agt_fix", Name: "Fixer"}, "agt_lead": {ID: "agt_lead", Name: "Lead"}, "agt_gone": {ID: "agt_gone", Name: "Old"},
		},
		lead: "agt_lead",
	}
	brief := tm.brief("agt_fix", domain.RoleImplementer)
	for _, want := range []string{"- @Fixer: fix confirmed bugs", "@Old (not in this team): triage", "What the charter says about you:\n- @Fixer: fix confirmed bugs", "The charter replaces your own agent instructions"} {
		if !strings.Contains(brief, want) {
			t.Fatalf("brief lacks %q:\n%s", want, brief)
		}
	}
	if strings.Contains(brief, "<@") {
		t.Fatalf("raw mention left in brief:\n%s", brief)
	}
	if strings.Contains(tm.brief("agt_lead", domain.RoleLead), "What the charter says about you") {
		t.Fatal("lead is not mentioned")
	}
}

func TestParsePlanReadsTheKind(t *testing.T) {
	tm := &team{members: []*domain.GroupMember{{AgentID: "agt_a"}}}
	for _, tc := range []struct{ out, kind string }{
		{"```json\n{\"kind\": \"Bug\", \"assignments\": [{\"agentId\": \"agt_a\"}]}\n```", domain.GroupKindBug},
		{"```json\n{\"kind\": \"feature\", \"assignments\": []}\n```", domain.GroupKindFeature},
		{"```json\n{\"kind\": \"chore\", \"assignments\": []}\n```", ""},
		{"no plan", ""},
	} {
		if _, _, kind := parsePlan(tc.out, tm, domain.GroupKinds); kind != tc.kind {
			t.Errorf("parsePlan(%q) kind = %q, want %q", tc.out, kind, tc.kind)
		}
	}
}

// labelRecorder is a task platform that records labels it is asked to add.
type labelRecorder struct{ labels []string }

func (*labelRecorder) Comment(context.Context, domain.WorkRef, integration.Credential, string) (string, error) {
	return "", nil
}
func (*labelRecorder) Transition(context.Context, domain.WorkRef, integration.Credential, string) error {
	return nil
}
func (*labelRecorder) Attach(context.Context, domain.WorkRef, integration.Credential, string, string) error {
	return nil
}
func (l *labelRecorder) AddLabel(_ context.Context, work domain.WorkRef, _ integration.Credential, label string) error {
	l.labels = append(l.labels, work.Instance+"#"+work.ID+":"+label)
	return nil
}

// The lead's judgement goes back as a label only through a binding that may write.
func TestLabelTaskWritesOnlyThroughAWritableBinding(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "label.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	rec := &labelRecorder{}
	reg := integration.NewRegistry()
	if err := reg.Register(&integration.Integration{Manifest: integration.Manifest{ID: "github", Kind: integration.KindTask}, Work: rec}); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	_ = st.UpsertConnection(ctx, &domain.Connection{ID: "conn_gh", Provider: "github", Enabled: true})
	binding := &domain.ResourceBinding{ID: "bind_api", WorkspaceID: "ws_default", ConnectionID: "conn_gh", Provider: "github", ExternalID: "acme/api", Enabled: true, Direction: "read"}
	if err := st.UpsertBinding(ctx, binding); err != nil {
		t.Fatal(err)
	}
	srv := New(config.Config{}, st, nil, hub.New(), reg, testVault(t, st), slog.New(slog.NewTextHandler(io.Discard, nil)))
	task := &domain.Task{ID: "tsk_1", Provider: "github", Instance: "acme/api", WorkType: "issue", WorkID: "7"}
	srv.labelTask(ctx, task, domain.GroupKindBug)
	if len(rec.labels) != 0 {
		t.Fatalf("read-only binding labelled %v", rec.labels)
	}
	binding.Direction = "read_write"
	if err := st.UpsertBinding(ctx, binding); err != nil {
		t.Fatal(err)
	}
	srv.labelTask(ctx, task, domain.GroupKindBug)
	task.Labels = []string{"Bug"}
	srv.labelTask(ctx, task, domain.GroupKindBug)
	if len(rec.labels) != 1 || rec.labels[0] != "acme/api#7:bug" {
		t.Fatalf("labels = %v", rec.labels)
	}
}

// A feature waits at its plan: changes send it back to the lead, and only
// an approval lets members start.
func TestFeaturePlanWaitsForConfirmation(t *testing.T) {
	ts, st, srv := newGroupTestServer(t)
	ctx := t.Context()
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"}, [2]string{"codex", "implementer"})
	task := importTask(t, ts.URL, "601")
	gr := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+task.ID+"/group-runs", map[string]any{"groupId": group.ID, "repo": "acme/api"})
	featurePlan := "Add export.\n```json\n" + `{"kind": "feature", "assignments": [{"agentId": "codex", "task": "build export"}]}` + "\n```"

	finishRun(t, st, gr.PlanRunID, domain.RunSucceeded, featurePlan)
	srv.AdvanceGroupRuns(ctx)
	waiting, _ := st.GetGroupRun(ctx, gr.ID)
	if waiting.Phase != domain.GroupPhaseConfirm || waiting.Kind != domain.GroupKindFeature || waiting.GateID == "" || len(waiting.Assignments) != 0 || len(waiting.Planned) != 1 {
		t.Fatalf("confirm = %+v", waiting)
	}
	gate, _ := st.GetGate(ctx, waiting.GateID)
	if gate == nil || !strings.Contains(gate.Question, "Add export.") || strings.Contains(gate.Question, "```") {
		t.Fatalf("gate = %+v", gate)
	}
	srv.AdvanceGroupRuns(ctx)
	if still, _ := st.GetGroupRun(ctx, gr.ID); still.Phase != domain.GroupPhaseConfirm {
		t.Fatalf("moved on without a decision: %+v", still)
	}

	postJSON[domain.DecisionGate](t, ts.URL+"/api/v1/gates/"+waiting.GateID+"/resolve", map[string]any{"resolution": "CSV only, no Excel"})
	srv.AdvanceGroupRuns(ctx)
	replanned, _ := st.GetGroupRun(ctx, gr.ID)
	if replanned.Phase != domain.GroupPhasePlan || replanned.PlanRunID == gr.PlanRunID || replanned.Round != 0 {
		t.Fatalf("replan = %+v", replanned)
	}
	if plan, _ := st.GetRun(ctx, gr.PlanRunID); !strings.Contains(plan.Prompt, "this plan is the plan the task asks to confirm") {
		t.Fatalf("plan prompt does not say the plan is confirmed: %q", plan.Prompt)
	}
	if plan, _ := st.GetRun(ctx, replanned.PlanRunID); !strings.Contains(plan.Prompt, "CSV only, no Excel") {
		t.Fatalf("replan prompt lacks feedback: %q", plan.Prompt)
	}

	finishRun(t, st, replanned.PlanRunID, domain.RunSucceeded, featurePlan)
	srv.AdvanceGroupRuns(ctx)
	again, _ := st.GetGroupRun(ctx, gr.ID)
	postJSON[domain.DecisionGate](t, ts.URL+"/api/v1/gates/"+again.GateID+"/resolve", map[string]any{"resolution": "approved"})
	srv.AdvanceGroupRuns(ctx)
	working, _ := st.GetGroupRun(ctx, gr.ID)
	if working.Phase != domain.GroupPhaseWork || working.Assignments[0].RunID == "" || working.Feedback != "" {
		t.Fatalf("work = %+v", working)
	}
	if run, _ := st.GetRun(ctx, working.Assignments[0].RunID); strings.Contains(run.Prompt, "reviewer asked") {
		t.Fatalf("plan feedback reached the member as a review: %q", run.Prompt)
	}
}

func TestApprovalNoteReachesTheMembers(t *testing.T) {
	ts, st, srv := newGroupTestServer(t)
	ctx := t.Context()
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"}, [2]string{"codex", "implementer"})
	task := importTask(t, ts.URL, "604")
	gr := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+task.ID+"/group-runs", map[string]any{"groupId": group.ID, "repo": "acme/api"})
	finishRun(t, st, gr.PlanRunID, domain.RunSucceeded, "Add export.\n```json\n"+`{"kind": "feature", "assignments": [{"agentId": "codex", "task": "build export"}]}`+"\n```")
	srv.AdvanceGroupRuns(ctx)
	waiting, _ := st.GetGroupRun(ctx, gr.ID)

	postJSON[domain.DecisionGate](t, ts.URL+"/api/v1/gates/"+waiting.GateID+"/resolve", map[string]any{"resolution": "approved\nUse PostgreSQL, not SQLite."})
	srv.AdvanceGroupRuns(ctx)
	working, _ := st.GetGroupRun(ctx, gr.ID)
	if working.Phase != domain.GroupPhaseWork || working.ApprovalNote != "Use PostgreSQL, not SQLite." {
		t.Fatalf("work = %+v", working)
	}
	if run, _ := st.GetRun(ctx, working.Assignments[0].RunID); !strings.Contains(run.Prompt, "Use PostgreSQL, not SQLite.") {
		t.Fatalf("member prompt lacks the note: %q", run.Prompt)
	}
}

func TestParseApproval(t *testing.T) {
	for _, c := range []struct {
		in       string
		approved bool
		note     string
	}{
		{"approved", true, ""},
		{" Approved \n\n keep the API ", true, "keep the API"},
		{"approved by me? no, CSV only", false, ""},
		{"CSV only", false, ""},
	} {
		if ok, note := parseApproval(c.in); ok != c.approved || note != c.note {
			t.Errorf("parseApproval(%q) = %v %q", c.in, ok, note)
		}
	}
}

func TestInvestigationEndsAtThePlan(t *testing.T) {
	ts, st, srv := newGroupTestServer(t)
	ctx := t.Context()
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"}, [2]string{"codex", "implementer"})
	task := importTask(t, ts.URL, "602")
	gr := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+task.ID+"/group-runs", map[string]any{"groupId": group.ID, "repo": "acme/api"})
	if plan, _ := st.GetRun(ctx, gr.PlanRunID); !strings.Contains(plan.Prompt, "do it now") {
		t.Fatalf("plan prompt does not let the lead investigate: %q", plan.Prompt)
	}

	finishRun(t, st, gr.PlanRunID, domain.RunSucceeded, "Let me read the cache code.\nREPORT: The cache key ignores the tenant.\n```json\n"+`{"kind": "investigate", "assignments": []}`+"\n```")
	srv.AdvanceGroupRuns(ctx)
	done, _ := st.GetGroupRun(ctx, gr.ID)
	if done.Status != domain.GroupRunSucceeded || len(done.Assignments) != 0 || done.ReviewRunID != "" {
		t.Fatalf("investigation = %+v", done)
	}
	// The conclusion goes on the task without the lead's narration.
	notes, err := st.ListTaskNotes(ctx, task.ID)
	if err != nil || len(notes) == 0 || notes[len(notes)-1].Body != "The cache key ignores the tenant." {
		t.Fatalf("notes = %+v, %v", notes, err)
	}
}

func TestMembersShareTheGroupWorktree(t *testing.T) {
	ts, st, _ := newGroupTestServer(t)
	ctx := t.Context()
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"}, [2]string{"codex", "implementer"})
	task := importTask(t, ts.URL, "603")
	gr := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+task.ID+"/group-runs", map[string]any{"groupId": group.ID, "repo": "acme/api"})
	if gr.WorktreeRunID != gr.PlanRunID {
		t.Fatalf("worktree run = %q, want the plan run %q", gr.WorktreeRunID, gr.PlanRunID)
	}
	if _, ok, err := st.AssignRun(ctx, gr.PlanRunID, "mac", time.Now().Add(time.Minute)); err != nil || !ok {
		t.Fatalf("assign: ok=%v err=%v", ok, err)
	}
	if err := st.MarkWorktreeReady(ctx, gr.PlanRunID, "/runs/plan/workspace", "tandemesh/plan"); err != nil {
		t.Fatal(err)
	}

	later := &domain.Run{ID: "run_later", Repo: "acme/api", TaskID: task.ID}
	if path, branch := scheduler.GroupWorktree(ctx, st, later, "mac"); path != "/runs/plan/workspace" || branch != "tandemesh/plan" {
		t.Fatalf("same machine = %q %q", path, branch)
	}
	if path, _ := scheduler.GroupWorktree(ctx, st, later, "other"); path != "" {
		t.Fatalf("another machine got %q", path)
	}
}

func TestSentBackWorkGoesOnInTheGroupWorktree(t *testing.T) {
	ts, st, _ := newGroupTestServer(t)
	ctx := t.Context()
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"}, [2]string{"codex", "implementer"})
	task := importTask(t, ts.URL, "604")
	gr := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+task.ID+"/group-runs", map[string]any{"groupId": group.ID, "repo": "acme/api"})
	if _, ok, err := st.AssignRun(ctx, gr.PlanRunID, "mac", time.Now().Add(time.Minute)); err != nil || !ok {
		t.Fatalf("assign: ok=%v err=%v", ok, err)
	}
	if err := st.MarkWorktreeReady(ctx, gr.PlanRunID, "/runs/plan/workspace", "tandemesh/plan"); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := st.CreateRun(ctx, &domain.Run{
		ID: "run_member", WorkspaceID: task.WorkspaceID, TaskID: task.ID, Repo: "acme/api", AgentID: "codex",
		SessionID: "ses_member", Status: domain.RunSucceeded, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	done, err := st.GetGroupRun(ctx, gr.ID)
	if err != nil {
		t.Fatal(err)
	}
	done.Status = domain.GroupRunSucceeded
	if err := st.UpdateGroupRun(ctx, done); err != nil {
		t.Fatal(err)
	}
	pathOf := func(run domain.Run) string {
		run.ID, run.Repo, run.TaskID = "run_later", "acme/api", task.ID
		path, _ := scheduler.GroupWorktree(ctx, st, &run, "mac")
		return path
	}

	if path := pathOf(domain.Run{SessionID: "ses_member"}); path != "/runs/plan/workspace" {
		t.Fatalf("member's session works in %q", path)
	}
	// A leased run has the agent's own session id beside the record's.
	if path := pathOf(domain.Run{SessionRecordID: "ses_member", SessionID: "backend"}); path != "/runs/plan/workspace" {
		t.Fatalf("leased run works in %q", path)
	}
	if path := pathOf(domain.Run{SessionID: "ses_other"}); path != "" {
		t.Fatalf("an agent outside the group works in %q", path)
	}

	wt, err := st.GetWorktreeByRun(ctx, gr.PlanRunID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.ArchiveWorktree(ctx, wt.ID); err != nil {
		t.Fatal(err)
	}
	if path := pathOf(domain.Run{SessionID: "ses_member"}); path != "" {
		t.Fatalf("an archived worktree is still used: %q", path)
	}
}

func TestGroupFollowsItsOwnFlow(t *testing.T) {
	ts, st, srv := newGroupTestServer(t)
	ctx := t.Context()
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"}, [2]string{"codex", "implementer"}, [2]string{"gemini", "reviewer"})
	flow := &domain.GroupFlow{Steps: []domain.GroupStep{
		{ID: "plan", Kind: domain.StepPlan},
		{ID: "confirm", Kind: domain.StepConfirm, When: []string{domain.GroupKindFeature}},
		{ID: "test", Kind: domain.StepWork, AgentID: "codex", Prompt: "Write a failing test first.", When: []string{domain.GroupKindBug}},
		{ID: "fix", Kind: domain.StepWork},
		{ID: "review", Kind: domain.StepReview, MaxRounds: 1},
	}}
	if err := st.SetGroupFlow(ctx, group.ID, flow); err != nil {
		t.Fatal(err)
	}
	task := importTask(t, ts.URL, "604")
	gr := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+task.ID+"/group-runs", map[string]any{"groupId": group.ID})
	if len(gr.Flow.Steps) != 5 {
		t.Fatalf("flow not fixed on the run: %+v", gr.Flow)
	}

	finishRun(t, st, gr.PlanRunID, domain.RunSucceeded, "```json\n"+`{"kind": "bug", "assignments": [{"agentId": "claude", "task": "fix the cache"}]}`+"\n```")
	srv.AdvanceGroupRuns(ctx)
	testing1, _ := st.GetGroupRun(ctx, gr.ID)
	if testing1.Step != 2 || len(testing1.Assignments) != 1 || testing1.Assignments[0].AgentID != "codex" {
		t.Fatalf("test step = %+v", testing1)
	}
	first, _ := st.GetRun(ctx, testing1.Assignments[0].RunID)
	if !strings.Contains(first.Prompt, "Write a failing test first.") {
		t.Fatalf("test prompt = %q", first.Prompt)
	}

	finishRun(t, st, first.ID, domain.RunSucceeded, "Added TestCacheKeyHasTenant, failing.")
	srv.AdvanceGroupRuns(ctx)
	fixing, _ := st.GetGroupRun(ctx, gr.ID)
	if fixing.Step != 3 || len(fixing.Assignments) != 2 || fixing.Assignments[1].AgentID != "claude" {
		t.Fatalf("fix step = %+v", fixing)
	}
	second, _ := st.GetRun(ctx, fixing.Assignments[1].RunID)
	if !strings.Contains(second.Prompt, "TestCacheKeyHasTenant") || !strings.Contains(second.Prompt, "fix the cache") {
		t.Fatalf("fix prompt lacks the earlier step: %q", second.Prompt)
	}

	finishRun(t, st, second.ID, domain.RunSucceeded, "Fixed.")
	srv.AdvanceGroupRuns(ctx)
	reviewing, _ := st.GetGroupRun(ctx, gr.ID)
	finishRun(t, st, reviewing.ReviewRunID, domain.RunSucceeded, "VERDICT: CHANGES rename the test")
	srv.AdvanceGroupRuns(ctx)
	// One round allowed and it still asks for changes: the run stops as
	// unfinished, is not published, and a person is told.
	done, _ := st.GetGroupRun(ctx, gr.ID)
	if done.Status != domain.GroupRunFailed || done.Round != 0 || !strings.Contains(done.Error, "rename the test") || done.PublishJobID != "" {
		t.Fatalf("done = %+v", done)
	}
	items, _, err := st.ListNotifications(ctx, []string{done.WorkspaceID}, "", true, store.Page{Limit: 10}, "group.failed")
	if err != nil || len(items) == 0 || items[0].Type != "group.failed" {
		t.Fatalf("notifications = %+v err=%v", items, err)
	}
}

// A member in a step the flow names still gets the lead's plan, and is told
// a person approved it, so a task asking for a plan first is not planned
// again instead of done.
func TestNamedStepWorksToTheApprovedPlan(t *testing.T) {
	ts, st, srv := newGroupTestServer(t)
	ctx := t.Context()
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"}, [2]string{"codex", "implementer"})
	flow := &domain.GroupFlow{Steps: []domain.GroupStep{
		{ID: "plan", Kind: domain.StepPlan},
		{ID: "confirm", Kind: domain.StepConfirm, When: []string{domain.GroupKindFeature}},
		{ID: "build", Kind: domain.StepWork, AgentID: "codex", Prompt: "Implement the approved request with tests."},
	}}
	if err := st.SetGroupFlow(ctx, group.ID, flow); err != nil {
		t.Fatal(err)
	}
	task := importTask(t, ts.URL, "606")
	gr := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+task.ID+"/group-runs", map[string]any{"groupId": group.ID})
	finishRun(t, st, gr.PlanRunID, domain.RunSucceeded, "Export at GET /books/export.csv, RFC 4180 quoting.\n```json\n"+`{"kind": "feature", "assignments": [{"agentId": "codex", "task": "build export"}]}`+"\n```")
	srv.AdvanceGroupRuns(ctx)
	waiting, _ := st.GetGroupRun(ctx, gr.ID)
	postJSON[domain.DecisionGate](t, ts.URL+"/api/v1/gates/"+waiting.GateID+"/resolve", map[string]any{"resolution": "approved"})
	srv.AdvanceGroupRuns(ctx)
	working, _ := st.GetGroupRun(ctx, gr.ID)
	if len(working.Assignments) != 1 || working.Assignments[0].RunID == "" {
		t.Fatalf("work = %+v", working)
	}
	run, _ := st.GetRun(ctx, working.Assignments[0].RunID)
	if !strings.Contains(run.Prompt, "GET /books/export.csv") || !strings.Contains(run.Prompt, "approved this plan") || strings.Contains(run.Prompt, "```") {
		t.Fatalf("member prompt = %q", run.Prompt)
	}
}

func TestGroupWithAnInvalidFlowDoesNotStart(t *testing.T) {
	ts, st, _ := newGroupTestServer(t)
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"}, [2]string{"codex", "implementer"})
	flow := &domain.GroupFlow{Steps: []domain.GroupStep{
		{ID: "plan", Kind: domain.StepPlan},
		{ID: "confirm", Kind: domain.StepConfirm, When: []string{domain.GroupKindFeature}},
		{ID: "work", Kind: domain.StepWork, AgentID: "gone"},
	}}
	if err := st.SetGroupFlow(t.Context(), group.ID, flow); err != nil {
		t.Fatal(err)
	}
	task := importTask(t, ts.URL, "605")
	body, _ := json.Marshal(map[string]any{"groupId": group.ID})
	resp, err := http.Post(ts.URL+"/api/v1/tasks/"+task.ID+"/group-runs", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	msg, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(string(msg), "not in the group") {
		t.Fatalf("status %d: %s", resp.StatusCode, msg)
	}
}

func TestGroupFlowAPIChecksBeforeSaving(t *testing.T) {
	ts, st, _ := newGroupTestServer(t)
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"}, [2]string{"codex", "implementer"})
	send := func(method string, body any) (int, string) {
		raw, _ := json.Marshal(body)
		req, _ := http.NewRequest(method, ts.URL+"/api/v1/groups/"+group.ID+"/flow", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		out, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(out)
	}

	if code, body := send(http.MethodGet, nil); code != http.StatusOK || !strings.Contains(body, `"custom":false`) || !strings.Contains(body, `"confirm"`) {
		t.Fatalf("default: %d %s", code, body)
	}
	bad := map[string]any{"steps": []map[string]any{{"kind": "plan"}, {"kind": "work"}}}
	if code, body := send(http.MethodPut, bad); code != http.StatusUnprocessableEntity || !strings.Contains(body, "before a person confirms") {
		t.Fatalf("bad flow: %d %s", code, body)
	}
	if g, _ := st.GetGroup(t.Context(), group.ID); g.Flow != nil {
		t.Fatal("an invalid flow was saved")
	}
	good := map[string]any{"steps": []map[string]any{{"kind": "plan"}, {"kind": "confirm", "when": []string{"feature"}}, {"kind": "work"}}}
	if code, body := send(http.MethodPut, good); code != http.StatusOK || !strings.Contains(body, `"custom":true`) || !strings.Contains(body, `"confirm-2"`) {
		t.Fatalf("good flow: %d %s", code, body)
	}
	if code, body := send(http.MethodDelete, nil); code != http.StatusOK || !strings.Contains(body, `"custom":false`) {
		t.Fatalf("reset: %d %s", code, body)
	}
}

func TestCharterDraftsAFlowTheChecksAccept(t *testing.T) {
	ts, st, _ := newGroupTestServer(t)
	ctx := t.Context()
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"}, [2]string{"codex", "implementer"}, [2]string{"gemini", "reviewer"})
	url := ts.URL + "/api/v1/groups/" + group.ID + "/flow/draft"
	if draft := postJSON[flowDraft](t, url, map[string]any{}); draft.RunID == "" {
		t.Fatalf("draft = %+v", draft)
	} else if run, _ := st.GetRun(ctx, draft.RunID); run.AgentID != "claude" {
		t.Fatalf("without an assistant the lead drafts, not %s", run.AgentID)
	}

	status, assistant := doAs[assistantResponse](t, http.MethodPut, ts.URL+"/api/v1/assistant", "", map[string]any{"backend": "claude"})
	if status != http.StatusCreated || assistant.Agent == nil {
		t.Fatalf("assistant: %d %+v", status, assistant)
	}
	draft := postJSON[flowDraft](t, url, map[string]any{})
	first, _ := st.GetRun(ctx, draft.RunID)
	if first.AgentID != assistant.Agent.ID || first.TaskID != "" || !strings.Contains(first.Prompt, "Ship small, tested changes.") ||
		!strings.Contains(first.Prompt, "id codex, implementer") || !strings.Contains(first.Prompt, `"result":"parts"`) {
		t.Fatalf("draft run = %s task=%q %q", first.AgentID, first.TaskID, first.Prompt)
	}
	poll := func() flowDraft {
		resp, err := http.Get(url)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out flowDraft
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	finishRun(t, st, first.ID, domain.RunSucceeded, "A security pass.\n```json\n"+`{"steps": [{"kind": "agent", "slot": "security"}]}`+"\n```")
	retry := poll()
	if retry.Status != "drafting" || retry.Attempt != 2 || retry.RunID == first.ID {
		t.Fatalf("retry = %+v", retry)
	}
	second, _ := st.GetRun(ctx, retry.RunID)
	if second.AgentID != assistant.Agent.ID || !strings.Contains(second.Prompt, `takes the slot "security"`) {
		t.Fatalf("fix prompt lacks the problems: %q", second.Prompt)
	}

	finishRun(t, st, second.ID, domain.RunSucceeded, "Fixed.\n```json\n"+`{"steps": [{"id": "work", "kind": "agent", "slot": "implementer"}, `+
		`{"id": "review", "kind": "agent", "slot": "reviewer", "access": "read", "result": "verdict", "rounds": 2}, {"kind": "publish"}]}`+"\n```")
	ready := poll()
	if ready.Status != "ready" || len(ready.Errors) != 0 || ready.Spec == nil || len(ready.Spec.Steps) != 3 || ready.Spec.Steps[2].ID != "step-3" || ready.Notes != "Fixed." {
		t.Fatalf("ready = %+v", ready)
	}
	if g, _ := st.GetGroup(ctx, group.ID); g.OwnFlow != nil || g.Flow != nil {
		t.Fatal("a draft was saved without a person")
	}
}

func TestFinishedGroupWorkOpensADraftPullRequest(t *testing.T) {
	ts, st, srv := newGroupTestServer(t)
	ctx := t.Context()
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"}, [2]string{"codex", "implementer"})
	task := importTask(t, ts.URL, "605")
	gr := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+task.ID+"/group-runs", map[string]any{"groupId": group.ID, "repo": "acme/api"})
	if _, ok, err := st.AssignRun(ctx, gr.PlanRunID, "mac", time.Now().Add(time.Minute)); err != nil || !ok {
		t.Fatalf("assign: ok=%v err=%v", ok, err)
	}
	if err := st.MarkWorktreeReady(ctx, gr.PlanRunID, "/runs/plan/workspace", "tandemesh/plan"); err != nil {
		t.Fatal(err)
	}
	// The plan run was leased to the machine, so it finishes from there.
	if _, err := st.AppendEvent(ctx, gr.PlanRunID, "agent.message.complete", map[string]any{"role": "assistant", "text": "```json\n" + `{"kind": "bug", "assignments": [{"agentId": "claude", "task": "fix the cache"}]}` + "\n```"}); err != nil {
		t.Fatal(err)
	}
	if ok, err := st.UpdateStatus(ctx, gr.PlanRunID, domain.RunLeased, domain.RunSucceeded, "", ""); err != nil || !ok {
		t.Fatalf("finish plan: ok=%v err=%v", ok, err)
	}
	srv.AdvanceGroupRuns(ctx)
	working, _ := st.GetGroupRun(ctx, gr.ID)
	member, _ := st.GetRun(ctx, working.Assignments[0].RunID)
	if !strings.Contains(member.Prompt, "Leave committing, pushing and the pull request to Tandemesh") {
		t.Fatalf("member prompt lets it publish: %q", member.Prompt)
	}
	// Narration before the report stays out of the pull request.
	if _, err := st.AppendEvent(ctx, member.ID, "agent.message.complete", map[string]any{"role": "assistant", "text": "我先看看缓存代码。"}); err != nil {
		t.Fatal(err)
	}
	finishRun(t, st, member.ID, domain.RunSucceeded, "根因：缓存键缺少租户。已修复并补测试。")
	srv.AdvanceGroupRuns(ctx)

	done, _ := st.GetGroupRun(ctx, gr.ID)
	if done.Status != domain.GroupRunSucceeded || done.PublishJobID == "" {
		t.Fatalf("finished run = %+v", done)
	}
	job, _ := st.GetGitJob(ctx, done.PublishJobID)
	if job.Action != "publish" || job.MachineID != "mac" || job.Path != "/runs/plan/workspace" || !strings.HasPrefix(job.Message, task.Title+"\n\n根因：缓存键缺少租户。") || strings.Contains(job.Message, "我先看看") {
		t.Fatalf("publish job = %+v", job)
	}
	srv.AdvanceGroupRuns(ctx)
	if again, _ := st.GetGroupRun(ctx, gr.ID); again.PublishJobID != job.ID {
		t.Fatalf("published twice: %q then %q", job.ID, again.PublishJobID)
	}

	// What the result handler does once agentd reports the job.
	srv.groupPublished(ctx, job, "succeeded", `{"url":"https://github.com/acme/api/pull/9"}`, "")
	published, _ := st.GetGroupRun(ctx, gr.ID)
	if published.PullRequest != "https://github.com/acme/api/pull/9" {
		t.Fatalf("pull request = %+v", published)
	}
	notes, _ := st.ListTaskNotes(ctx, task.ID)
	told := false
	for _, n := range notes {
		told = told || strings.Contains(n.Body, "https://github.com/acme/api/pull/9")
	}
	if !told {
		t.Fatalf("no note names the pull request: %+v", notes)
	}
}

func TestEmptyPublishSaysNothingChanged(t *testing.T) {
	ts, st, srv := newGroupTestServer(t)
	ctx := t.Context()
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"}, [2]string{"codex", "implementer"})
	task := importTask(t, ts.URL, "607")
	gr := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+task.ID+"/group-runs", map[string]any{"groupId": group.ID, "repo": "acme/api"})
	if _, ok, err := st.AssignRun(ctx, gr.PlanRunID, "mac", time.Now().Add(time.Minute)); err != nil || !ok {
		t.Fatalf("assign: ok=%v err=%v", ok, err)
	}
	if err := st.MarkWorktreeReady(ctx, gr.PlanRunID, "/runs/plan/workspace", "tandemesh/plan"); err != nil {
		t.Fatal(err)
	}
	wt, err := st.GetWorktreeByRun(ctx, gr.PlanRunID)
	if err != nil || wt == nil {
		t.Fatalf("worktree = %+v err=%v", wt, err)
	}
	job := &domain.GitJob{ID: "git_empty", WorktreeID: wt.ID, Action: "publish"}
	stored, _ := st.GetGroupRun(ctx, gr.ID)
	stored.PublishJobID = job.ID
	if err := st.UpdateGroupRun(ctx, stored); err != nil {
		t.Fatal(err)
	}
	srv.groupPublished(ctx, job, "failed", "", "gh pr create: exit status 1: pull request create failed: GraphQL: No commits between main and tandemesh/plan (createPullRequest)")
	done, _ := st.GetGroupRun(ctx, gr.ID)
	if !strings.Contains(done.PublishError, "changed no code") {
		t.Fatalf("publish error = %q", done.PublishError)
	}
}

func TestInvestigationPublishesNothing(t *testing.T) {
	ts, st, srv := newGroupTestServer(t)
	ctx := t.Context()
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"}, [2]string{"codex", "implementer"})
	task := importTask(t, ts.URL, "606")
	gr := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+task.ID+"/group-runs", map[string]any{"groupId": group.ID, "repo": "acme/api"})
	finishRun(t, st, gr.PlanRunID, domain.RunSucceeded, "The cache is fine.\n```json\n"+`{"kind": "investigate", "assignments": []}`+"\n```")
	srv.AdvanceGroupRuns(ctx)
	done, _ := st.GetGroupRun(ctx, gr.ID)
	if done.Status != domain.GroupRunSucceeded || done.PublishJobID != "" || done.PublishError != "" {
		t.Fatalf("investigation = %+v", done)
	}
}

func TestNeedsYouPointsAtTheTask(t *testing.T) {
	ts, st, srv := newGroupTestServer(t)
	ctx := t.Context()
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"}, [2]string{"codex", "implementer"})
	attention := func() []*domain.AttentionItem {
		t.Helper()
		items, err := st.ListAttention(ctx, []string{"ws_default"})
		if err != nil {
			t.Fatal(err)
		}
		return items
	}

	feature := importTask(t, ts.URL, "611")
	gr := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+feature.ID+"/group-runs", map[string]any{"groupId": group.ID, "repo": "acme/api"})
	finishRun(t, st, gr.PlanRunID, domain.RunSucceeded, "```json\n"+`{"kind": "feature", "assignments": [{"agentId": "codex", "task": "build export"}]}`+"\n```")
	srv.AdvanceGroupRuns(ctx)
	if items := attention(); len(items) != 1 || items[0].Reason != domain.AttentionConfirm || items[0].TaskID != feature.ID {
		t.Fatalf("plan to confirm = %+v", items)
	}
	waiting, _ := st.GetGroupRun(ctx, gr.ID)
	postJSON[domain.DecisionGate](t, ts.URL+"/api/v1/gates/"+waiting.GateID+"/resolve", map[string]any{"resolution": "approved"})
	if items := attention(); len(items) != 0 {
		t.Fatalf("approved plan still listed: %+v", items)
	}

	// A member's failed run stops the group: one item on the task, none on
	// the run, and a new start clears it.
	bug := importTask(t, ts.URL, "612")
	gr2 := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+bug.ID+"/group-runs", map[string]any{"groupId": group.ID, "repo": "acme/api"})
	finishRun(t, st, gr2.PlanRunID, domain.RunSucceeded, "```json\n"+`{"kind": "bug", "assignments": [{"agentId": "codex", "task": "fix it"}]}`+"\n```")
	srv.AdvanceGroupRuns(ctx)
	working, _ := st.GetGroupRun(ctx, gr2.ID)
	member, _ := st.GetRun(ctx, working.Assignments[0].RunID)
	srv.runFinished(ctx, member, domain.RunFailed, "boom")
	finishRun(t, st, member.ID, domain.RunFailed, "boom")
	srv.AdvanceGroupRuns(ctx)
	var onTask []*domain.AttentionItem
	for _, item := range attention() {
		if item.RunID == member.ID {
			t.Fatalf("member run listed on its own: %+v", item)
		}
		if item.TaskID == bug.ID && item.Reason == domain.AttentionFailed {
			onTask = append(onTask, item)
		}
	}
	if len(onTask) != 1 {
		t.Fatalf("group failure items = %+v", onTask)
	}
	postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+bug.ID+"/group-runs", map[string]any{"groupId": group.ID, "repo": "acme/api"})
	for _, item := range attention() {
		if item.TaskID == bug.ID {
			t.Fatalf("restarted group still listed: %+v", item)
		}
	}
}

func TestDiscussThePlanWithTheLead(t *testing.T) {
	ts, st, srv := newGroupTestServer(t)
	ctx := t.Context()
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"}, [2]string{"codex", "implementer"})
	task := importTask(t, ts.URL, "605")
	gr := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+task.ID+"/group-runs", map[string]any{"groupId": group.ID, "repo": "acme/api"})
	finishRun(t, st, gr.PlanRunID, domain.RunSucceeded, "Add export as CSV.\n```json\n"+`{"kind": "feature", "assignments": [{"agentId": "codex", "task": "build export"}]}`+"\n```")
	srv.AdvanceGroupRuns(ctx)

	sess := postJSON[domain.AgentSession](t, ts.URL+"/api/v1/group-runs/"+gr.ID+"/discuss", map[string]any{})
	if sess.AgentID != "claude" || sess.TaskID != task.ID || sess.Repo != "acme/api" {
		t.Fatalf("session = %+v", sess)
	}
	stored, _ := st.GetAgentSession(ctx, sess.ID)
	if !strings.Contains(stored.Context, "Add export as CSV.") || !strings.Contains(stored.Context, "Do not change files") {
		t.Fatalf("seed = %q", stored.Context)
	}
	again := postJSON[domain.AgentSession](t, ts.URL+"/api/v1/group-runs/"+gr.ID+"/discuss", map[string]any{})
	if again.ID != sess.ID {
		t.Fatalf("asked again opened %s, want %s", again.ID, sess.ID)
	}
	if waiting, _ := st.GetGroupRun(ctx, gr.ID); waiting.Phase != domain.GroupPhaseConfirm {
		t.Fatalf("discussing moved the run on: %+v", waiting)
	}
}

// The chat with the lead opens while the group works, tells the lead the
// run so far, and each later message says only what changed since.
func TestChatWithTheLeadFollowsTheRun(t *testing.T) {
	ts, st, srv := newGroupTestServer(t)
	ctx := t.Context()
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"}, [2]string{"codex", "implementer"})
	task := importTask(t, ts.URL, "606")
	gr := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+task.ID+"/group-runs", map[string]any{"groupId": group.ID, "repo": "acme/api"})
	finishRun(t, st, gr.PlanRunID, domain.RunSucceeded, "Key the cache by tenant.\n```json\n"+`{"kind": "bug", "assignments": [{"agentId": "codex", "task": "fix the cache key"}]}`+"\n```")
	srv.AdvanceGroupRuns(ctx)
	working, _ := st.GetGroupRun(ctx, gr.ID)
	if working.Status != domain.GroupRunRunning || len(working.Assignments) != 1 {
		t.Fatalf("group run = %+v", working)
	}

	sess := postJSON[domain.AgentSession](t, ts.URL+"/api/v1/group-runs/"+gr.ID+"/discuss", map[string]any{})
	if sess.AgentID != "claude" || sess.GroupRunID != gr.ID {
		t.Fatalf("session = %+v", sess)
	}
	stored, _ := st.GetAgentSession(ctx, sess.ID)
	for _, want := range []string{"The group run so far", "status: running", "Key the cache by tenant.", "Do not change files"} {
		if !strings.Contains(stored.Context, want) {
			t.Fatalf("seed lacks %q: %q", want, stored.Context)
		}
	}
	if reused, _ := st.FindReusableAgentSession(ctx, "ws_default", task.ID, "claude"); reused != nil && reused.ID == sess.ID {
		t.Fatalf("lead chat reused for the lead's task runs: %+v", reused)
	}

	send := func(prompt string) string {
		t.Helper()
		run := postJSON[domain.Run](t, ts.URL+"/api/v1/sessions/"+sess.ID+"/runs", map[string]any{"prompt": prompt})
		got, _ := st.GetRun(ctx, run.ID)
		return got.Prompt
	}
	if first := send("Why tenant?"); strings.Contains(first, "Since then, in the group run") {
		t.Fatalf("first message carries an update: %q", first)
	}
	time.Sleep(5 * time.Millisecond)
	finishRun(t, st, working.Assignments[0].RunID, domain.RunSucceeded, "Patched the key and added a test.")
	second := send("Is it done?")
	if !strings.Contains(second, "Since then, in the group run") || !strings.Contains(second, "Patched the key and added a test.") ||
		!strings.HasSuffix(second, "Is it done?") {
		t.Fatalf("second message = %q", second)
	}
	if strings.Contains(second, "Key the cache by tenant.") {
		t.Fatalf("update repeats the plan: %q", second)
	}
	if third := send("Thanks."); strings.Contains(third, "Since then, in the group run") {
		t.Fatalf("nothing changed but the message carries an update: %q", third)
	}
}

// Work that ends after the chat opens but before its first message is not
// in the seed, so the first message brings it.
func TestLeadChatSeesWorkDoneBeforeItsFirstMessage(t *testing.T) {
	ts, st, srv := newGroupTestServer(t)
	ctx := t.Context()
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"}, [2]string{"codex", "implementer"})
	task := importTask(t, ts.URL, "607")
	gr := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+task.ID+"/group-runs", map[string]any{"groupId": group.ID, "repo": "acme/api"})
	finishRun(t, st, gr.PlanRunID, domain.RunSucceeded, "Trim the input.\n```json\n"+`{"kind": "bug", "assignments": [{"agentId": "codex", "task": "trim"}]}`+"\n```")
	srv.AdvanceGroupRuns(ctx)
	working, _ := st.GetGroupRun(ctx, gr.ID)

	sess := postJSON[domain.AgentSession](t, ts.URL+"/api/v1/group-runs/"+gr.ID+"/discuss", map[string]any{})
	time.Sleep(5 * time.Millisecond)
	finishRun(t, st, working.Assignments[0].RunID, domain.RunSucceeded, "Trimmed both ends.")
	run := postJSON[domain.Run](t, ts.URL+"/api/v1/sessions/"+sess.ID+"/runs", map[string]any{"prompt": "How is it going?"})
	got, _ := st.GetRun(ctx, run.ID)
	if !strings.Contains(got.Prompt, "The group run so far") || !strings.Contains(got.Prompt, "Trimmed both ends.") ||
		!strings.HasSuffix(got.Prompt, "How is it going?") {
		t.Fatalf("first message = %q", got.Prompt)
	}
}

func TestReportOfKeepsOnlyTheReport(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"我先看代码。\n改完了。\nREPORT: 修复缓存键。\n- 补了测试\nMEMORY: 缓存键要带租户", "修复缓存键。\n- 补了测试"},
		{"**REPORT:**\n导出 CSV。", "导出 CSV。"},
		{"只有一段说明。", "只有一段说明。"},
		{"尚未得到测试结果。REPORT: 根因是检查与扣减分开加锁。", "根因是检查与扣减分开加锁。"},
	} {
		if got := reportOf(c.in); got != c.want {
			t.Errorf("reportOf(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// A finished group comments its result on the issue once, only through a
// writable binding that has not opted out.
func TestGroupResultIsCommentedOnce(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "comment.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	reg := integration.NewRegistry()
	if err := reg.Register(&integration.Integration{Manifest: integration.Manifest{ID: "github", Kind: integration.KindTask}, Work: &labelRecorder{}}); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	_ = st.UpsertConnection(ctx, &domain.Connection{ID: "conn_gh", Provider: "github", Enabled: true})
	binding := &domain.ResourceBinding{ID: "bind_api", WorkspaceID: "ws_default", ConnectionID: "conn_gh", Provider: "github", ExternalID: "acme/api", Enabled: true, Direction: "read"}
	if err := st.UpsertBinding(ctx, binding); err != nil {
		t.Fatal(err)
	}
	task, err := st.EnsureTaskIn(ctx, "ws_default", domain.WorkRef{Provider: "github", Instance: "acme/api", Type: "issue", ID: "7"}, domain.Snapshot{Title: "oversold"})
	if err != nil {
		t.Fatal(err)
	}
	srv := New(config.Config{}, st, nil, hub.New(), reg, testVault(t, st), slog.New(slog.NewTextHandler(io.Discard, nil)))
	queued := func() []*domain.Writeback {
		items, err := st.DueWritebacks(ctx, time.Now().Add(time.Minute), 10)
		if err != nil {
			t.Fatal(err)
		}
		return items
	}

	gr := &domain.GroupRun{ID: "grun_1", TaskID: task.ID, PlanRunID: "run_plan"}
	srv.commentGroupResult(ctx, gr, "The check and the decrement are not atomic.")
	if got := queued(); len(got) != 0 {
		t.Fatalf("read-only binding queued %+v", got)
	}

	binding.Direction = "read_write"
	if err := st.UpsertBinding(ctx, binding); err != nil {
		t.Fatal(err)
	}
	srv.commentGroupResult(ctx, gr, "The check and the decrement are not atomic.")
	srv.commentGroupResult(ctx, gr, "The check and the decrement are not atomic.")
	got := queued()
	if len(got) != 1 || got[0].Action != "comment" || got[0].Work.ID != "7" || !strings.Contains(got[0].Markdown, "not atomic") {
		t.Fatalf("queued = %+v", got)
	}

	binding.Settings = map[string]string{"groupComment": "false"}
	if err := st.UpsertBinding(ctx, binding); err != nil {
		t.Fatal(err)
	}
	srv.commentGroupResult(ctx, &domain.GroupRun{ID: "grun_2", TaskID: task.ID, PlanRunID: "run_plan2"}, "Again.")
	if got := queued(); len(got) != 1 {
		t.Fatalf("opted-out binding queued %d", len(got))
	}
}

// A member on another machine continues from the branch: the machine with
// the group's worktree pushes it first, and the member's worktree becomes
// the group's.
func TestMemberOnAnotherMachineContinuesFromTheBranch(t *testing.T) {
	ts, st, srv := newGroupTestServer(t)
	ctx := t.Context()
	for id, machine := range map[string]string{"claude": "mac", "codex": "pc"} {
		if err := st.UpsertAgent(ctx, &domain.Agent{ID: id, WorkspaceID: "ws_default", Name: id, Backend: id, MachineID: machine}); err != nil {
			t.Fatal(err)
		}
	}
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"}, [2]string{"codex", "implementer"})
	task := importTask(t, ts.URL, "606")
	gr := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+task.ID+"/group-runs", map[string]any{"groupId": group.ID, "repo": "acme/api"})
	if _, ok, err := st.AssignRun(ctx, gr.PlanRunID, "mac", time.Now().Add(time.Minute)); err != nil || !ok {
		t.Fatalf("assign plan: ok=%v err=%v", ok, err)
	}
	if err := st.MarkWorktreeReady(ctx, gr.PlanRunID, "/mac/plan/workspace", "tandemesh/plan"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AppendEvent(ctx, gr.PlanRunID, "agent.message.complete", map[string]any{"role": "assistant", "text": "```json\n" + `{"kind": "bug", "assignments": [{"agentId": "codex", "task": "fix it"}]}` + "\n```"}); err != nil {
		t.Fatal(err)
	}
	if ok, err := st.UpdateStatus(ctx, gr.PlanRunID, domain.RunLeased, domain.RunSucceeded, "", ""); err != nil || !ok {
		t.Fatalf("finish plan: ok=%v err=%v", ok, err)
	}
	srv.AdvanceGroupRuns(ctx)

	waiting, _ := st.GetGroupRun(ctx, gr.ID)
	if waiting.HandoffJobID == "" || len(waiting.Assignments) != 1 || waiting.Assignments[0].RunID != "" {
		t.Fatalf("member started before the hand-over: %+v", waiting)
	}
	job, _ := st.GetGitJob(ctx, waiting.HandoffJobID)
	if job == nil || job.Action != handoffAction || job.MachineID != "mac" || job.Path != "/mac/plan/workspace" ||
		job.Message != "fix checkout\n\nclaude's part, continued by the next member on another machine." {
		t.Fatalf("hand-over job = %+v", job)
	}
	srv.AdvanceGroupRuns(ctx)
	if still, _ := st.GetGroupRun(ctx, gr.ID); still.Assignments[0].RunID != "" {
		t.Fatal("member started while the push was pending")
	}

	if err := st.FinishGitJob(ctx, job.ID, "succeeded", "{}", ""); err != nil {
		t.Fatal(err)
	}
	srv.AdvanceGroupRuns(ctx)
	moved, _ := st.GetGroupRun(ctx, gr.ID)
	member, _ := st.GetRun(ctx, moved.Assignments[0].RunID)
	if member == nil || member.Base != "origin/tandemesh/plan" || member.Branch != "tandemesh/plan" {
		t.Fatalf("member run = %+v", member)
	}
	if moved.WorktreeRunID != member.ID || moved.HandoffJobID != "" {
		t.Fatalf("the group's worktree did not move: %+v", moved)
	}
}

// A push that fails stops the group with the reason.
func TestFailedHandOverStopsTheGroup(t *testing.T) {
	ts, st, srv := newGroupTestServer(t)
	ctx := t.Context()
	for id, machine := range map[string]string{"claude": "mac", "codex": "pc"} {
		if err := st.UpsertAgent(ctx, &domain.Agent{ID: id, WorkspaceID: "ws_default", Name: id, Backend: id, MachineID: machine}); err != nil {
			t.Fatal(err)
		}
	}
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"}, [2]string{"codex", "implementer"})
	task := importTask(t, ts.URL, "607")
	gr := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+task.ID+"/group-runs", map[string]any{"groupId": group.ID, "repo": "acme/api"})
	if _, ok, err := st.AssignRun(ctx, gr.PlanRunID, "mac", time.Now().Add(time.Minute)); err != nil || !ok {
		t.Fatalf("assign plan: ok=%v err=%v", ok, err)
	}
	if err := st.MarkWorktreeReady(ctx, gr.PlanRunID, "/mac/plan/workspace", "tandemesh/plan"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AppendEvent(ctx, gr.PlanRunID, "agent.message.complete", map[string]any{"role": "assistant", "text": "```json\n" + `{"kind": "bug", "assignments": [{"agentId": "codex", "task": "fix it"}]}` + "\n```"}); err != nil {
		t.Fatal(err)
	}
	if ok, err := st.UpdateStatus(ctx, gr.PlanRunID, domain.RunLeased, domain.RunSucceeded, "", ""); err != nil || !ok {
		t.Fatalf("finish plan: ok=%v err=%v", ok, err)
	}
	srv.AdvanceGroupRuns(ctx)
	waiting, _ := st.GetGroupRun(ctx, gr.ID)
	if err := st.FinishGitJob(ctx, waiting.HandoffJobID, "failed", "", "permission denied"); err != nil {
		t.Fatal(err)
	}
	srv.AdvanceGroupRuns(ctx)
	failed, _ := st.GetGroupRun(ctx, gr.ID)
	if failed.Status != domain.GroupRunFailed || !strings.Contains(failed.Error, "permission denied") {
		t.Fatalf("group = %+v", failed)
	}
}

// plannedOnMachines runs a group whose lead plans on machine "mac" and
// assigns parts, with each agent placed on the machine given ("" for an
// agent that may run anywhere).
func plannedOnMachines(t *testing.T, machines map[string]string, members [][2]string, assignments string) (*store.Store, *Server, domain.GroupRun) {
	t.Helper()
	ts, st, srv := newGroupTestServer(t)
	ctx := t.Context()
	for id, machine := range machines {
		if err := st.UpsertAgent(ctx, &domain.Agent{ID: id, WorkspaceID: "ws_default", Name: id, Backend: id, MachineID: machine}); err != nil {
			t.Fatal(err)
		}
	}
	group := groupWithMembers(t, ts.URL, members...)
	task := importTask(t, ts.URL, "608")
	gr := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+task.ID+"/group-runs", map[string]any{"groupId": group.ID, "repo": "acme/api"})
	runOn(t, st, gr.PlanRunID, "mac", "/mac/plan/workspace", "tandemesh/plan")
	finishLeased(t, st, gr.PlanRunID, "```json\n"+`{"kind": "bug", "assignments": `+assignments+`}`+"\n```")
	srv.AdvanceGroupRuns(ctx)
	return st, srv, gr
}

// runOn leases a run to machine and records its worktree there.
func runOn(t *testing.T, st *store.Store, runID, machine, path, branch string) {
	t.Helper()
	if _, ok, err := st.AssignRun(t.Context(), runID, machine, time.Now().Add(time.Minute)); err != nil || !ok {
		t.Fatalf("assign %s: ok=%v err=%v", runID, ok, err)
	}
	if err := st.MarkWorktreeReady(t.Context(), runID, path, branch); err != nil {
		t.Fatal(err)
	}
}

func finishLeased(t *testing.T, st *store.Store, runID, reply string) {
	t.Helper()
	if _, err := st.AppendEvent(t.Context(), runID, "agent.message.complete", map[string]any{"role": "assistant", "text": reply}); err != nil {
		t.Fatal(err)
	}
	if ok, err := st.UpdateStatus(t.Context(), runID, domain.RunLeased, domain.RunSucceeded, "", ""); err != nil || !ok {
		t.Fatalf("finish %s: ok=%v err=%v", runID, ok, err)
	}
}

// Parts of one step that span machines go one after another: the second
// starts from what the first pushed, not beside it from older work.
func TestPartsAcrossMachinesRunOneAfterAnother(t *testing.T) {
	st, srv, gr := plannedOnMachines(t,
		map[string]string{"claude": "mac", "codex": "pc", "gemini": "mac"},
		[][2]string{{"claude", "lead"}, {"codex", "implementer"}, {"gemini", "implementer"}},
		`[{"agentId": "codex", "task": "fix the API"}, {"agentId": "gemini", "task": "fix the UI"}]`)
	ctx := t.Context()

	first, _ := st.GetGroupRun(ctx, gr.ID)
	if err := st.FinishGitJob(ctx, first.HandoffJobID, "succeeded", "{}", ""); err != nil {
		t.Fatal(err)
	}
	srv.AdvanceGroupRuns(ctx)
	started, _ := st.GetGroupRun(ctx, gr.ID)
	if started.Assignments[0].RunID == "" || started.Assignments[1].RunID != "" {
		t.Fatalf("parts across machines did not wait for each other: %+v", started.Assignments)
	}

	runOn(t, st, started.Assignments[0].RunID, "pc", "/pc/api/workspace", "tandemesh/plan")
	finishLeased(t, st, started.Assignments[0].RunID, "API fixed.")
	srv.AdvanceGroupRuns(ctx)
	back, _ := st.GetGroupRun(ctx, gr.ID)
	job, _ := st.GetGitJob(ctx, back.HandoffJobID)
	if back.Assignments[1].RunID != "" || job == nil || job.MachineID != "pc" || job.Path != "/pc/api/workspace" {
		t.Fatalf("the second part did not wait for the first part's push: %+v job=%+v", back.Assignments, job)
	}
	if err := st.FinishGitJob(ctx, job.ID, "succeeded", "{}", ""); err != nil {
		t.Fatal(err)
	}
	srv.AdvanceGroupRuns(ctx)
	done, _ := st.GetGroupRun(ctx, gr.ID)
	second, _ := st.GetRun(ctx, done.Assignments[1].RunID)
	if second == nil || second.Base != "origin/tandemesh/plan" || done.WorktreeRunID != second.ID {
		t.Fatalf("second part = %+v, group worktree %s", second, done.WorktreeRunID)
	}
}

// Parts on the group's own machine still run side by side.
func TestPartsOnOneMachineRunSideBySide(t *testing.T) {
	st, _, gr := plannedOnMachines(t,
		map[string]string{"claude": "mac", "codex": "mac", "gemini": "mac"},
		[][2]string{{"claude", "lead"}, {"codex", "implementer"}, {"gemini", "implementer"}},
		`[{"agentId": "codex", "task": "fix the API"}, {"agentId": "gemini", "task": "fix the UI"}]`)
	got, _ := st.GetGroupRun(t.Context(), gr.ID)
	if got.HandoffJobID != "" || got.Assignments[0].RunID == "" || got.Assignments[1].RunID == "" {
		t.Fatalf("parts on one machine did not start together: %+v", got)
	}
}

// A member whose agent may run anywhere works where the group's work is,
// with nothing to hand over.
func TestUnplacedMemberIsPinnedToTheGroupsMachine(t *testing.T) {
	st, _, gr := plannedOnMachines(t,
		map[string]string{"claude": "mac", "codex": ""},
		[][2]string{{"claude", "lead"}, {"codex", "implementer"}},
		`[{"agentId": "codex", "task": "fix it"}]`)
	ctx := t.Context()
	got, _ := st.GetGroupRun(ctx, gr.ID)
	if got.HandoffJobID != "" || got.Assignments[0].RunID == "" {
		t.Fatalf("an unplaced member waited for a hand-over: %+v", got)
	}
	run, _ := st.GetRun(ctx, got.Assignments[0].RunID)
	if run.AffinityMachineID != "mac" || run.AffinityUntil != nil || run.Base != "" {
		t.Fatalf("member run = affinity %q until %v base %q", run.AffinityMachineID, run.AffinityUntil, run.Base)
	}
	if got.WorktreeRunID != gr.PlanRunID {
		t.Fatalf("the group's worktree moved to %s", got.WorktreeRunID)
	}
}
