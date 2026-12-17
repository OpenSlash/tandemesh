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
	"github.com/OpenSlash/tandemesh/internal/integration/feishu"
	"github.com/OpenSlash/tandemesh/internal/integration/github"
	"github.com/OpenSlash/tandemesh/internal/integration/gitlab"
	"github.com/OpenSlash/tandemesh/internal/integration/jira"
	"github.com/OpenSlash/tandemesh/internal/integration/linear"
	"github.com/OpenSlash/tandemesh/internal/integration/notion"
	"github.com/OpenSlash/tandemesh/internal/integration/outline"
	"github.com/OpenSlash/tandemesh/internal/integration/outlook"
	"github.com/OpenSlash/tandemesh/internal/integration/slack"
	"github.com/OpenSlash/tandemesh/internal/store"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func testRegistry() *integration.Registry {
	reg := integration.NewRegistry()
	_ = reg.Register(feishu.New())
	_ = reg.Register(github.New(""))
	_ = reg.Register(gitlab.New(""))
	_ = reg.Register(jira.New(""))
	_ = reg.Register(notion.New())
	_ = reg.Register(outline.New())
	_ = reg.Register(outlook.New())
	_ = reg.Register(linear.New(""))
	_ = reg.Register(slack.New())
	return reg
}

const issuePayload = `{
  "action": "labeled",
  "issue": {
    "number": 7,
    "title": "flaky test",
    "body": "sometimes fails",
    "html_url": "https://github.com/acme/api/issues/7",
    "updated_at": "2026-10-30T00:00:00Z",
    "labels": [{"name": "agent:fix"}],
    "user": {"login": "alice"}
  },
  "repository": {"full_name": "acme/api", "html_url": "https://github.com/acme/api"},
  "sender": {"login": "alice"}
}`

func TestGitHubWebhookUsesAutomation(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "wh.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := context.Background()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}

	binding := &domain.Automation{
		ID:           "auto_github",
		Provider:     "github",
		Instance:     "acme/api",
		AgentID:      "agt_fix",
		TriggerKind:  domain.TriggerLabel,
		TriggerValue: "agent:fix",
		Enabled:      true,
	}
	if err := st.UpsertAutomation(ctx, binding); err != nil {
		t.Fatal(err)
	}

	srv := New(config.Config{GitHubWebhookSecret: ""}, st, nil, hub.New(), testRegistry(), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)

	resp, err := http.Post(ts.URL+"/webhooks/github/"+binding.ID, "application/json", bytes.NewBufferString(issuePayload))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("status = %d: %s", resp.StatusCode, body)
	}

	runs, err := st.ListRuns(ctx, "", "", 10)
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs = %d, err = %v", len(runs), err)
	}
	if runs[0].AgentID != "agt_fix" || runs[0].AutomationID != binding.ID {
		t.Fatalf("run not bound: %+v", runs[0])
	}
	if runs[0].Snapshot.Author != "alice" {
		t.Fatalf("run snapshot author = %q, want alice", runs[0].Snapshot.Author)
	}
	if task, _ := st.GetTask(ctx, runs[0].TaskID); task == nil || task.AssigneeAgentID != "agt_fix" {
		t.Fatalf("task not assigned to the automation's agent: %+v", task)
	}
}

func TestGitHubWebhookSkipsDisabledAutomation(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "wh2.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := context.Background()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertAutomation(ctx, &domain.Automation{
		ID: "auto_off", Provider: "github", Instance: "acme/api", AgentID: "agt_fix",
		TriggerKind: domain.TriggerAny, Enabled: false,
	}); err != nil {
		t.Fatal(err)
	}

	srv := New(config.Config{GitHubWebhookSecret: ""}, st, nil, hub.New(), testRegistry(), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)

	resp, err := http.Post(ts.URL+"/webhooks/github/auto_off", "application/json", bytes.NewBufferString(issuePayload))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	runs, _ := st.ListRuns(ctx, "", "", 10)
	if len(runs) != 0 {
		t.Fatalf("disabled binding created %d runs", len(runs))
	}
}

func TestConnectionWebhookRoutesByBinding(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx := context.Background()
	if err := st.CreateWorkspace(ctx, &domain.Workspace{ID: "ws_other", Name: "Other", Slug: "other"}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertConnection(ctx, &domain.Connection{ID: "conn_gh", Provider: "github", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertBinding(ctx, &domain.ResourceBinding{
		ID: "bind_api", WorkspaceID: "ws_other", ConnectionID: "conn_gh", Provider: "github", ExternalID: "acme/api", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertAutomation(ctx, &domain.Automation{
		ID: "auto_api", WorkspaceID: "ws_other", ConnectionID: "conn_gh", Provider: "github", Instance: "acme/api",
		AgentID: "agt_fix", TriggerKind: domain.TriggerLabel, TriggerValue: "agent:fix", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	post := func(payload, delivery string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/webhooks/github/conn_gh", bytes.NewBufferString(payload))
		req.Header.Set("X-GitHub-Delivery", delivery)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(body)
	}

	// A bound project lands in the binding's workspace and runs its automation.
	if code, body := post(issuePayload, "d1"); code != http.StatusAccepted {
		t.Fatalf("bound event: %d %s", code, body)
	}
	runs, _ := st.ListRuns(ctx, "", "", 10)
	if len(runs) != 1 || runs[0].WorkspaceID != "ws_other" || runs[0].AutomationID != "auto_api" || runs[0].AgentID != "agt_fix" {
		t.Fatalf("runs = %+v", runs)
	}
	task, _ := st.GetTask(ctx, runs[0].TaskID)
	if task == nil || task.WorkspaceID != "ws_other" {
		t.Fatalf("task = %+v", task)
	}

	// An unbound project is not synced anywhere.
	unbound := strings.ReplaceAll(issuePayload, "acme/api", "acme/web")
	if code, body := post(unbound, "d2"); code != http.StatusOK || !strings.Contains(body, "SKIP_UNBOUND") {
		t.Fatalf("unbound event: %d %s", code, body)
	}

	// Without an automation the item still syncs, but no agent runs.
	if _, err := st.DeleteAutomation(ctx, "auto_api"); err != nil {
		t.Fatal(err)
	}
	second := strings.ReplaceAll(issuePayload, `"number": 7`, `"number": 8`)
	if code, body := post(second, "d3"); code != http.StatusAccepted || !strings.Contains(body, `"taskSynced":true`) {
		t.Fatalf("sync-only event: %d %s", code, body)
	}
	if runs, _ := st.ListRuns(ctx, "", "", 10); len(runs) != 1 {
		t.Fatalf("sync-only event started a run: %d runs", len(runs))
	}
}
