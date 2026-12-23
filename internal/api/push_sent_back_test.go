package api

import (
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/store"
)

// endedRun records a run of the task on machine "mac" that just succeeded.
func endedRun(t *testing.T, st *store.Store, task *domain.Task, id, session, path string, at time.Time) *domain.Run {
	t.Helper()
	ctx := t.Context()
	if err := st.CreateRun(ctx, &domain.Run{
		ID: id, WorkspaceID: task.WorkspaceID, TaskID: task.ID, Repo: "acme/api", AgentID: "codex",
		SessionID: session, Status: domain.RunQueued, Role: domain.RoleImplementer, CreatedAt: at,
	}); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := st.AssignRun(ctx, id, "mac", time.Now().Add(time.Minute)); err != nil || !ok {
		t.Fatalf("assign: ok=%v err=%v", ok, err)
	}
	if err := st.MarkWorktreeReady(ctx, id, path, "tandemesh/first"); err != nil {
		t.Fatal(err)
	}
	run, err := st.GetRun(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	run.Status = domain.RunSucceeded
	return run
}

func published(t *testing.T, st *store.Store, run *domain.Run, unpushed bool) {
	t.Helper()
	if _, err := st.AppendEvent(t.Context(), run.ID, eventWorkspacePublished, map[string]any{
		"branch": "tandemesh/first", "path": "/sessions/a/workspace", "unpushed": unpushed,
	}); err != nil {
		t.Fatal(err)
	}
}

func jobsOf(t *testing.T, st *store.Store) []*domain.GitJob {
	t.Helper()
	jobs, err := st.PendingGitJobs(t.Context(), "mac", 10)
	if err != nil {
		t.Fatal(err)
	}
	return jobs
}

func reasonOf(t *testing.T, st *store.Store, taskID string) string {
	t.Helper()
	items, err := st.ListAttention(t.Context(), []string{"ws_default"})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.TaskID == taskID {
			return item.Reason
		}
	}
	return ""
}

func TestSentBackWorkIsPushedToItsPublishedBranch(t *testing.T) {
	ts, st, srv := newGroupTestServer(t)
	ctx := t.Context()
	task := importTask(t, ts.URL, "701")
	now := time.Now().UTC()

	first := endedRun(t, st, &task, "run_first", "ses_a", "/sessions/a/workspace", now.Add(-time.Minute))
	published(t, st, first, true)
	srv.pushSentBack(ctx, first)
	if jobs := jobsOf(t, st); len(jobs) != 0 {
		t.Fatalf("a first run was pushed: %+v", jobs[0])
	}

	redo := endedRun(t, st, &task, "run_redo", "ses_a", "/sessions/a/workspace", now)
	if redo.Branch != "tandemesh/first" {
		t.Fatalf("run says branch %q", redo.Branch)
	}
	srv.pushSentBack(ctx, redo)
	if jobs := jobsOf(t, st); len(jobs) != 0 {
		t.Fatalf("a branch nobody published was pushed: %+v", jobs[0])
	}
	published(t, st, redo, false)
	srv.pushSentBack(ctx, redo)
	if jobs := jobsOf(t, st); len(jobs) != 0 {
		t.Fatalf("pushed without changes: %+v", jobs[0])
	}
	published(t, st, redo, true)
	srv.pushSentBack(ctx, redo)
	jobs := jobsOf(t, st)
	if len(jobs) != 1 || jobs[0].Action != pushChangesAction || jobs[0].Path != "/sessions/a/workspace" || jobs[0].Branch != "tandemesh/first" || jobs[0].Message == "" {
		t.Fatalf("jobs = %+v", jobs)
	}

	srv.sentBackPushed(ctx, jobs[0], "failed", "", "rejected: fetch first")
	if reasonOf(t, st, task.ID) == "" {
		t.Fatal("a failed push tells nobody")
	}
	srv.sentBackPushed(ctx, jobs[0], "succeeded", `{"url":"https://example.test/pull/1","lastCommit":"abc1234 redo"}`, "")
	if reason := reasonOf(t, st, task.ID); reason != "" {
		t.Fatalf("still in the inbox after the push: %s", reason)
	}
	notes, err := st.ListTaskNotes(ctx, task.ID)
	if err != nil || len(notes) == 0 || !strings.Contains(notes[len(notes)-1].Body, "Pushed abc1234 to https://example.test/pull/1") {
		t.Fatalf("notes = %+v, %v", notes, err)
	}
}

func TestSentBackGroupWorkIsPublishedAgain(t *testing.T) {
	ts, st, srv := newGroupTestServer(t)
	ctx := t.Context()
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"}, [2]string{"codex", "implementer"})
	task := importTask(t, ts.URL, "702")
	gr := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+task.ID+"/group-runs", map[string]any{"groupId": group.ID, "repo": "acme/api"})
	if _, ok, err := st.AssignRun(ctx, gr.PlanRunID, "mac", time.Now().Add(time.Minute)); err != nil || !ok {
		t.Fatalf("assign: ok=%v err=%v", ok, err)
	}
	if err := st.MarkWorktreeReady(ctx, gr.PlanRunID, "/runs/plan/workspace", "tandemesh/plan"); err != nil {
		t.Fatal(err)
	}
	endedRun(t, st, &task, "run_member", "ses_a", "/runs/plan/workspace", time.Now().UTC())
	done, err := st.GetGroupRun(ctx, gr.ID)
	if err != nil {
		t.Fatal(err)
	}
	done.Status, done.PublishJobID, done.PublishError = domain.GroupRunSucceeded, "git_old", "gh pr create: no login"
	if err := st.UpdateGroupRun(ctx, done); err != nil {
		t.Fatal(err)
	}

	srv.pushSentBack(ctx, endedRun(t, st, &task, "run_redo", "ses_a", "/runs/plan/workspace", time.Now().UTC().Add(time.Second)))
	jobs := jobsOf(t, st)
	if len(jobs) != 1 || jobs[0].Action != publishAction || jobs[0].Path != "/runs/plan/workspace" {
		t.Fatalf("jobs = %+v", jobs)
	}
	if again, _ := st.GetGroupRun(ctx, gr.ID); again.PublishError != "" || again.PublishJobID != jobs[0].ID {
		t.Fatalf("group run = %q %q", again.PublishJobID, again.PublishError)
	}

	// A newer group's failure is not undone by this older push.
	newer := &domain.GroupRun{
		ID: "grun_newer", WorkspaceID: task.WorkspaceID, GroupID: group.ID, TaskID: task.ID,
		Status: domain.GroupRunSucceeded, PublishError: "no login", CreatedAt: time.Now().UTC().Add(time.Minute),
	}
	if err := st.CreateGroupRun(ctx, newer); err != nil {
		t.Fatal(err)
	}
	srv.notifyGroupUnpublished(ctx, newer)
	srv.groupPublished(ctx, jobs[0], "succeeded", `{"url":"https://example.test/pull/1"}`, "")
	if reasonOf(t, st, task.ID) == "" {
		t.Fatal("an older group's push hid the newer one's failure")
	}
}
