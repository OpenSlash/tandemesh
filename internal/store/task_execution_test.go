package store

import (
	"context"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestTaskExecution(t *testing.T) {
	ctx := context.Background()
	start := time.Now().UTC().Add(-time.Hour)
	run := func(st *Store, task, id string, status domain.RunStatus, after time.Duration) {
		t.Helper()
		if err := st.CreateRun(ctx, &domain.Run{ID: id, TaskID: task, AgentID: "agt", SessionID: "ses", Status: status,
			Work: domain.WorkRef{Provider: "github", Instance: "a/b", Type: "issue", ID: "1"}, CreatedAt: start.Add(after)}); err != nil {
			t.Fatal(err)
		}
	}
	notify := func(st *Store, kind, link string) {
		t.Helper()
		if _, err := st.OpenNotification(ctx, &domain.Notification{ID: "ntf_" + kind, WorkspaceID: "ws_default", Type: kind, Link: link, DedupeKey: kind + link}); err != nil {
			t.Fatal(err)
		}
	}
	// reported is a run whose agent said what came of it before it ended well.
	reported := func(st *Store, task, id, outcome string) {
		t.Helper()
		run(st, task, id, domain.RunRunning, 0)
		if err := st.SetRunOutcome(ctx, id, outcome, "why"); err != nil {
			t.Fatal(err)
		}
		if _, err := st.UpdateStatus(ctx, id, domain.RunRunning, domain.RunSucceeded, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	groupRun := func(st *Store, task, status string) {
		t.Helper()
		if err := st.CreateGroupRun(ctx, &domain.GroupRun{WorkspaceID: "ws_default", GroupID: "g", TaskID: task, Status: status}); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		name          string
		setup         func(st *Store, task string)
		state, reason string
	}{
		{"untouched", func(*Store, string) {}, "", ""},
		{"queued", func(st *Store, task string) { run(st, task, "r1", domain.RunQueued, 0) }, "queued", ""},
		{"running", func(st *Store, task string) {
			run(st, task, "r1", domain.RunFailed, 0)
			run(st, task, "r2", domain.RunRunning, time.Minute)
		}, "running", ""},
		{"approval", func(st *Store, task string) {
			run(st, task, "r1", domain.RunWaitingApproval, 0)
			if err := st.CreateApproval(ctx, &domain.Approval{ID: "a1", RunID: "r1", Tool: "bash", RequestedAt: start, ExpiresAt: start.Add(2 * time.Hour)}); err != nil {
				t.Fatal(err)
			}
		}, "needs_you", "approval"},
		{"plan to confirm", func(st *Store, task string) {
			run(st, task, "r1", domain.RunSucceeded, 0)
			notify(st, "plan.confirm", "/tasks/"+task)
		}, "needs_you", "confirm"},
		{"group between members", func(st *Store, task string) {
			run(st, task, "r1", domain.RunSucceeded, 0)
			groupRun(st, task, domain.GroupRunRunning)
		}, "running", ""},
		{"failure not seen", func(st *Store, task string) {
			run(st, task, "r1", domain.RunFailed, 0)
			notify(st, "run.failed", "/runs/r1")
		}, "needs_you", "failed"},
		{"failure seen", func(st *Store, task string) { run(st, task, "r1", domain.RunFailed, 0) }, "failed", ""},
		{"recovered", func(st *Store, task string) {
			run(st, task, "r1", domain.RunFailed, 0)
			run(st, task, "r2", domain.RunSucceeded, time.Minute)
		}, "to_review", ""},
		{"succeeded", func(st *Store, task string) { run(st, task, "r1", domain.RunSucceeded, 0) }, "to_review", ""},
		{"reported done", func(st *Store, task string) { reported(st, task, "r1", domain.RunOutcomeDone) }, "to_review", ""},
		{"skipped", func(st *Store, task string) { reported(st, task, "r1", domain.RunOutcomeSkipped) }, "skipped", ""},
		{"handed back", func(st *Store, task string) { reported(st, task, "r1", domain.RunOutcomeHandedBack) }, "needs_you", "handed_back"},
		{"skipped then closed", func(st *Store, task string) {
			reported(st, task, "r1", domain.RunOutcomeSkipped)
			if err := st.SetTaskStatus(ctx, task, domain.TaskDone); err != nil {
				t.Fatal(err)
			}
		}, "", ""},
		{"cancelled", func(st *Store, task string) {
			run(st, task, "r1", domain.RunSucceeded, 0)
			run(st, task, "r2", domain.RunCancelled, time.Minute)
		}, "", ""},
		{"running again", func(st *Store, task string) {
			run(st, task, "r1", domain.RunSucceeded, 0)
			run(st, task, "r2", domain.RunRunning, time.Minute)
		}, "running", ""},
		{"succeeded and closed", func(st *Store, task string) {
			run(st, task, "r1", domain.RunSucceeded, 0)
			if err := st.SetTaskStatus(ctx, task, domain.TaskDone); err != nil {
				t.Fatal(err)
			}
		}, "", ""},
		{"group finished", func(st *Store, task string) {
			run(st, task, "r1", domain.RunSucceeded, 0)
			groupRun(st, task, domain.GroupRunSucceeded)
		}, "to_review", ""},
		{"group finished but not published", func(st *Store, task string) {
			run(st, task, "r1", domain.RunSucceeded, 0)
			groupRun(st, task, domain.GroupRunSucceeded)
			notify(st, "group.unpublished", "/tasks/"+task)
		}, "needs_you", "unpublished"},
		{"group stopped after a member succeeded", func(st *Store, task string) {
			run(st, task, "r1", domain.RunSucceeded, 0)
			groupRun(st, task, domain.GroupRunFailed)
		}, "", ""},
		{"run again after a group stopped", func(st *Store, task string) {
			groupRun(st, task, domain.GroupRunFailed)
			run(st, task, "r1", domain.RunSucceeded, 2*time.Hour)
		}, "to_review", ""},
		{"failed but closed", func(st *Store, task string) {
			run(st, task, "r1", domain.RunFailed, 0)
			if err := st.SetTaskStatus(ctx, task, domain.TaskDone); err != nil {
				t.Fatal(err)
			}
		}, "", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			st := testStore(t)
			task, err := st.EnsureTask(ctx, domain.WorkRef{Provider: "github", Instance: "a/b", Type: "issue", ID: "1"}, domain.Snapshot{Title: "x"})
			if err != nil {
				t.Fatal(err)
			}
			tc.setup(st, task.ID)
			got, err := st.GetTask(ctx, task.ID)
			if err != nil {
				t.Fatal(err)
			}
			e := got.Execution
			if e == nil {
				e = &domain.TaskExecution{}
			}
			if e.State != tc.state || e.Reason != tc.reason {
				t.Fatalf("execution = %+v", e)
			}
			for _, state := range []string{"needs_you", "running", "queued", "failed", "to_review", "skipped"} {
				listed, err := st.ListTasks(ctx, TaskFilter{Execution: state})
				if err != nil {
					t.Fatal(err)
				}
				if (len(listed) == 1) != (state == tc.state) {
					t.Fatalf("filter %s lists %d", state, len(listed))
				}
			}
		})
	}
}

func TestTaskExecutionSaysWhere(t *testing.T) {
	st, ctx := testStore(t), context.Background()
	work := domain.WorkRef{Provider: "github", Instance: "a/b", Type: "issue", ID: "1"}
	task, err := st.EnsureTask(ctx, work, domain.Snapshot{Title: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertMachine(ctx, &domain.Machine{ID: "m1", Name: "MacBook Air"}); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateRun(ctx, &domain.Run{ID: "r1", TaskID: task.ID, AgentID: "agt", SessionID: "ses", Work: work, Status: domain.RunRunning, CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.ExecContext(ctx, `UPDATE runs SET machine_id = 'm1' WHERE id = 'r1'`); err != nil {
		t.Fatal(err)
	}
	tasks, err := st.ListTasks(ctx, TaskFilter{})
	if err != nil || len(tasks) != 1 || tasks[0].Execution == nil {
		t.Fatalf("tasks %v, %v", tasks, err)
	}
	e := tasks[0].Execution
	if e.RunID != "r1" || e.AgentID != "agt" || e.SessionID != "ses" || e.MachineName != "MacBook Air" || e.Since.IsZero() {
		t.Fatalf("execution = %+v", e)
	}
}

func TestLeadChatIsNotWorkOnTheTask(t *testing.T) {
	st, ctx := testStore(t), context.Background()
	work := domain.WorkRef{Provider: "github", Instance: "a/b", Type: "issue", ID: "1"}
	task, err := st.EnsureTask(ctx, work, domain.Snapshot{Title: "x"})
	if err != nil {
		t.Fatal(err)
	}
	chat, err := st.CreateAgentSession(ctx, &domain.AgentSession{WorkspaceID: "ws_default", TaskID: task.ID, AgentID: "lead", GroupRunID: "grun_1"})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now().UTC()
	for _, r := range []*domain.Run{
		{ID: "work", TaskID: task.ID, AgentID: "member", Work: work, Status: domain.RunSucceeded, CreatedAt: start},
		{ID: "asked", TaskID: task.ID, AgentID: "lead", SessionID: chat.ID, Role: "chat", Work: work, Status: domain.RunFailed, CreatedAt: start.Add(time.Second)},
		{ID: "asking", TaskID: task.ID, AgentID: "lead", SessionID: chat.ID, Role: "chat", Work: work, Status: domain.RunRunning, CreatedAt: start.Add(2 * time.Second)},
	} {
		if err := st.CreateRun(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	// What the lead asks or waits on in the chat waits in the chat, not on the task.
	if _, err := st.CreateAgentQuestion(ctx, &domain.AgentQuestion{SessionID: chat.ID, RunID: "asking", Question: "which?", Status: "pending"}); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateApproval(ctx, &domain.Approval{ID: "apr_chat", RunID: "asking", Tool: "bash", Risk: "low",
		Status: domain.ApprovalPending, RequestedAt: start, ExpiresAt: start.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	tasks, err := st.ListTasks(ctx, TaskFilter{})
	if err != nil || len(tasks) != 1 || tasks[0].Execution == nil {
		t.Fatalf("tasks %v, %v", tasks, err)
	}
	if e := tasks[0].Execution; e.State != domain.ExecutionToReview || e.RunID != "work" {
		t.Fatalf("execution = %+v, want the member's run to review", e)
	}
}

func TestClosedTaskLeavesTheInbox(t *testing.T) {
	st, ctx := testStore(t), context.Background()
	task, err := st.EnsureTask(ctx, domain.WorkRef{Provider: "github", Instance: "a/b", Type: "issue", ID: "1"}, domain.Snapshot{Title: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.CreateNotification(ctx, &domain.Notification{
		WorkspaceID: task.WorkspaceID, Type: "group.unpublished", Title: "x", Link: "/tasks/" + task.ID, DedupeKey: "k",
	}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		status string
		want   int
	}{{domain.TaskInProgress, 1}, {domain.TaskDone, 0}} {
		if err := st.SetTaskStatus(ctx, task.ID, c.status); err != nil {
			t.Fatal(err)
		}
		items, err := st.ListAttention(ctx, []string{task.WorkspaceID})
		if err != nil {
			t.Fatal(err)
		}
		if len(items) != c.want {
			t.Fatalf("%s task has %d items, want %d", c.status, len(items), c.want)
		}
	}
}

func TestFinishedWorkWaitsForReview(t *testing.T) {
	st, ctx := testStore(t), context.Background()
	work := domain.WorkRef{Provider: "github", Instance: "a/b", Type: "issue", ID: "1"}
	task, err := st.EnsureTask(ctx, work, domain.Snapshot{Title: "Fix the login"})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now().UTC().Add(-time.Hour)
	run := func(id string, status domain.RunStatus, at time.Duration) {
		t.Helper()
		if err := st.CreateRun(ctx, &domain.Run{ID: id, TaskID: task.ID, SessionID: "ses", CreatedBy: "alice", Work: work, Status: status, CreatedAt: start.Add(at)}); err != nil {
			t.Fatal(err)
		}
	}
	reviews := func() []*domain.AttentionItem {
		t.Helper()
		items, err := st.ListAttention(ctx, []string{task.WorkspaceID})
		if err != nil {
			t.Fatal(err)
		}
		return items
	}

	run("r1", domain.RunSucceeded, 0)
	items := reviews()
	if len(items) != 1 {
		t.Fatalf("%d items, want the finished task", len(items))
	}
	got := items[0]
	if got.Reason != domain.AttentionReview || got.TaskID != task.ID || got.Ref != "r1" || got.RunID != "r1" ||
		got.SessionID != "ses" || got.Owner != "alice" || got.Title != "Fix the login" || got.Since.IsZero() {
		t.Fatalf("item = %+v", got)
	}

	// Sent back: the agent works on it again, then hands in a new result.
	run("r2", domain.RunRunning, time.Minute)
	if items := reviews(); len(items) != 0 {
		t.Fatalf("%d items while the agent works", len(items))
	}
	if _, err := st.db.ExecContext(ctx, `UPDATE runs SET status = 'succeeded' WHERE id = 'r2'`); err != nil {
		t.Fatal(err)
	}
	if items := reviews(); len(items) != 1 || items[0].Ref != "r2" {
		t.Fatalf("items = %+v, want the second result", items)
	}

	if err := st.SetTaskStatus(ctx, task.ID, domain.TaskDone); err != nil {
		t.Fatal(err)
	}
	if items := reviews(); len(items) != 0 {
		t.Fatalf("%d items after the task is done", len(items))
	}
}

// A task handed back waits on a person with the agent's reason; one skipped
// waits on nobody.
func TestHandedBackTaskNeedsYou(t *testing.T) {
	st, ctx := testStore(t), context.Background()
	for i, outcome := range []string{domain.RunOutcomeHandedBack, domain.RunOutcomeSkipped} {
		work := domain.WorkRef{Provider: "github", Instance: "a/b", Type: "issue", ID: outcome}
		task, err := st.EnsureTask(ctx, work, domain.Snapshot{Title: outcome})
		if err != nil {
			t.Fatal(err)
		}
		id := "r" + outcome
		if err := st.CreateRun(ctx, &domain.Run{ID: id, WorkspaceID: "ws_default", TaskID: task.ID, Status: domain.RunRunning, Work: work,
			CreatedAt: time.Now().UTC().Add(time.Duration(i) * time.Minute)}); err != nil {
			t.Fatal(err)
		}
		if err := st.SetRunOutcome(ctx, id, outcome, "a requirement, not a bug"); err != nil {
			t.Fatal(err)
		}
		if _, err := st.UpdateStatus(ctx, id, domain.RunRunning, domain.RunSucceeded, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	items, err := st.ListAttention(ctx, []string{"ws_default"})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Reason != domain.AttentionHandedBack || items[0].Note != "a requirement, not a bug" || items[0].Title != domain.RunOutcomeHandedBack {
		t.Fatalf("attention = %+v", items)
	}
	tasks, err := st.ListTasks(ctx, TaskFilter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, task := range tasks {
		if task.Execution == nil || task.Execution.Note != "a requirement, not a bug" {
			t.Fatalf("execution of %s = %+v", task.Title, task.Execution)
		}
	}
}

// What came of a run is said while it runs; once it ended it is settled.
func TestRunOutcomeOnlyWhileRunning(t *testing.T) {
	st, ctx := testStore(t), context.Background()
	if err := st.CreateRun(ctx, &domain.Run{ID: "r1", TaskID: "t", Status: domain.RunSucceeded, CreatedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetRunOutcome(ctx, "r1", domain.RunOutcomeSkipped, "late"); err != ErrRunNotActive {
		t.Fatalf("err = %v", err)
	}
}
