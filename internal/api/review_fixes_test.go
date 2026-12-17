package api

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/store"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func reviewStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "review.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestReviewScheduledAutomationKeepsLegacyTaskHistory(t *testing.T) {
	st := reviewStore(t)
	ctx := t.Context()
	auto := &domain.Automation{
		ID: "auto_sched_legacy", WorkspaceID: "ws_other", Name: "Nightly",
		Schedule: "0 9 * * *", AgentID: "claude", Prompt: "Run", Enabled: true, Base: "main",
	}
	if err := st.UpsertAutomation(ctx, auto); err != nil {
		t.Fatal(err)
	}
	legacy, err := st.EnsureTaskIn(ctx, "ws_default", domain.WorkRef{
		Provider: "automation", Instance: "schedule", Type: "schedule", ID: auto.ID,
	}, domain.Snapshot{Title: "Nightly"})
	if err != nil {
		t.Fatal(err)
	}
	srv := New(config.Config{}, st, nil, hub.New(), testRegistry(), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	run, err := srv.StartScheduledAutomation(ctx, auto, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if run.WorkspaceID != "ws_other" || run.TaskID == legacy.ID {
		t.Fatalf("run workspace = %q", run.WorkspaceID)
	}
	if old, err := st.GetTask(ctx, legacy.ID); err != nil || old == nil || old.WorkspaceID != "ws_default" {
		t.Fatalf("legacy task moved: %+v err=%v", old, err)
	}
	task, err := st.GetTask(ctx, run.TaskID)
	if err != nil || task == nil || task.WorkspaceID != "ws_other" {
		t.Fatalf("workspace task = %+v err=%v", task, err)
	}
}

func TestReviewScheduledAutomationFreshSession(t *testing.T) {
	st := reviewStore(t)
	ctx := t.Context()
	if err := st.UpsertAgent(ctx, &domain.Agent{ID: "agt_fresh", WorkspaceID: "ws_default", Name: "Agent", SessionMode: "agent"}); err != nil {
		t.Fatal(err)
	}
	auto := &domain.Automation{
		ID: "auto_sched_fresh", WorkspaceID: "ws_default", Name: "Fresh",
		Schedule: "0 9 * * *", AgentID: "agt_fresh", Prompt: "Run", Enabled: true, Base: "main",
	}
	if err := st.UpsertAutomation(ctx, auto); err != nil {
		t.Fatal(err)
	}
	srv := New(config.Config{}, st, nil, hub.New(), testRegistry(), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	first, err := srv.StartScheduledAutomation(ctx, auto, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	second, err := srv.StartScheduledAutomation(ctx, auto, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if first.SessionID != "" || second.SessionID != "" {
		t.Fatalf("non-reuse schedule sessions = %q, %q", first.SessionID, second.SessionID)
	}
}

func TestReviewAgentSessionReuseScopedByRepo(t *testing.T) {
	st := reviewStore(t)
	ctx := t.Context()
	if err := st.UpsertAgent(ctx, &domain.Agent{ID: "agt_repo", WorkspaceID: "ws_default", Name: "Agent", SessionMode: "agent"}); err != nil {
		t.Fatal(err)
	}
	taskA, _ := st.EnsureTaskIn(ctx, "ws_default", domain.WorkRef{Provider: "github", Instance: "acme/a", Type: "issue", ID: "1"}, domain.Snapshot{Title: "A"})
	taskB, _ := st.EnsureTaskIn(ctx, "ws_default", domain.WorkRef{Provider: "github", Instance: "acme/b", Type: "issue", ID: "2"}, domain.Snapshot{Title: "B"})
	srv := &Server{store: st, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	first := srv.ensureTaskRunSession(ctx, taskA, "agt_repo", "acme/a", "main")
	other := srv.ensureTaskRunSession(ctx, taskB, "agt_repo", "acme/b", "main")
	again := srv.ensureTaskRunSession(ctx, taskA, "agt_repo", "acme/a", "main")
	if first == "" || other == "" || first == other || again != first {
		t.Fatalf("sessions = %q %q %q", first, other, again)
	}
	repoFreeA, _ := st.EnsureTaskIn(ctx, "ws_default", domain.WorkRef{Provider: "jira", Instance: "site", Type: "issue", ID: "3"}, domain.Snapshot{Title: "C"})
	repoFreeB, _ := st.EnsureTaskIn(ctx, "ws_default", domain.WorkRef{Provider: "jira", Instance: "site", Type: "issue", ID: "4"}, domain.Snapshot{Title: "D"})
	empty := srv.ensureTaskRunSession(ctx, repoFreeA, "agt_repo", "", "main")
	emptyAgain := srv.ensureTaskRunSession(ctx, repoFreeB, "agt_repo", "", "main")
	if empty == "" || empty == first || emptyAgain != empty {
		t.Fatalf("repo-free sessions = %q %q %q", empty, emptyAgain, first)
	}
}

func TestReviewPushLinksOnlyAuthorizedWorkspace(t *testing.T) {
	st := reviewStore(t)
	ctx := t.Context()
	bindingA := &domain.ResourceBinding{ID: "bind_a", WorkspaceID: "ws_default", Provider: "github", ExternalID: "acme/api", Enabled: true}
	bindingB := &domain.ResourceBinding{ID: "bind_b", WorkspaceID: "ws_other", Provider: "github", ExternalID: "acme/api", Enabled: true}
	for _, binding := range []*domain.ResourceBinding{bindingA, bindingB} {
		if err := st.UpsertBinding(ctx, binding); err != nil {
			t.Fatal(err)
		}
	}
	taskA, _ := st.EnsureTaskIn(ctx, "ws_default", domain.WorkRef{Provider: "github", Instance: "acme/api", Type: "issue", ID: "ENG-7"}, domain.Snapshot{Title: "A"})
	taskB, _ := st.EnsureTaskIn(ctx, "ws_other", domain.WorkRef{Provider: "github", Instance: "acme/api", Type: "issue", ID: "ENG-8"}, domain.Snapshot{Title: "B"})
	srv := &Server{store: st, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	push := &integration.PushEvent{Ref: "refs/heads/main", Repo: "acme/api", Commits: []integration.PushCommit{
		{ID: "abc", Message: "ENG-7 ENG-8 fix", Author: "alice"},
	}}
	if linked := srv.linkPushEvent(ctx, "github", push, bindingA); linked != 1 {
		t.Fatalf("linked = %d", linked)
	}
	if links, _ := st.ListTaskCommits(ctx, taskA.ID); len(links) != 1 {
		t.Fatalf("authorized task links = %+v", links)
	}
	if links, _ := st.ListTaskCommits(ctx, taskB.ID); len(links) != 0 {
		t.Fatalf("other workspace links = %+v", links)
	}
	if linked := srv.linkPushEvent(ctx, "github", push, &domain.ResourceBinding{
		ID: "bind_other", WorkspaceID: "ws_default", Provider: "github", ExternalID: "acme/other", Enabled: true,
	}); linked != 0 {
		t.Fatalf("binding for another repository linked %d", linked)
	}
}

func TestReviewPullRequestCommentIsSkippedByConnectionRoute(t *testing.T) {
	st := reviewStore(t)
	ctx := t.Context()
	if err := st.UpsertConnection(ctx, &domain.Connection{ID: "conn_gh", Provider: "github", Enabled: true, Status: domain.ConnectionConnected}); err != nil {
		t.Fatal(err)
	}
	srv := New(config.Config{}, st, nil, hub.New(), testRegistry(), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	body := `{"action":"created","issue":{"number":7,"title":"fix","html_url":"https://github.com/acme/api/pull/7","updated_at":"2026-01-01T00:00:00Z","pull_request":{}},"comment":{"id":3,"body":"retry","user":{"login":"alice"}},"repository":{"full_name":"acme/api","html_url":"https://github.com/acme/api"},"sender":{"login":"alice"}}`
	resp, err := http.Post(ts.URL+"/webhooks/github/conn_gh", "application/json", bytes.NewBufferString(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	if tasks, _ := st.AllTasks(ctx, store.TaskFilter{Workspace: "ws_default"}); len(tasks) != 0 {
		t.Fatalf("PR comment created tasks: %+v", tasks)
	}
}

func TestReviewPolledIssueRetryPreservesCreatedKind(t *testing.T) {
	st := reviewStore(t)
	ctx := t.Context()
	reg := testRegistry()
	gh, _ := reg.Get("github")
	reader := &issuePollReader{}
	gh.Reader = reader
	if err := st.UpsertConnection(ctx, &domain.Connection{ID: "conn_gh", Provider: "github", Enabled: true, Status: domain.ConnectionConnected}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertBinding(ctx, &domain.ResourceBinding{
		ID: "bind_gh", WorkspaceID: "ws_default", ConnectionID: "conn_gh",
		Provider: "github", ExternalID: "acme/api", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	auto := &domain.Automation{
		ID: "auto_retry", WorkspaceID: "ws_default", Provider: "github", Instance: "acme/api",
		ConnectionID: "conn_gh", GroupID: "missing-group", TriggerKind: domain.TriggerAny,
		Prompt: "Fix it.", Enabled: true, CreatedAt: time.Now().Add(-time.Hour),
	}
	created := &domain.Automation{
		ID: "auto_created", WorkspaceID: "ws_default", Provider: "github", Instance: "acme/api",
		ConnectionID: "conn_gh", AgentID: "claude", TriggerKind: domain.TriggerCreated,
		Prompt: "Created.", Enabled: true, CreatedAt: time.Now(),
	}
	if err := st.UpsertAutomation(ctx, auto); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertAutomation(ctx, created); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	srv := New(config.Config{WebhookDebounce: time.Minute}, st, nil, hub.New(), reg, testVault(t, st, integration.Credential{Provider: "github", Subject: "conn_gh", AccessToken: "tok"}), slog.New(slog.NewTextHandler(io.Discard, nil)))
	srv.SyncConnections(ctx) // baseline
	reader.items = []integration.WorkItem{{
		Ref:   domain.WorkRef{Provider: "github", Instance: "acme/api", Type: "issue", ID: "42", Revision: "r1"},
		Title: "Retry me", Updated: now,
	}}
	before, _ := st.GetBindingSyncCursor(ctx, "conn_gh", "bind_gh")
	srv.SyncConnections(ctx) // fails on the missing group before auto_created
	if runs, _ := st.ListRuns(ctx, "ws_default", "", 10); len(runs) != 0 {
		t.Fatalf("failed dispatch started %d runs", len(runs))
	}
	cursor, _ := st.GetBindingSyncCursor(ctx, "conn_gh", "bind_gh")
	if cursor == nil || cursor.LastError == "" || !cursor.Cursor.Equal(before.Cursor) {
		t.Fatalf("cursor after failed dispatch = %+v", cursor)
	}
	auto.Enabled = false
	if err := st.UpsertAutomation(ctx, auto); err != nil {
		t.Fatal(err)
	}
	srv.SyncConnections(ctx) // retry must still count as created
	runs, _ := st.ListRuns(ctx, "ws_default", "", 10)
	if len(runs) != 1 || runs[0].AutomationID != "auto_created" {
		t.Fatalf("runs after retry = %+v", runs)
	}
	srv.SyncConnections(ctx)
	if after, _ := st.ListRuns(ctx, "ws_default", "", 10); len(after) != 1 {
		t.Fatalf("duplicate runs = %+v", after)
	}
}

func TestReviewBindingTakeoverMigratesOnlyInferredExactAutomations(t *testing.T) {
	st := reviewStore(t)
	ctx := t.Context()
	if err := st.UpsertBinding(ctx, &domain.ResourceBinding{
		ID: "bind_a", WorkspaceID: "ws_default", ConnectionID: "conn_a",
		Provider: "github", ExternalID: "acme/api", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertBinding(ctx, &domain.ResourceBinding{
		ID: "bind_owner", WorkspaceID: "ws_default", ConnectionID: "conn_a",
		Provider: "github", ExternalID: "acme", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	makeAuto := func(id, instance, connectionID string, inferred bool) *domain.Automation {
		return &domain.Automation{
			ID: id, WorkspaceID: "ws_default", Provider: "github", Instance: instance,
			ConnectionID: connectionID, ConnectionInferred: inferred,
			AgentID: "claude", TriggerKind: domain.TriggerAny, Enabled: true,
		}
	}
	for _, auto := range []*domain.Automation{
		makeAuto("auto_inferred", "acme/api", "conn_a", true),
		makeAuto("auto_explicit", "acme/api", "conn_a", false),
		makeAuto("auto_broad", "acme", "conn_a", true),
	} {
		if err := st.UpsertAutomation(ctx, auto); err != nil {
			t.Fatal(err)
		}
	}
	cursorAt := time.Now().UTC().Truncate(time.Millisecond)
	if err := st.SaveBindingSyncCursor(ctx, &domain.SyncCursor{
		ConnectionID: "conn_a", BindingID: "bind_a", Cursor: cursorAt,
		LastFullAt: cursorAt, LastError: "pending trigger",
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertBinding(ctx, &domain.ResourceBinding{
		ID: "bind_b", WorkspaceID: "ws_default", ConnectionID: "conn_b",
		Provider: "github", ExternalID: "acme/api", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		id, want string
	}{
		{"auto_inferred", "conn_b"},
		{"auto_explicit", "conn_a"},
		{"auto_broad", "conn_a"},
	} {
		got, err := st.GetAutomation(ctx, tc.id)
		if err != nil || got == nil || got.ConnectionID != tc.want {
			t.Fatalf("%s connection = %+v err=%v", tc.id, got, err)
		}
	}
	copied, err := st.GetBindingSyncCursor(ctx, "conn_b", "bind_a")
	if err != nil || copied == nil || !copied.Cursor.Equal(cursorAt) || copied.LastError != "pending trigger" {
		t.Fatalf("migrated cursor = %+v err=%v", copied, err)
	}
	// An inferred save racing or following the takeover resolves the current
	// binding connection instead of keeping the stale one it read earlier.
	late := makeAuto("auto_late", "acme/api", "conn_a", true)
	if err := st.UpsertAutomation(ctx, late); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.GetAutomation(ctx, "auto_late"); got == nil || got.ConnectionID != "conn_b" {
		t.Fatalf("late inferred automation = %+v", got)
	}
}

func TestReviewBindingTakeoverBlockedByActiveRun(t *testing.T) {
	st := reviewStore(t)
	ctx := t.Context()
	if err := st.UpsertBinding(ctx, &domain.ResourceBinding{
		ID: "bind_a", WorkspaceID: "ws_default", ConnectionID: "conn_a",
		Provider: "github", ExternalID: "acme/api", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertAutomation(ctx, &domain.Automation{
		ID: "auto_active", WorkspaceID: "ws_default", Provider: "github", Instance: "acme/api",
		ConnectionID: "conn_a", ConnectionInferred: true, AgentID: "claude",
		TriggerKind: domain.TriggerAny, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateRun(ctx, &domain.Run{
		ID: "run_active", WorkspaceID: "ws_default", AutomationID: "auto_active", AgentID: "claude",
		Status: domain.RunRunning, Work: domain.WorkRef{Provider: "github", Instance: "acme/api", Type: "issue", ID: "1"},
		CreatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	err := st.UpsertBinding(ctx, &domain.ResourceBinding{
		ID: "bind_b", WorkspaceID: "ws_default", ConnectionID: "conn_b",
		Provider: "github", ExternalID: "acme/api", Enabled: true,
	})
	if !errors.Is(err, store.ErrBindingTakeoverActive) {
		t.Fatalf("takeover err = %v, want ErrBindingTakeoverActive", err)
	}
	if binding, _ := st.FindBindingForWorkspace(ctx, "ws_default", "github", "acme/api"); binding == nil || binding.ConnectionID != "conn_a" {
		t.Fatalf("binding changed during rejected takeover: %+v", binding)
	}
	if auto, _ := st.GetAutomation(ctx, "auto_active"); auto == nil || auto.ConnectionID != "conn_a" {
		t.Fatalf("automation moved during rejected takeover: %+v", auto)
	}
}

func TestReviewInferredAutomationsFollowEffectiveBinding(t *testing.T) {
	st := reviewStore(t)
	ctx := t.Context()
	for _, binding := range []*domain.ResourceBinding{
		{ID: "bind_owner", WorkspaceID: "ws_default", ConnectionID: "conn_a", Provider: "github", ExternalID: "acme", Enabled: true},
		{ID: "bind_api", WorkspaceID: "ws_default", ConnectionID: "conn_a", Provider: "github", ExternalID: "acme/api", Enabled: true},
	} {
		if err := st.UpsertBinding(ctx, binding); err != nil {
			t.Fatal(err)
		}
	}
	makeAuto := func(id, instance string, inferred bool) {
		t.Helper()
		if err := st.UpsertAutomation(ctx, &domain.Automation{
			ID: id, WorkspaceID: "ws_default", Provider: "github", Instance: instance,
			ConnectionID: "conn_a", ConnectionInferred: inferred, AgentID: "claude",
			TriggerKind: domain.TriggerAny, Enabled: true,
		}); err != nil {
			t.Fatal(err)
		}
	}
	makeAuto("auto_exact", "acme/api", true)
	makeAuto("auto_broad", "acme", true)
	// Moving the parent leaves the exact binding and its automation unchanged;
	// the broad automation follows its own effective binding.
	if err := st.UpsertBinding(ctx, &domain.ResourceBinding{
		ID: "bind_owner", WorkspaceID: "ws_default", ConnectionID: "conn_b", Provider: "github", ExternalID: "acme", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	if auto, _ := st.GetAutomation(ctx, "auto_exact"); auto == nil || auto.ConnectionID != "conn_a" {
		t.Fatalf("exact automation moved with parent: %+v", auto)
	}
	if auto, _ := st.GetAutomation(ctx, "auto_broad"); auto == nil || auto.ConnectionID != "conn_b" {
		t.Fatalf("broad automation did not follow parent: %+v", auto)
	}
	// Adding a more-specific binding moves the inferred automation that uses
	// it, but not an automation explicitly pinned to the old connection.
	makeAuto("auto_explicit", "acme/api", false)
	if err := st.UpsertBinding(ctx, &domain.ResourceBinding{
		ID: "bind_api", WorkspaceID: "ws_default", ConnectionID: "conn_b", Provider: "github", ExternalID: "acme/api", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	if auto, _ := st.GetAutomation(ctx, "auto_exact"); auto == nil || auto.ConnectionID != "conn_b" {
		t.Fatalf("exact automation did not follow more-specific binding: %+v", auto)
	}
	if auto, _ := st.GetAutomation(ctx, "auto_explicit"); auto == nil || auto.ConnectionID != "conn_a" {
		t.Fatalf("explicit automation moved: %+v", auto)
	}
}

func TestReviewGroupRunBlocksTakeover(t *testing.T) {
	st := reviewStore(t)
	ctx := t.Context()
	if err := st.UpsertBinding(ctx, &domain.ResourceBinding{
		ID: "bind_a", WorkspaceID: "ws_default", ConnectionID: "conn_a", Provider: "github", ExternalID: "acme/api", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertAutomation(ctx, &domain.Automation{
		ID: "auto_group", WorkspaceID: "ws_default", Provider: "github", Instance: "acme/api",
		ConnectionID: "conn_a", ConnectionInferred: true, GroupID: "grp_1",
		TriggerKind: domain.TriggerAny, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateGroupRun(ctx, &domain.GroupRun{
		WorkspaceID: "ws_default", GroupID: "grp_1", TaskID: "task_1", AutomationID: "auto_group",
		Status: domain.GroupRunRunning,
	}); err != nil {
		t.Fatal(err)
	}
	err := st.UpsertBinding(ctx, &domain.ResourceBinding{
		ID: "bind_b", WorkspaceID: "ws_default", ConnectionID: "conn_b", Provider: "github", ExternalID: "acme/api", Enabled: true,
	})
	if !errors.Is(err, store.ErrBindingTakeoverActive) {
		t.Fatalf("takeover with active group run err = %v", err)
	}
}

func TestReviewGroupAdmissionRejectsWithoutAssignment(t *testing.T) {
	st := reviewStore(t)
	ctx := t.Context()
	task, err := st.EnsureTaskIn(ctx, "ws_default", domain.WorkRef{Provider: "github", Instance: "acme/api", Type: "issue", ID: "77"}, domain.Snapshot{Title: "Group"})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertAutomation(ctx, &domain.Automation{
		ID: "auto_group_adm", WorkspaceID: "ws_default", Provider: "github", Instance: "acme/api",
		ConnectionID: "conn_b", GroupID: "grp_adm", TriggerKind: domain.TriggerAny, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	gr := &domain.GroupRun{
		WorkspaceID: "ws_default", GroupID: "grp_adm", TaskID: task.ID, AutomationID: "auto_group_adm",
		Status: domain.GroupRunRunning,
	}
	if err := st.CreateGroupRunForAutomation(ctx, gr, "conn_a", "", "", store.AssignedBy{Via: store.AssignedByAutomation}); !errors.Is(err, store.ErrAutomationConnectionChanged) {
		t.Fatalf("stale group admission err = %v", err)
	}
	if fresh, _ := st.GetTask(ctx, task.ID); fresh == nil || fresh.AssigneeGroupID != "" {
		t.Fatalf("rejected group admission changed assignment: %+v", fresh)
	}
	if err := st.CreateGroupRunForAutomation(ctx, gr, "conn_b", "", "", store.AssignedBy{Via: store.AssignedByAutomation}); err != nil {
		t.Fatalf("valid group admission: %v", err)
	}
	if fresh, _ := st.GetTask(ctx, task.ID); fresh == nil || fresh.AssigneeGroupID != "grp_adm" {
		t.Fatalf("group admission did not assign group: %+v", fresh)
	}
}

func TestReviewClaimFencingAtomic(t *testing.T) {
	st := reviewStore(t)
	ctx := t.Context()
	if err := st.UpsertAutomation(ctx, &domain.Automation{
		ID: "auto_fence", WorkspaceID: "ws_default", Provider: "github", Instance: "acme/api",
		ConnectionID: "conn_a", AgentID: "claude", TriggerKind: domain.TriggerAny, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	task, err := st.EnsureTaskIn(ctx, "ws_default", domain.WorkRef{Provider: "github", Instance: "acme/api", Type: "issue", ID: "78"}, domain.Snapshot{Title: "Fence"})
	if err != nil {
		t.Fatal(err)
	}
	key := "auto_fence:event:github:acme/api:issue:78:r1"
	if ok, err := st.ClaimIdempotency(ctx, key, "pending:owner"); err != nil || !ok {
		t.Fatalf("seed claim: ok=%v err=%v", ok, err)
	}
	run := &domain.Run{
		ID: "run_fenced", WorkspaceID: "ws_default", AutomationID: "auto_fence", AgentID: "claude",
		Work: domain.WorkRef{Provider: "github", Instance: "acme/api", Type: "issue", ID: "78", Revision: "r1"},
	}
	if _, err := st.CreateRunWithDispatch(ctx, run, task, 1, "conn_a", true, key, "pending:wrong"); !errors.Is(err, store.ErrAutomationClaimLost) {
		t.Fatalf("wrong owner admission err = %v", err)
	}
	if runs, _ := st.ListRuns(ctx, "ws_default", "", 10); len(runs) != 0 {
		t.Fatalf("claim-lost admission inserted runs: %+v", runs)
	}
	if _, err := st.CreateRunWithDispatch(ctx, run, task, 1, "conn_a", true, key, "pending:owner"); err != nil {
		t.Fatalf("owner admission: %v", err)
	}
	if id, _ := st.IdempotencyRunID(ctx, key); id != "run_fenced" {
		t.Fatalf("recorded run id = %q", id)
	}
}

func TestReviewGroupFailureReleasesEventClaim(t *testing.T) {
	st := reviewStore(t)
	ctx := t.Context()
	task, err := st.EnsureTaskIn(ctx, "ws_default", domain.WorkRef{Provider: "github", Instance: "acme/api", Type: "issue", ID: "9", Revision: "r1"}, domain.Snapshot{Title: "Group"})
	if err != nil {
		t.Fatal(err)
	}
	work := domain.WorkRef{Provider: "github", Instance: "acme/api", Type: "issue", ID: "9", Revision: "r1"}
	snap := domain.Snapshot{Title: "Group"}
	auto := &domain.Automation{ID: "auto_grp", WorkspaceID: "ws_default", Provider: "github", Instance: "acme/api",
		GroupID: "missing-group", TriggerKind: domain.TriggerAny, Prompt: "Group run.", Enabled: true}
	srv := New(config.Config{}, st, nil, hub.New(), testRegistry(), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	in := inboundEvent{ev: integration.Event{Kind: "updated", Actor: "alice"}, work: work, snap: snap, delivery: "d1"}
	if _, _, _, err := srv.startAutomationRun(ctx, auto, in, task, ""); err == nil {
		t.Fatal("missing group did not fail")
	}
	auto.GroupID = ""
	auto.AgentID = "claude"
	status, _, runID, err := srv.startAutomationRun(ctx, auto, in, task, "")
	if err != nil || status != "accepted" || runID == "" {
		t.Fatalf("retry after group failure: status=%q run=%q err=%v", status, runID, err)
	}
}

func TestReviewCommentReadFailureKeepsCursor(t *testing.T) {
	st := reviewStore(t)
	ctx := t.Context()
	reg := testRegistry()
	gh, _ := reg.Get("github")
	reader := &issuePollReader{}
	gh.Reader = reader
	if err := st.UpsertConnection(ctx, &domain.Connection{ID: "conn_gh", Provider: "github", Enabled: true, Status: domain.ConnectionConnected}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertBinding(ctx, &domain.ResourceBinding{
		ID: "bind_gh", WorkspaceID: "ws_default", ConnectionID: "conn_gh",
		Provider: "github", ExternalID: "acme/api", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	item := integration.WorkItem{
		Ref:   domain.WorkRef{Provider: "github", Instance: "acme/api", Type: "issue", ID: "77", Revision: "r1"},
		Title: "Comments", Updated: now,
	}
	reader.items = []integration.WorkItem{item}
	srv := New(config.Config{}, st, nil, hub.New(), reg, testVault(t, st, integration.Credential{Provider: "github", Subject: "conn_gh", AccessToken: "tok"}), slog.New(slog.NewTextHandler(io.Discard, nil)))
	srv.SyncConnections(ctx)
	before, _ := st.GetBindingSyncCursor(ctx, "conn_gh", "bind_gh")
	task, _ := st.GetTask(ctx, store.TaskID(item.Ref))
	reader.items[0].Updated = now.Add(time.Second)
	reader.comments = []integration.Comment{{ID: "c1", Author: "alice", Body: "hello", CreatedAt: now.Add(2 * time.Second)}}
	reader.commentsErr = errors.New("page 2 failed")
	srv.SyncConnections(ctx)
	afterFail, _ := st.GetBindingSyncCursor(ctx, "conn_gh", "bind_gh")
	if afterFail == nil || afterFail.LastError == "" || !afterFail.Cursor.Equal(before.Cursor) {
		t.Fatalf("cursor after comment failure = %+v, before = %v", afterFail, before.Cursor)
	}
	if seen, _ := st.ExternalCommentExists(ctx, "pc_"+task.ID+"_c1"); seen {
		t.Fatal("comment stored despite failed pagination")
	}
	reader.commentsErr = nil
	srv.SyncConnections(ctx)
	after, _ := st.GetBindingSyncCursor(ctx, "conn_gh", "bind_gh")
	if after.LastError != "" || !after.Cursor.After(before.Cursor) {
		t.Fatalf("cursor after retry = %+v", after)
	}
	if seen, _ := st.ExternalCommentExists(ctx, "pc_"+task.ID+"_c1"); !seen {
		t.Fatal("comment not stored after retry")
	}
}

func TestReviewCreatedMarkerSurvivesCommentFailure(t *testing.T) {
	st := reviewStore(t)
	ctx := t.Context()
	reg := testRegistry()
	gh, _ := reg.Get("github")
	reader := &issuePollReader{}
	gh.Reader = reader
	if err := st.UpsertConnection(ctx, &domain.Connection{ID: "conn_gh", Provider: "github", Enabled: true, Status: domain.ConnectionConnected}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertBinding(ctx, &domain.ResourceBinding{
		ID: "bind_gh", WorkspaceID: "ws_default", ConnectionID: "conn_gh",
		Provider: "github", ExternalID: "acme/api", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertAutomation(ctx, &domain.Automation{
		ID: "auto_created_retry", WorkspaceID: "ws_default", Provider: "github", Instance: "acme/api",
		ConnectionID: "conn_gh", AgentID: "claude", TriggerKind: domain.TriggerCreated,
		Prompt: "Created only.", Enabled: true, CreatedAt: time.Now().Add(-time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertAutomation(ctx, &domain.Automation{
		ID: "auto_updated_retry", WorkspaceID: "ws_default", Provider: "github", Instance: "acme/api",
		ConnectionID: "conn_gh", AgentID: "claude", TriggerKind: domain.TriggerUpdated,
		Prompt: "Updated only.", Enabled: true, CreatedAt: time.Now().Add(-time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	srv := New(config.Config{WebhookDebounce: time.Minute}, st, nil, hub.New(), reg, testVault(t, st, integration.Credential{Provider: "github", Subject: "conn_gh", AccessToken: "tok"}), slog.New(slog.NewTextHandler(io.Discard, nil)))
	srv.SyncConnections(ctx) // baseline with no items
	now := time.Now().UTC().Truncate(time.Millisecond)
	reader.items = []integration.WorkItem{{
		Ref:   domain.WorkRef{Provider: "github", Instance: "acme/api", Type: "issue", ID: "88", Revision: "r1"},
		Title: "New issue", Updated: now,
	}}
	reader.commentsErr = errors.New("comments unavailable")
	srv.SyncConnections(ctx)
	if runs, _ := st.ListRuns(ctx, "ws_default", "", 10); len(runs) != 0 {
		t.Fatalf("run started while comments failed: %+v", runs)
	}
	// The issue is edited before the retry: the pending creation must still
	// dispatch as created under its original revision.
	reader.items[0].Ref.Revision = "r2"
	reader.items[0].Title = "Edited while comments were unavailable"
	reader.commentsErr = nil
	srv.SyncConnections(ctx)
	runs, _ := st.ListRuns(ctx, "ws_default", "", 10)
	if len(runs) != 2 {
		t.Fatalf("created automation after comment recovery = %+v", runs)
	}
	byAuto := map[string]*domain.Run{}
	for _, run := range runs {
		byAuto[run.AutomationID] = run
	}
	if run := byAuto["auto_created_retry"]; run == nil || run.Work.Revision != "r1" {
		t.Fatalf("created run revision = %+v, want original r1", run)
	}
	if run := byAuto["auto_updated_retry"]; run == nil || run.Work.Revision != "r2" {
		t.Fatalf("updated run revision = %+v, want current r2", run)
	}
}

func TestReviewStaleAutomationEventDropped(t *testing.T) {
	st := reviewStore(t)
	ctx := t.Context()
	if err := st.UpsertBinding(ctx, &domain.ResourceBinding{
		ID: "bind_a", WorkspaceID: "ws_default", ConnectionID: "conn_a",
		Provider: "github", ExternalID: "acme/api", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertAutomation(ctx, &domain.Automation{
		ID: "auto_stale", WorkspaceID: "ws_default", Provider: "github", Instance: "acme/api",
		ConnectionID: "conn_a", ConnectionInferred: true, AgentID: "claude",
		TriggerKind: domain.TriggerAny, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	task, err := st.EnsureTaskIn(ctx, "ws_default", domain.WorkRef{Provider: "github", Instance: "acme/api", Type: "issue", ID: "5", Revision: "r1"}, domain.Snapshot{Title: "Fix"})
	if err != nil {
		t.Fatal(err)
	}
	// Move the project and automation to conn_b before the predecessor event is
	// admitted.
	if err := st.UpsertBinding(ctx, &domain.ResourceBinding{
		ID: "bind_b", WorkspaceID: "ws_default", ConnectionID: "conn_b",
		Provider: "github", ExternalID: "acme/api", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	srv := New(config.Config{}, st, nil, hub.New(), testRegistry(), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	stale := &domain.Automation{
		ID: "auto_stale", WorkspaceID: "ws_default", Provider: "github", Instance: "acme/api",
		ConnectionID: "conn_a", ConnectionInferred: true, AgentID: "claude",
		TriggerKind: domain.TriggerAny, Enabled: true,
	}
	in := inboundEvent{
		ev:   integration.Event{Kind: "updated", Actor: "alice"},
		work: domain.WorkRef{Provider: "github", Instance: "acme/api", Type: "issue", ID: "5", Revision: "r1"},
		snap: domain.Snapshot{Title: "Fix"}, delivery: "d1",
	}
	status, reason, runID, err := srv.startAutomationRun(ctx, stale, in, task, "")
	if err != nil || status != "dropped" || reason != "CONNECTION_CHANGED" || runID != "" {
		t.Fatalf("stale event: status=%q reason=%q run=%q err=%v", status, reason, runID, err)
	}
	if runs, _ := st.ListRuns(ctx, "ws_default", "", 10); len(runs) != 0 {
		t.Fatalf("stale event created runs: %+v", runs)
	}
	// The atomic admission guard also rejects a stale expected connection.
	if _, err := srv.newTaskRun(ctx, task, "claude", "", "", "main", "", "", "x", taskRunOptions{
		AutomationID: "auto_stale", ExpectedConnectionID: "conn_a", CheckConnection: true,
	}); !errors.Is(err, store.ErrAutomationConnectionChanged) {
		t.Fatalf("stale admission err = %v", err)
	}
	var sessions int
	if err := st.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM agent_sessions WHERE status = 'active'`).Scan(&sessions); err != nil || sessions != 0 {
		t.Fatalf("rejected admission left %d active sessions (err=%v)", sessions, err)
	}
	// An observed empty connection is checked separately from "unchecked".
	if err := st.CreateRunForAutomationConnection(ctx, &domain.Run{
		ID: "run_unpinned", WorkspaceID: "ws_default", AutomationID: "auto_stale",
		Work: domain.WorkRef{Provider: "github", Instance: "acme/api", Type: "issue", ID: "5"}, AgentID: "claude",
	}, "", true, "", ""); !errors.Is(err, store.ErrAutomationConnectionChanged) {
		t.Fatalf("observed-empty admission err = %v", err)
	}
}

func TestReviewPushLinkRequiresVerifiedConnection(t *testing.T) {
	st := reviewStore(t)
	ctx := t.Context()
	for _, conn := range []*domain.Connection{
		{ID: "conn_a", Provider: "github", BaseURL: "https://a.test", Enabled: true, Status: domain.ConnectionConnected},
		{ID: "conn_b", Provider: "github", BaseURL: "https://b.test", Enabled: true, Status: domain.ConnectionConnected},
	} {
		if err := st.UpsertConnection(ctx, conn); err != nil {
			t.Fatal(err)
		}
	}
	// The binding moved to conn_b, while the automation URL is pinned to conn_a.
	if err := st.UpsertBinding(ctx, &domain.ResourceBinding{
		ID: "bind_api", WorkspaceID: "ws_default", ConnectionID: "conn_b", Provider: "github", ExternalID: "acme/api", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertAutomation(ctx, &domain.Automation{
		ID: "auto_old", WorkspaceID: "ws_default", Provider: "github", Instance: "acme/api",
		ConnectionID: "conn_a", AgentID: "claude", TriggerKind: domain.TriggerAny, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	task, err := st.EnsureTaskIn(ctx, "ws_default", domain.WorkRef{Provider: "github", Instance: "acme/api", Type: "issue", ID: "ENG-9"}, domain.Snapshot{Title: "Push"})
	if err != nil {
		t.Fatal(err)
	}
	srv := New(config.Config{}, st, nil, hub.New(), testRegistry(), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	body := `{"ref":"refs/heads/main","repository":{"full_name":"acme/api"},"commits":[{"id":"abc","url":"https://github.com/acme/api/commit/abc","message":"ENG-9 fix","author":{"name":"Alice","username":"alice"}}]}`
	resp, err := http.Post(ts.URL+"/webhooks/github/auto_old", "application/json", bytes.NewBufferString(body))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("push status = %d", resp.StatusCode)
	}
	if links, _ := st.ListTaskCommits(ctx, task.ID); len(links) != 0 {
		t.Fatalf("old connection linked through moved binding: %+v", links)
	}
}

func TestReviewPolledHeldClaimKeepsCursor(t *testing.T) {
	st := reviewStore(t)
	ctx := t.Context()
	reg := testRegistry()
	gh, _ := reg.Get("github")
	reader := &issuePollReader{}
	gh.Reader = reader
	if err := st.UpsertConnection(ctx, &domain.Connection{ID: "conn_gh", Provider: "github", Enabled: true, Status: domain.ConnectionConnected}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertBinding(ctx, &domain.ResourceBinding{
		ID: "bind_gh", WorkspaceID: "ws_default", ConnectionID: "conn_gh",
		Provider: "github", ExternalID: "acme/api", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertAutomation(ctx, &domain.Automation{
		ID: "auto_claim", WorkspaceID: "ws_default", Provider: "github", Instance: "acme/api",
		ConnectionID: "conn_gh", AgentID: "claude", TriggerKind: domain.TriggerAny,
		Prompt: "Run.", Enabled: true, CreatedAt: time.Now().Add(-time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	srv := New(config.Config{WebhookDebounce: time.Minute}, st, nil, hub.New(), reg, testVault(t, st, integration.Credential{Provider: "github", Subject: "conn_gh", AccessToken: "tok"}), slog.New(slog.NewTextHandler(io.Discard, nil)))
	srv.SyncConnections(ctx) // baseline
	now := time.Now().UTC().Truncate(time.Millisecond)
	reader.items = []integration.WorkItem{{
		Ref:   domain.WorkRef{Provider: "github", Instance: "acme/api", Type: "issue", ID: "91", Revision: "r1"},
		Title: "Held claim", Updated: now,
	}}
	// Simulate a webhook that claimed the revision but has not admitted a run.
	claimKey := "auto_claim:event:github:acme/api:issue:91:r1"
	if ok, err := st.ClaimIdempotency(ctx, claimKey, ""); err != nil || !ok {
		t.Fatalf("seed claim: ok=%v err=%v", ok, err)
	}
	srv.SyncConnections(ctx)
	cursor, _ := st.GetBindingSyncCursor(ctx, "conn_gh", "bind_gh")
	if cursor == nil || cursor.LastError == "" || !cursor.Cursor.IsZero() {
		t.Fatalf("cursor after held claim = %+v", cursor)
	}
	if runs, _ := st.ListRuns(ctx, "ws_default", "", 10); len(runs) != 0 {
		t.Fatalf("held claim started runs: %+v", runs)
	}
	// A crashed claimant's unaccepted claim becomes reclaimable after the lease.
	if _, err := st.DB().ExecContext(ctx, `UPDATE idempotency SET created_ms = ? WHERE key = ?`,
		time.Now().Add(-10*time.Minute).UnixMilli(), claimKey); err != nil {
		t.Fatal(err)
	}
	srv.SyncConnections(ctx)
	if runs, _ := st.ListRuns(ctx, "ws_default", "", 10); len(runs) != 1 {
		t.Fatalf("runs after stale claim reclaimed = %+v", runs)
	}
}

func TestReviewPushDedupesAfterBindingCoverage(t *testing.T) {
	st := reviewStore(t)
	ctx := t.Context()
	if err := st.UpsertConnection(ctx, &domain.Connection{ID: "conn_gh", Provider: "github", Enabled: true, Status: domain.ConnectionConnected}); err != nil {
		t.Fatal(err)
	}
	for _, binding := range []*domain.ResourceBinding{
		{ID: "bind_other", WorkspaceID: "ws_default", ConnectionID: "conn_gh", Provider: "github", ExternalID: "acme/other", Enabled: true, CreatedAt: time.Now().Add(-time.Minute)},
		{ID: "bind_api", WorkspaceID: "ws_default", ConnectionID: "conn_gh", Provider: "github", ExternalID: "acme/api", Enabled: true, CreatedAt: time.Now()},
	} {
		if err := st.UpsertBinding(ctx, binding); err != nil {
			t.Fatal(err)
		}
	}
	task, err := st.EnsureTaskIn(ctx, "ws_default", domain.WorkRef{Provider: "github", Instance: "acme/api", Type: "issue", ID: "ENG-7"}, domain.Snapshot{Title: "Fix"})
	if err != nil {
		t.Fatal(err)
	}
	srv := New(config.Config{}, st, nil, hub.New(), testRegistry(), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	body := `{"ref":"refs/heads/main","repository":{"full_name":"acme/api"},"commits":[{"id":"abc","url":"https://github.com/acme/api/commit/abc","message":"ENG-7 fix","author":{"name":"Alice","username":"alice"}}]}`
	resp, err := http.Post(ts.URL+"/webhooks/github/conn_gh", "application/json", bytes.NewBufferString(body))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("push status = %d", resp.StatusCode)
	}
	links, _ := st.ListTaskCommits(ctx, task.ID)
	if len(links) != 1 {
		t.Fatalf("push links = %+v", links)
	}
}
