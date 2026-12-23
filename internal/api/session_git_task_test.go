package api

import (
	"net/http"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestTaskSessionFindsItsRunsWorktree(t *testing.T) {
	ts, st, _ := newGroupTestServer(t)
	ctx := t.Context()
	task := importTask(t, ts.URL, "803")
	run := postJSON[domain.Run](t, ts.URL+"/api/v1/tasks/"+task.ID+"/runs", map[string]any{"agentId": "codex"})
	if run.SessionID == "" {
		t.Fatal("the run has no session")
	}
	git := ts.URL + "/api/v1/sessions/" + run.SessionID + "/git"
	if status, _ := doAs[map[string]any](t, http.MethodGet, git, "", nil); status != http.StatusUnprocessableEntity {
		t.Fatalf("before the folder exists: %d", status)
	}
	if _, ok, err := st.AssignRun(ctx, run.ID, "mac", time.Now().Add(time.Minute)); err != nil || !ok {
		t.Fatalf("assign: ok=%v err=%v", ok, err)
	}
	if err := st.MarkWorktreeReady(ctx, run.ID, "/elsewhere/workspace", "tandemesh/work"); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordSessionRun(ctx, run.SessionID, "", run.ID); err != nil {
		t.Fatal(err)
	}
	status, got := doAs[map[string]any](t, http.MethodGet, git, "", nil)
	if status != http.StatusOK || got["branch"] != "tandemesh/work" || got["remote"] != true {
		t.Fatalf("git = %d %v", status, got)
	}
}
