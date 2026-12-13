package api

import (
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/store"
)

func notices(t *testing.T, st *store.Store) []string {
	t.Helper()
	items, _, err := st.ListNotifications(t.Context(), []string{"ws_default"}, "alice", true, store.Page{}, noticeTypes...)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, n := range items {
		out = append(out, n.Type+" | "+n.Title+" | "+n.Body+" | "+n.Link)
	}
	return out
}

func TestFinishedRunsAreAnnounced(t *testing.T) {
	ctx := t.Context()
	for name, tc := range map[string]struct {
		run  domain.Run
		want int
	}{
		"a task's run":     {domain.Run{TaskID: "task_1", SessionID: "sess_1", Role: domain.RoleReviewer}, 1},
		"an automation's":  {domain.Run{AutomationID: "auto_event"}, 1},
		"a schedule's":     {domain.Run{AutomationID: "auto_cron"}, 0},
		"a chat's":         {domain.Run{TaskID: "task_1", SessionID: "sess_1", Role: "chat"}, 0},
		"a flow draft":     {domain.Run{}, 0},
		"a group member's": {domain.Run{ID: "run_member", TaskID: "task_group"}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			srv, st, chat, _ := attentionServer(t)
			for id, schedule := range map[string]string{"auto_event": "", "auto_cron": "0 * * * *"} {
				if err := st.UpsertAutomation(ctx, &domain.Automation{ID: id, WorkspaceID: "ws_default", Name: id, Schedule: schedule}); err != nil {
					t.Fatal(err)
				}
			}
			if err := st.CreateGroupRun(ctx, &domain.GroupRun{WorkspaceID: "ws_default", TaskID: "task_group", Status: domain.GroupRunSucceeded, PlanRunID: "run_member"}); err != nil {
				t.Fatal(err)
			}
			run := tc.run
			if run.ID == "" {
				run.ID = "run_x"
			}
			run.WorkspaceID, run.Status, run.Snapshot.Title = "ws_default", domain.RunSucceeded, "Fix paging"
			if err := st.CreateRun(ctx, &run); err != nil {
				t.Fatal(err)
			}
			srv.runFinished(ctx, &run, domain.RunSucceeded, "")
			if got := notices(t, st); len(got) != tc.want {
				t.Fatalf("notices = %q", got)
			}
			if chat.calls != 0 {
				t.Fatal("posted to chat")
			}
		})
	}
}

func TestScheduleTellsWhenItWorksAgain(t *testing.T) {
	srv, st, _, _ := attentionServer(t)
	ctx := t.Context()
	if err := st.UpsertAutomation(ctx, &domain.Automation{ID: "auto_cron", WorkspaceID: "ws_default", Name: "巡检", Schedule: "0 * * * *"}); err != nil {
		t.Fatal(err)
	}
	for i, status := range []domain.RunStatus{domain.RunSucceeded, domain.RunFailed, domain.RunSucceeded, domain.RunSucceeded} {
		run := &domain.Run{ID: "run_" + string(rune('a'+i)), WorkspaceID: "ws_default", AutomationID: "auto_cron", Status: status, CreatedAt: time.Now().Add(time.Duration(i) * time.Second)}
		if err := st.CreateRun(ctx, run); err != nil {
			t.Fatal(err)
		}
		srv.runFinished(ctx, run, status, "boom")
	}
	got := notices(t, st)
	if len(got) != 1 || !strings.HasPrefix(got[0], "automation.recovered | 巡检 |") || !strings.Contains(got[0], "run_c") {
		t.Fatalf("notices = %q", got)
	}
}

// Reading notifications must not answer what waits on a person.
func TestReadingNoticesKeepsNeedsYou(t *testing.T) {
	ts, st, srv := newGroupTestServer(t)
	ctx := t.Context()
	srv.notifyGroupFailed(ctx, &domain.GroupRun{WorkspaceID: "ws_default", TaskID: "task_1", Error: "stuck"})
	srv.reportGroupResult(ctx, &domain.GroupRun{ID: "gr_1", WorkspaceID: "ws_default", TaskID: "task_2"}, "**Tandemesh 小组已开草稿 PR**：https://x/1\n\n先看代码。\n\nREPORT: 修好了分页。")
	got := getJSON[struct {
		Notifications []domain.Notification `json:"notifications"`
	}](t, ts.URL+"/api/v1/notifications?workspaceId=all")
	if len(got.Notifications) != 1 || got.Notifications[0].Body != "Tandemesh 小组已开草稿 PR：https://x/1\n修好了分页。" {
		t.Fatalf("notifications = %+v", got)
	}
	postJSON[map[string]any](t, ts.URL+"/api/v1/notifications/read-all?workspaceId=all", map[string]any{})
	if left := notices(t, st); len(left) != 0 {
		t.Fatalf("unread = %q", left)
	}
	if items, _ := st.ListAttention(ctx, []string{"ws_default"}); len(items) != 1 {
		t.Fatalf("needs you = %+v", items)
	}
}

func TestGistKeepsHowItEnded(t *testing.T) {
	if got := gist(strings.Repeat("开始", 300) + "\n\n已部署成功。"); got != "已部署成功。" {
		t.Fatalf("gist = %q", got)
	}
	if got := gist("看一遍。\nREPORT: 没问题。\nVERDICT: READY"); got != "没问题。" {
		t.Fatalf("gist = %q", got)
	}
}
