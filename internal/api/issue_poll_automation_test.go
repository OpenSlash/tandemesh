package api

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/store"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

type issuePollReader struct {
	items       []integration.WorkItem
	comments    []integration.Comment
	commentsErr error
}

func (r *issuePollReader) ListAssigned(context.Context, integration.Credential, integration.ListOptions) ([]integration.WorkItem, error) {
	return append([]integration.WorkItem(nil), r.items...), nil
}

func (r *issuePollReader) ListComments(context.Context, integration.Credential, domain.WorkRef) ([]integration.Comment, error) {
	if r.commentsErr != nil {
		return nil, r.commentsErr
	}
	return append([]integration.Comment(nil), r.comments...), nil
}

func TestIssuePollingRunsAutomationsFromBaseline(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "poll-auto.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := t.Context()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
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
		ID: "auto_poll", WorkspaceID: "ws_default", Provider: "github", Instance: "acme/api",
		ConnectionID: "conn_gh", AgentID: "claude", TriggerKind: domain.TriggerLabel,
		TriggerValue: "agent:fix", Prompt: "Polled prompt.", Enabled: true,
	}
	if err := st.UpsertAutomation(ctx, auto); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	item := integration.WorkItem{
		Ref:   domain.WorkRef{Provider: "github", Instance: "acme/api", Type: "issue", ID: "11", Revision: "r1"},
		Title: "first", Labels: []string{"agent:fix"}, Updated: now,
	}
	reader.items = []integration.WorkItem{item}
	srv := New(config.Config{}, st, nil, hub.New(), reg, testVault(t, st, integration.Credential{Provider: "github", Subject: "conn_gh", AccessToken: "tok"}), slog.New(slog.NewTextHandler(io.Discard, nil)))

	// The first pass establishes a baseline and must not act on history.
	srv.SyncConnections(ctx)
	if runs, _ := st.ListRuns(ctx, "ws_default", "", 10); len(runs) != 0 {
		t.Fatalf("baseline started %d runs", len(runs))
	}
	item.Ref.Revision = "r2"
	item.Title = "updated"
	item.Updated = now.Add(time.Second)
	reader.items = []integration.WorkItem{item}
	srv.SyncConnections(ctx)
	runs, _ := st.ListRuns(ctx, "ws_default", "", 10)
	if len(runs) != 1 || runs[0].AutomationID != auto.ID || runs[0].TaskID == "" {
		t.Fatalf("runs = %+v", runs)
	}
	if !strings.Contains(runs[0].Prompt, "Polled prompt.") || !strings.Contains(runs[0].Prompt, "updated") {
		t.Fatalf("prompt = %q", runs[0].Prompt)
	}
	// A new revision with the same content, such as the comment a run
	// writes back when it ends, is no update: it must not start the next run.
	if _, err := st.UpdateStatus(ctx, runs[0].ID, runs[0].Status, domain.RunSucceeded, "", ""); err != nil {
		t.Fatal(err)
	}
	item.Ref.Revision = "r3"
	item.Updated = now.Add(1500 * time.Millisecond)
	reader.items = []integration.WorkItem{item}
	srv.SyncConnections(ctx)
	if again, _ := st.ListRuns(ctx, "ws_default", "", 10); len(again) != 1 {
		t.Fatalf("a revision-only change started a run: %d runs", len(again))
	}
	// Keeping an image that sync used to drop changes the stored body, but not
	// what the issue says: it must not start a run either.
	item.Ref.Revision = "r4"
	item.Body = "![image](asset:7f0c)"
	item.Updated = now.Add(1700 * time.Millisecond)
	reader.items = []integration.WorkItem{item}
	srv.SyncConnections(ctx)
	if again, _ := st.ListRuns(ctx, "ws_default", "", 10); len(again) != 1 {
		t.Fatalf("a kept image started a run: %d runs", len(again))
	}
	// The state Tandemesh wrote back is no one's update either: as one, a
	// status change from a run would start the next run.
	written := &domain.Writeback{ID: "wb_state", RunID: "status:x", Provider: "github", Action: "transition",
		Work: item.Ref, URL: "state_doing", Kind: "transition", NextAt: now}
	if err := st.EnqueueWriteback(ctx, written); err != nil {
		t.Fatal(err)
	}
	if err := st.CompleteWriteback(ctx, written.ID); err != nil {
		t.Fatal(err)
	}
	item.Ref.Revision = "r5"
	item.Status, item.StatusID = "In Progress", "state_doing"
	item.Updated = now.Add(1800 * time.Millisecond)
	reader.items = []integration.WorkItem{item}
	srv.SyncConnections(ctx)
	if again, _ := st.ListRuns(ctx, "ws_default", "", 10); len(again) != 1 {
		t.Fatalf("a state Tandemesh wrote started a run: %d runs", len(again))
	}
	// A new item after the baseline is a created event and also runs.
	fresh := integration.WorkItem{
		Ref:   domain.WorkRef{Provider: "github", Instance: "acme/api", Type: "issue", ID: "12", Revision: "r1"},
		Title: "second", Labels: []string{"agent:fix"}, Updated: now.Add(2 * time.Second),
	}
	reader.items = append(reader.items, fresh)
	srv.SyncConnections(ctx)
	runs, _ = st.ListRuns(ctx, "ws_default", "", 10)
	if len(runs) != 2 {
		t.Fatalf("after new item runs = %+v", runs)
	}
}

func TestCommentPollingRunsCommentAutomations(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "poll-comment.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := t.Context()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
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
		ID: "auto_comment", WorkspaceID: "ws_default", Provider: "github", Instance: "acme/api",
		ConnectionID: "conn_gh", AgentID: "claude", TriggerKind: domain.TriggerComment,
		TriggerValue: "/run", Writeback: map[string]any{"commentUsers": "alice"},
		Prompt: "Comment prompt.", Enabled: true, CreatedAt: time.Now().Add(-time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	reader.items = []integration.WorkItem{{
		Ref:   domain.WorkRef{Provider: "github", Instance: "acme/api", Type: "issue", ID: "11", Revision: "r1"},
		Title: "issue", Updated: now,
	}}
	srv := New(config.Config{}, st, nil, hub.New(), reg, testVault(t, st, integration.Credential{Provider: "github", Subject: "conn_gh", AccessToken: "tok"}), slog.New(slog.NewTextHandler(io.Discard, nil)))
	srv.SyncConnections(ctx)
	if runs, _ := st.ListRuns(ctx, "ws_default", "", 10); len(runs) != 0 {
		t.Fatalf("baseline started %d runs", len(runs))
	}
	reader.comments = []integration.Comment{{ID: "c1", Author: "alice", Body: "/run deploy", CreatedAt: time.Now().UTC().Add(time.Second)}}
	srv.SyncConnections(ctx)
	runs, _ := st.ListRuns(ctx, "ws_default", "", 10)
	if len(runs) != 1 || runs[0].AutomationID != "auto_comment" {
		t.Fatalf("comment runs = %+v", runs)
	}
	if !strings.Contains(runs[0].Prompt, "Comment from github work item") || !strings.Contains(runs[0].Prompt, "/run deploy") {
		t.Fatalf("prompt = %q", runs[0].Prompt)
	}
	// The same comment is not dispatched again on the next poll.
	srv.SyncConnections(ctx)
	if runs, _ := st.ListRuns(ctx, "ws_default", "", 10); len(runs) != 1 {
		t.Fatalf("duplicate comment runs = %+v", runs)
	}
}
