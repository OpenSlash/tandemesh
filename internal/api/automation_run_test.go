package api

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/store"
)

func TestEventAutomationUsesSharedRunBuilder(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "auto-run.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := context.Background()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertAgent(ctx, &domain.Agent{
		ID: "agt_ctx", WorkspaceID: "ws_default", Name: "Context agent",
		SessionMode: "task", Instructions: "Follow repo rules.",
	}); err != nil {
		t.Fatal(err)
	}
	task, err := st.EnsureTaskIn(ctx, "ws_default", domain.WorkRef{
		Provider: "github", Instance: "acme/api", Type: "issue", ID: "7",
	}, domain.Snapshot{Title: "flaky test", Body: "sometimes fails"})
	if err != nil || task == nil {
		t.Fatalf("ensure task: %+v %v", task, err)
	}
	if err := st.AddTaskNote(ctx, &domain.TaskNote{TaskID: task.ID, Author: "alice", Body: "Use staging."}); err != nil {
		t.Fatal(err)
	}
	auto := &domain.Automation{
		ID: "auto_ctx", Provider: "github", Instance: "acme/api", AgentID: "agt_ctx",
		TriggerKind: domain.TriggerLabel, TriggerValue: "agent:fix", Enabled: true,
		Prompt: "Ship it.", Repo: "acme/web", Base: "develop",
	}
	if err := st.UpsertAutomation(ctx, auto); err != nil {
		t.Fatal(err)
	}
	srv := New(config.Config{}, st, nil, hub.New(), testRegistry(), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	resp, err := http.Post(ts.URL+"/webhooks/github/"+auto.ID, "application/json", bytes.NewBufferString(issuePayload))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("webhook status = %d", resp.StatusCode)
	}
	runs, err := st.ListRuns(ctx, "", "", 10)
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs = %d, err = %v", len(runs), err)
	}
	run := runs[0]
	if run.AutomationID != auto.ID || run.TaskID != task.ID || run.Repo != "acme/web" || run.Base != "develop" {
		t.Fatalf("run = %+v", run)
	}
	if run.SessionID == "" {
		t.Fatal("event run did not use the agent's task session")
	}
	for _, want := range []string{"Ship it.", "Use staging.", "Follow repo rules.", "flaky test"} {
		if !strings.Contains(run.Prompt, want) {
			t.Fatalf("prompt missing %q: %q", want, run.Prompt)
		}
	}
	if got, _ := st.GetTask(ctx, task.ID); got == nil || got.AssigneeAgentID != "agt_ctx" {
		t.Fatalf("task assignee = %+v", got)
	}
}
