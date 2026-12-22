package api

import (
	"io"
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/store"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func TestIssueEventDedupesWebhookAndPollByRevision(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "dedupe.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := t.Context()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	work := domain.WorkRef{Provider: "github", Instance: "acme/api", Type: "issue", ID: "7", Revision: "r1"}
	task, err := st.EnsureTaskIn(ctx, "ws_default", work, domain.Snapshot{Title: "Issue"})
	if err != nil || task == nil {
		t.Fatalf("ensure task: %+v %v", task, err)
	}
	auto := &domain.Automation{ID: "auto", WorkspaceID: "ws_default", Provider: "github", Instance: "acme/api", AgentID: "claude", TriggerKind: domain.TriggerAny, Enabled: true}
	srv := New(config.Config{WebhookDebounce: 0}, st, nil, hub.New(), testRegistry(), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	in := inboundEvent{
		ev:       integration.Event{Kind: "labeled", Labels: []string{"agent:fix"}},
		work:     work,
		snap:     domain.Snapshot{Title: "Issue"},
		delivery: "github-delivery-1",
	}
	if status, _, id, err := srv.startAutomationRun(ctx, auto, in, task, ""); err != nil || id == "" || status != "accepted" {
		t.Fatalf("first: status=%q id=%q err=%v", status, id, err)
	}
	in.delivery = "poll-issue:task:created"
	if status, _, id, err := srv.startAutomationRun(ctx, auto, in, task, ""); err != nil || id != "" || status != "deduped" {
		t.Fatalf("same revision: status=%q id=%q err=%v", status, id, err)
	}
	in.work.Revision = "r2"
	in.delivery = "github-delivery-2"
	if status, _, id, err := srv.startAutomationRun(ctx, auto, in, task, ""); err != nil || id == "" || status != "accepted" {
		t.Fatalf("new revision: status=%q id=%q err=%v", status, id, err)
	}
	runs, _ := st.ListRuns(ctx, "ws_default", "", 10)
	if len(runs) != 2 {
		t.Fatalf("runs = %d", len(runs))
	}
}

func TestCommentEventDedupesByCommentID(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "comment-dedupe.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := t.Context()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	work := domain.WorkRef{Provider: "github", Instance: "acme/api", Type: "issue", ID: "7", Revision: "r1"}
	task, err := st.EnsureTaskIn(ctx, "ws_default", work, domain.Snapshot{Title: "Issue"})
	if err != nil || task == nil {
		t.Fatalf("ensure task: %+v %v", task, err)
	}
	auto := &domain.Automation{ID: "auto", WorkspaceID: "ws_default", Provider: "github", Instance: "acme/api", AgentID: "claude", TriggerKind: domain.TriggerComment, TriggerValue: "/run", Enabled: true}
	srv := New(config.Config{WebhookDebounce: 0}, st, nil, hub.New(), testRegistry(), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	in := inboundEvent{
		ev:       integration.Event{Kind: "comment", CommentID: "c1", Text: "/run deploy", Actor: "alice"},
		work:     work,
		snap:     domain.Snapshot{Title: "Issue"},
		delivery: "github-delivery-1",
	}
	if status, _, id, err := srv.startAutomationRun(ctx, auto, in, task, ""); err != nil || id == "" || status != "accepted" {
		t.Fatalf("webhook: status=%q id=%q err=%v", status, id, err)
	}
	in.polledComment = true
	in.delivery = "poll-comment:github:" + task.ID + ":c1"
	if status, _, id, err := srv.startAutomationRun(ctx, auto, in, task, ""); err != nil || id != "" || status != "deduped" {
		t.Fatalf("poll: status=%q id=%q err=%v", status, id, err)
	}
	runs, _ := st.ListRuns(ctx, "ws_default", "", 10)
	if len(runs) != 1 {
		t.Fatalf("runs = %d", len(runs))
	}
}

func TestEventAutomationSkipsItemsFailingTheCheck(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "skip.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := t.Context()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	auto := &domain.Automation{ID: "auto", WorkspaceID: "ws_default", Provider: "github", Instance: "acme/api", AgentID: "claude",
		TriggerKind: domain.TriggerAny, Enabled: true, Skip: domain.Skip{Words: []string{"video editor"}}}
	if err := st.UpsertAutomation(ctx, auto); err != nil {
		t.Fatal(err)
	}
	stored, err := st.GetAutomation(ctx, auto.ID)
	if err != nil || len(stored.Skip.Words) != 1 {
		t.Fatalf("stored skip = %+v %v", stored, err)
	}
	srv := New(config.Config{WebhookDebounce: 0}, st, nil, hub.New(), testRegistry(), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	work := domain.WorkRef{Provider: "github", Instance: "acme/api", Type: "issue", ID: "8", Revision: "r1"}
	snap := domain.Snapshot{Title: "Video editor: crop fails"}
	task, err := st.EnsureTaskIn(ctx, "ws_default", work, snap)
	if err != nil {
		t.Fatal(err)
	}
	in := inboundEvent{ev: integration.Event{Kind: "opened"}, work: work, snap: snap, delivery: "d1"}
	status, reason, id, err := srv.startAutomationRun(ctx, stored, in, task, "")
	if err != nil || id != "" || status != "dropped" || reason != `SKIP_CHECK: word "video editor"` {
		t.Fatalf("status=%q reason=%q id=%q err=%v", status, reason, id, err)
	}
}
