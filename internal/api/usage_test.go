package api

import (
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestUsage(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx := t.Context()
	if err := st.CreateWorkspace(ctx, &domain.Workspace{ID: "ws_two", Name: "Two", Slug: "two"}); err != nil {
		t.Fatal(err)
	}
	task := postJSON[domain.Task](t, ts.URL+"/api/v1/work/import", map[string]any{
		"provider": "github", "instance": "acme/api", "type": "issue", "id": "1", "title": "costly",
	})
	for _, run := range []*domain.Run{
		{ID: "run_a", WorkspaceID: "ws_default", AgentID: "codex", TaskID: task.ID, CreatedAt: time.Now()},
		{ID: "run_b", WorkspaceID: "ws_default", AgentID: "codex", TaskID: task.ID, CreatedAt: time.Now()},
		{ID: "run_quiet", WorkspaceID: "ws_default", AgentID: "cursor", CreatedAt: time.Now()},
		{ID: "run_two", WorkspaceID: "ws_two", AgentID: "codex", CreatedAt: time.Now()},
		{ID: "run_old", WorkspaceID: "ws_default", AgentID: "codex", CreatedAt: time.Now().AddDate(0, 0, -40)},
	} {
		run.Status = domain.RunSucceeded
		if err := st.CreateRun(ctx, run); err != nil {
			t.Fatal(err)
		}
		if run.ID != "run_quiet" {
			if err := st.SetRunUsage(ctx, run.ID, 10, 20, 70, 0, 0, false, "gpt"); err != nil {
				t.Fatal(err)
			}
		}
	}

	got := getJSON[domain.UsageSummary](t, ts.URL+"/api/v1/usage?workspace=ws_default&days=30")
	if got.Runs != 3 || got.ReportedRuns != 2 || got.Tokens() != 200 {
		t.Errorf("totals = %+v", got.UsageTotals)
	}
	if len(got.Items) != 2 || got.Items[0].AgentID != "codex" || got.Items[0].Tokens() != 200 || got.Items[1].ReportedRuns != 0 {
		t.Errorf("by agent = %+v", got.Items)
	}
	if len(got.Tasks) != 1 || got.Tasks[0].Title != "costly" || got.Tasks[0].Runs != 2 {
		t.Errorf("by task = %+v", got.Tasks)
	}
	if n := len(got.Points); n != 30 || got.Points[n-1].Tokens != 200 {
		t.Errorf("by day = %+v", got.Points)
	}
	if all := getJSON[domain.UsageSummary](t, ts.URL+"/api/v1/usage?workspace=all"); all.ReportedRuns != 3 {
		t.Errorf("every workspace = %+v", all.UsageTotals)
	}
}
