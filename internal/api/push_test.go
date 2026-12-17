package api

import (
	"io"
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/store"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func TestLinkPushEvent(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "push.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := t.Context()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	task, err := st.EnsureTaskIn(ctx, "ws_default", domain.WorkRef{
		Provider: "github", Instance: "acme/api", Type: "issue", ID: "ENG-7",
	}, domain.Snapshot{Title: "Fix"})
	if err != nil {
		t.Fatal(err)
	}
	binding := &domain.ResourceBinding{
		ID: "bind_gh", WorkspaceID: "ws_default", Provider: "github",
		ExternalID: "acme/api", Enabled: true,
	}
	if err := st.UpsertBinding(ctx, binding); err != nil {
		t.Fatal(err)
	}
	s := &Server{store: st, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	push := &integration.PushEvent{Ref: "refs/heads/main", Repo: "acme/api", Commits: []integration.PushCommit{
		{ID: "abc", URL: "https://github.com/acme/api/commit/abc", Message: "ENG-7 fix", Author: "alice"},
	}}
	if linked := s.linkPushEvent(ctx, "github", push, binding); linked != 1 {
		t.Fatalf("linked = %d", linked)
	}
	links, err := st.ListTaskCommits(ctx, task.ID)
	if err != nil || len(links) != 1 || links[0].SHA != "abc" || links[0].Provider != "github" {
		t.Fatalf("links = %+v err=%v", links, err)
	}
}
