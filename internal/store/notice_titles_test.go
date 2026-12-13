package store

import (
	"context"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestRetitleNotices(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)
	cases := []struct {
		id, typ, title, body string
		wantType, wantTitle  string
	}{
		{"ntf_done", "run.succeeded", "已完成：Fix the flaky test", "", "run.succeeded", "Fix the flaky test"},
		{"ntf_back", "run.succeeded", "已恢复正常：Nightly triage", "", "automation.recovered", "Nightly triage"},
		{"ntf_push", "group.failed", "小组已完成，但改动没能推送：Ship it", "", "group.unpublished", "Ship it"},
		{"ntf_streak", "run.failed", "运行失败（连续 3 次）：Nightly triage", "", "run.failed", "Nightly triage ×3"},
		{"ntf_tool", "approval.requested", "需要审批：bash", "go test ./...", "approval.requested", "bash"},
		// A title of a task that has the same colon in it keeps it.
		{"ntf_new", "run.succeeded", "备忘：周报", "", "run.succeeded", "备忘：周报"},
	}
	for _, c := range cases {
		if err := st.CreateNotification(ctx, &domain.Notification{ID: c.id, WorkspaceID: "ws_default", Type: c.typ, Title: c.title, Body: c.body}); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.CreateNotification(ctx, &domain.Notification{ID: "ntf_gone", WorkspaceID: "ws_default", Type: "run.interrupted",
		Title: "运行中断：Build", Body: "机器中途离开，且没有可续的会话；它会在下一台空闲机器上从头开始。"}); err != nil {
		t.Fatal(err)
	}
	// Twice: the second pass must find nothing left to change.
	for range 2 {
		if err := st.retitleNotices(ctx); err != nil {
			t.Fatal(err)
		}
	}
	got := map[string]*domain.Notification{}
	items, _, err := st.ListNotifications(ctx, []string{"ws_default"}, "", false, Page{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range items {
		got[n.ID] = n
	}
	for _, c := range cases {
		n := got[c.id]
		if n == nil || n.Type != c.wantType || n.Title != c.wantTitle {
			t.Errorf("%s = %+v, want type %q title %q", c.id, n, c.wantType, c.wantTitle)
		}
	}
	if n := got["ntf_gone"]; n == nil || n.Title != "Build" || n.Body != interruptedBody {
		t.Errorf("interrupted = %+v", n)
	}
}
