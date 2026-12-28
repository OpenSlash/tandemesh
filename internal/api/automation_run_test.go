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
	"github.com/OpenSlash/tandemesh/internal/integration/gitea"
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

// owner/name alone means github.com to the machine that clones it, so an
// issue from any other server must carry its repository's address.
func TestEventAutomationClonesTheIssuesOwnRepository(t *testing.T) {
	cases := []struct {
		name, provider, payload, want string
	}{
		{"github", "github", issuePayload, "acme/api"},
		{"gitlab", "gitlab", `{"object_kind":"issue","project":{"path_with_namespace":"acme/api"},
			"labels":[{"id":206,"title":"agent:fix"}],"object_attributes":{"iid":7,"title":"flaky test","action":"open","state":"opened",
			"url":"https://gitlab.example.com/acme/api/-/issues/7","updated_at":"2026-10-30T00:00:00Z"}}`,
			"https://gitlab.example.com/acme/api.git"},
		{"gitea", "gitea", `{"action":"opened","repository":{"full_name":"acme/api"},"sender":{"login":"alice"},
			"issue":{"number":7,"title":"flaky test","state":"open","html_url":"https://git.example.com/acme/api/issues/7",
			"updated_at":"2026-10-30T00:00:00Z","labels":[{"name":"agent:fix"}]}}`,
			"https://git.example.com/acme/api.git"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st, err := store.Open(filepath.Join(t.TempDir(), "auto-repo.db"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = st.Close() })
			if err := st.Migrate(t.Context()); err != nil {
				t.Fatal(err)
			}
			if err := st.UpsertAgent(t.Context(), &domain.Agent{ID: "agt_fix", WorkspaceID: "ws_default", Name: "Fixer"}); err != nil {
				t.Fatal(err)
			}
			if err := st.UpsertAutomation(t.Context(), &domain.Automation{
				ID: "auto_fix", Provider: c.provider, Instance: "acme/api", AgentID: "agt_fix",
				TriggerKind: domain.TriggerLabel, TriggerValue: "agent:fix", Enabled: true,
			}); err != nil {
				t.Fatal(err)
			}
			reg := testRegistry()
			if err := reg.Register(gitea.New("")); err != nil {
				t.Fatal(err)
			}
			srv := New(config.Config{}, st, nil, hub.New(), reg, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
			ts := httptest.NewServer(srv.Router())
			t.Cleanup(ts.Close)
			resp, err := http.Post(ts.URL+"/webhooks/"+c.provider+"/auto_fix", "application/json", strings.NewReader(c.payload))
			if err != nil {
				t.Fatal(err)
			}
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			runs, err := st.ListRuns(t.Context(), "", "", 10)
			if err != nil || len(runs) != 1 {
				t.Fatalf("runs = %d, err = %v, status %d %s", len(runs), err, resp.StatusCode, body)
			}
			if runs[0].Repo != c.want {
				t.Fatalf("repo = %q, want %q", runs[0].Repo, c.want)
			}
		})
	}
}

func TestWorkRepo(t *testing.T) {
	cases := map[string]string{
		"https://github.com/acme/api/issues/7":                   "acme/api",
		"https://github.com/acme/api/pull/7":                     "acme/api",
		"https://gitlab.example.com/acme/api/-/issues/7":         "https://gitlab.example.com/acme/api.git",
		"https://gitlab.example.com/acme/api/-/merge_requests/7": "https://gitlab.example.com/acme/api.git",
		"https://git.example.com/acme/api/issues/7":              "https://git.example.com/acme/api.git",
		"https://git.example.com/acme/api/pulls/7":               "https://git.example.com/acme/api.git",
		"": "acme/api",
	}
	for url, want := range cases {
		if got := workRepo(url, "acme/api"); got != want {
			t.Errorf("%q: got %q, want %q", url, got, want)
		}
	}
}
