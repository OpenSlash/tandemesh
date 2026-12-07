package store

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func openPaged(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "page.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	return st
}

// Walking every page returns each row once, newest first, even when many
// rows share a timestamp.
func TestPagesVisitEveryRowOnce(t *testing.T) {
	ctx := context.Background()
	st := openPaged(t)
	base := time.Now().UTC().Truncate(time.Millisecond)
	for i := range 7 {
		at := base
		if i >= 4 {
			at = base.Add(time.Duration(i) * time.Second)
		}
		if err := st.CreateNotification(ctx, &domain.Notification{ID: fmt.Sprintf("ntf_%d", i), WorkspaceID: "ws_a", Type: "t", Title: "n", CreatedAt: at}); err != nil {
			t.Fatal(err)
		}
	}
	// Another workspace's rows stay out of the scope.
	if err := st.CreateNotification(ctx, &domain.Notification{ID: "ntf_other", WorkspaceID: "ws_b", Type: "t", Title: "n", CreatedAt: base}); err != nil {
		t.Fatal(err)
	}

	var got []string
	cursor, pages := "", 0
	for {
		items, next, err := st.ListNotifications(ctx, []string{"ws_a"}, "", false, Page{Limit: 2, Cursor: cursor})
		if err != nil {
			t.Fatal(err)
		}
		pages++
		for _, n := range items {
			got = append(got, n.ID)
		}
		if next == "" {
			break
		}
		cursor = next
	}
	want := []string{"ntf_6", "ntf_5", "ntf_4", "ntf_3", "ntf_2", "ntf_1", "ntf_0"}
	if fmt.Sprint(got) != fmt.Sprint(want) || pages != 4 {
		t.Fatalf("got %v in %d pages, want %v in 4", got, pages, want)
	}
}

func TestBadCursorIsRejected(t *testing.T) {
	st := openPaged(t)
	for _, c := range []string{"not base64!", "bm8tY29sb24", "eDpp"} {
		if _, _, err := st.ListAuditLogs(context.Background(), "ws_a", Page{Cursor: c}); !errors.Is(err, ErrBadCursor) {
			t.Errorf("cursor %q: err = %v, want ErrBadCursor", c, err)
		}
	}
}

// An empty scope means no workspace, not every workspace.
func TestEmptyScopeMatchesNothing(t *testing.T) {
	ctx := context.Background()
	st := openPaged(t)
	if err := st.CreateNotification(ctx, &domain.Notification{ID: "ntf_1", WorkspaceID: "ws_a", Type: "t", Title: "n"}); err != nil {
		t.Fatal(err)
	}
	items, _, err := st.ListNotifications(ctx, []string{}, "", false, Page{})
	if err != nil || len(items) != 0 {
		t.Fatalf("empty scope listed %d, err %v", len(items), err)
	}
}

// AllTasks reaches past one page, so linking a pull request to an old
// issue in a busy repository still finds it.
func TestAllTasksReadsEveryPage(t *testing.T) {
	ctx := context.Background()
	st := openPaged(t)
	for i := range 450 {
		if _, err := st.EnsureTaskIn(ctx, "ws_default", domain.WorkRef{Provider: "github", Instance: "acme/api", Type: "issue", ID: fmt.Sprint(i)}, domain.Snapshot{Title: "t"}); err != nil {
			t.Fatal(err)
		}
	}
	tasks, err := st.AllTasks(ctx, TaskFilter{Workspace: "ws_default", Provider: "github", Instance: "acme/api"})
	if err != nil || len(tasks) != 450 {
		t.Fatalf("AllTasks = %d, err %v", len(tasks), err)
	}
	seen := map[string]bool{}
	for _, task := range tasks {
		if seen[task.ID] {
			t.Fatalf("task %s listed twice", task.ID)
		}
		seen[task.ID] = true
	}
}

func TestActiveStatusLeavesOutClosedTasks(t *testing.T) {
	ctx := context.Background()
	st := openPaged(t)
	for i, status := range []string{"open", "in_progress", "done", "cancelled"} {
		task, err := st.EnsureTaskIn(ctx, "ws_default", domain.WorkRef{Provider: "test", Instance: "default", Type: "issue", ID: fmt.Sprint(i)}, domain.Snapshot{Title: "t"})
		if err != nil {
			t.Fatal(err)
		}
		if err := st.SetTaskStatus(ctx, task.ID, status); err != nil {
			t.Fatal(err)
		}
	}
	tasks, err := st.ListTasks(ctx, TaskFilter{Workspace: "ws_default", Status: "active"})
	if err != nil || len(tasks) != 2 {
		t.Fatalf("active = %d, err %v", len(tasks), err)
	}
}

// Active sessions are those whose latest run is still going, however long
// ago the session was last touched.
func TestActiveSessionsFollowLatestRun(t *testing.T) {
	ctx := context.Background()
	st := openPaged(t)
	now := time.Now()
	for i, status := range []domain.RunStatus{domain.RunWaitingApproval, domain.RunSucceeded, domain.RunRunning} {
		sess, err := st.CreateAgentSession(ctx, &domain.AgentSession{ID: fmt.Sprintf("ses_%d", i), WorkspaceID: "ws_default", AgentID: "agt", Mode: "chat", Title: "s"})
		if err != nil {
			t.Fatal(err)
		}
		if err := st.CreateRun(ctx, &domain.Run{ID: fmt.Sprintf("run_%d", i), SessionID: sess.ID, Status: status, CreatedAt: now}); err != nil {
			t.Fatal(err)
		}
	}
	items, _, err := st.ListAgentSessions(ctx, SessionFilter{Active: true}, Page{})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, s := range items {
		got[s.ID] = true
	}
	if len(items) != 2 || !got["ses_0"] || !got["ses_2"] {
		t.Fatalf("active sessions = %v", got)
	}
}
