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

func TestWebhookProjectionKeepsKnownFields(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "projection.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := t.Context()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	work := domain.WorkRef{Provider: "jira", Instance: "https://acme.atlassian.net", Type: "issue", ID: "ENG-1"}
	task, err := st.EnsureTaskIn(ctx, "ws_default", work, domain.Snapshot{
		Title: "Fix login", Author: "alice", Assignee: "alice",
		Status: "In Progress", StatusGroup: "started",
	})
	if err != nil || task == nil {
		t.Fatalf("ensure task: %+v %v", task, err)
	}
	if err := st.ReplaceTaskFields(ctx, task.ID, "jira", map[string][]string{
		"priority":     {"High"},
		"Story Points": {"5"},
	}); err != nil {
		t.Fatal(err)
	}
	srv := New(config.Config{}, st, nil, hub.New(), testRegistry(), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	// A comment/update webhook carries no assignee, state or custom fields.
	in := inboundEvent{
		ev: integration.Event{
			Kind: "jira:issue_updated", Fields: map[string][]string{"priority": {"Low"}},
		},
		work: work,
		snap: domain.Snapshot{Title: "Fix login", Body: "Updated body"},
	}
	srv.projectEventTask(ctx, "ws_default", in, nil, "platform")
	got, err := st.GetTask(ctx, task.ID)
	if err != nil || got == nil {
		t.Fatalf("get task: %+v %v", got, err)
	}
	if got.Assignee != "alice" || got.PlatformState != "In Progress" || got.PlatformStateGroup != "started" {
		t.Fatalf("snapshot was cleared: %+v", got)
	}
	fields, err := st.ListTaskFields(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]string{}
	for _, field := range fields {
		values[field.Key] = field.Value
	}
	if values["priority"] != "Low" || values["Story Points"] != "5" {
		t.Fatalf("fields = %+v", values)
	}
}

func TestWebhookProjectionDescription(t *testing.T) {
	for _, tc := range []struct {
		name string
		omit bool
		body string
		want string
	}{
		{"left out keeps the stored one", true, "", "Steps to reproduce"},
		{"cleared on the platform", false, "", ""},
		{"changed on the platform", false, "New steps", "New steps"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			st, err := store.Open(filepath.Join(t.TempDir(), "projection.db"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = st.Close() })
			if err := st.Migrate(ctx); err != nil {
				t.Fatal(err)
			}
			work := domain.WorkRef{Provider: "linear", Instance: "ENG", Type: "issue", ID: "ENG-1"}
			task, err := st.EnsureTaskIn(ctx, "ws_default", work, domain.Snapshot{Title: "Fix login", Body: "Steps to reproduce"})
			if err != nil {
				t.Fatal(err)
			}
			srv := New(config.Config{}, st, nil, hub.New(), testRegistry(), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
			srv.projectEventTask(ctx, "ws_default", inboundEvent{
				ev:   integration.Event{Kind: "comment", BodyOmitted: tc.omit},
				work: work, snap: domain.Snapshot{Title: "Fix login", Body: tc.body},
			}, nil, "platform")
			got, err := st.GetTask(ctx, task.ID)
			if err != nil || got.Body != tc.want {
				t.Fatalf("body = %q err=%v, want %q", got.Body, err, tc.want)
			}
		})
	}
}
