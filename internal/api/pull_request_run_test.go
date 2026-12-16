package api

import (
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func TestPullRequestRunUsesSharedTaskRun(t *testing.T) {
	srv, st, reader, _ := deployFixture(t)
	ctx := t.Context()
	reader.pulls = []integration.PullRequest{deployPR(2, "a1")}
	srv.SyncPullRequestEvents(ctx)
	reader.pulls[0].HeadSHA = "a2"
	srv.SyncPullRequestEvents(ctx)
	task := pullRequestTask(t, st, "2")
	if task == nil || task.AssigneeAgentID != "claude" {
		t.Fatalf("task = %+v", task)
	}
	runs, err := st.ListRuns(ctx, "ws_default", "", 10)
	if err != nil || len(runs) != 1 || runs[0].TaskID != task.ID || runs[0].AutomationID != "auto_deploy" {
		t.Fatalf("runs = %+v, %v", runs, err)
	}
	if runs[0].Status != domain.RunQueued || runs[0].Work.Type != domain.WorkPullRequest || runs[0].Work.Revision != "a2" {
		t.Fatalf("run = %+v", runs[0])
	}
}
