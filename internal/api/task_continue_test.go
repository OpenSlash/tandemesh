package api

import (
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
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// "Send and start" hands a comment to the task's agent, which goes on in the
// session where it did the earlier work, so it still knows what it found.
func TestCommentStartsTheTaskAgentInItsSession(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	task := mustTask(t, st, "1", "flaky login")
	url := ts.URL + "/api/v1/tasks/" + task.ID + "/comments"

	if code := postStatus(t, url, map[string]any{"body": "look again", "start": true}); code != http.StatusConflict {
		t.Fatalf("no agent yet = %d, want 409", code)
	}
	if err := st.SetTaskAssignee(t.Context(), task.ID, "codex", store.AssignedBy{}); err != nil {
		t.Fatal(err)
	}

	type started struct {
		Comment domain.TaskComment `json:"comment"`
		Run     domain.Run         `json:"run"`
	}
	first := postJSON[started](t, url, map[string]any{"body": "find the cause", "start": true})
	if first.Comment.Body != "find the cause" || first.Run.AgentID != "codex" || first.Run.SessionID == "" ||
		!strings.Contains(first.Run.Prompt, "find the cause") {
		t.Fatalf("first = %+v", first)
	}
	if code := postStatus(t, url, map[string]any{"body": "while it runs", "start": true}); code != http.StatusConflict {
		t.Fatalf("while running = %d, want 409", code)
	}
	if _, err := st.UpdateStatus(t.Context(), first.Run.ID, domain.RunQueued, domain.RunSucceeded, "", ""); err != nil {
		t.Fatal(err)
	}

	next := postJSON[started](t, url, map[string]any{"body": "apply fix 2", "start": true})
	if next.Run.TaskID != task.ID || next.Run.Role != domain.RoleImplementer || next.Run.Work.ID != task.WorkID {
		t.Fatalf("next run is not a run of the task: %+v", next.Run)
	}
	if next.Run.SessionID != first.Run.SessionID || next.Run.Prompt != "apply fix 2" {
		t.Fatalf("next run = session %q prompt %q, want session %q", next.Run.SessionID, next.Run.Prompt, first.Run.SessionID)
	}

	plain := postJSON[domain.TaskComment](t, url, map[string]any{"body": "just a note"})
	if plain.Body != "just a note" {
		t.Fatalf("plain = %+v", plain)
	}
	if runs, _ := st.ListRunsByTask(t.Context(), task.ID); len(runs) != 2 {
		t.Fatalf("runs = %d, want 2", len(runs))
	}
	activity := getJSON[struct {
		Items []taskActivityItem `json:"items"`
	}](t, ts.URL+"/api/v1/tasks/"+task.ID+"/activity?view=milestones")
	comments := 0
	for _, item := range activity.Items {
		if item.Type == "task.comment" {
			comments++
		}
	}
	if comments != 3 {
		t.Fatalf("comments in activity = %d, want 3", comments)
	}
}

// An agent that keeps one session across its tasks still files the
// continued run under the task it was asked from, so the task shows it.
func TestCommentStartFilesTheRunUnderTheTask(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	if err := st.UpsertAgent(t.Context(), &domain.Agent{
		ID: "agt_ctx", WorkspaceID: "ws_default", Name: "ctx", Backend: "codex", SessionMode: "agent",
	}); err != nil {
		t.Fatal(err)
	}
	task := mustTask(t, st, "2", "slow search")
	if err := st.SetTaskAssignee(t.Context(), task.ID, "agt_ctx", store.AssignedBy{}); err != nil {
		t.Fatal(err)
	}
	url := ts.URL + "/api/v1/tasks/" + task.ID + "/comments"
	type started struct {
		Run domain.Run `json:"run"`
	}
	first := postJSON[started](t, url, map[string]any{"body": "find the cause", "start": true})
	if _, err := st.UpdateStatus(t.Context(), first.Run.ID, domain.RunQueued, domain.RunSucceeded, "", ""); err != nil {
		t.Fatal(err)
	}
	next := postJSON[started](t, url, map[string]any{"body": "check the timeout", "start": true})
	if next.Run.SessionID != first.Run.SessionID || next.Run.TaskID != task.ID {
		t.Fatalf("next run = session %q task %q, want session %q task %q",
			next.Run.SessionID, next.Run.TaskID, first.Run.SessionID, task.ID)
	}
}

// A reply on a platform task can go to the platform and start the agent in
// one step; it is posted there and not kept as a Tandemesh comment.
func TestCommentPostsToThePlatformAndStarts(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "platform.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	reg := integration.NewRegistry()
	if err := reg.Register(&integration.Integration{Manifest: integration.Manifest{ID: "github", Kind: integration.KindTask}, Work: &labelRecorder{}}); err != nil {
		t.Fatal(err)
	}
	srv := New(config.Config{}, st, nil, hub.New(), reg, testVault(t, st), slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	task, err := st.EnsureTaskIn(t.Context(), "ws_default", domain.WorkRef{
		Provider: "github", Instance: "acme/api", Type: "issue", ID: "9",
	}, domain.Snapshot{Title: "slow search"})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetTaskAssignee(t.Context(), task.ID, "codex", store.AssignedBy{}); err != nil {
		t.Fatal(err)
	}

	out := postJSON[struct {
		PlatformComment domain.ExternalComment `json:"platformComment"`
		Run             domain.Run             `json:"run"`
	}](t, ts.URL+"/api/v1/tasks/"+task.ID+"/comments", map[string]any{"body": "check the timeout", "start": true, "platform": true})
	if out.PlatformComment.Body != "check the timeout" || out.PlatformComment.Direction != "outbound" || out.Run.TaskID != task.ID {
		t.Fatalf("out = %+v", out)
	}
	if local, _ := st.ListTaskComments(t.Context(), task.ID); len(local) != 0 {
		t.Fatalf("kept as a Tandemesh comment too: %+v", local)
	}
}

// Mentioning an agent hands the comment to that agent, not the task's own.
func TestCommentGoesToTheMentionedAgent(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	task := mustTask(t, st, "2", "slow search")
	if err := st.SetTaskAssignee(t.Context(), task.ID, "codex", store.AssignedBy{}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertAgent(t.Context(), &domain.Agent{ID: "agt_review", WorkspaceID: "ws_default", Name: "reviewer", Backend: "mock"}); err != nil {
		t.Fatal(err)
	}
	url := ts.URL + "/api/v1/tasks/" + task.ID + "/comments"
	if code := postStatus(t, url, map[string]any{"body": "@ghost look", "start": true, "agentId": "agt_ghost"}); code != http.StatusBadRequest {
		t.Fatalf("unknown agent = %d, want 400", code)
	}
	got := postJSON[struct {
		Run domain.Run `json:"run"`
	}](t, url, map[string]any{"body": "@reviewer check it", "start": true, "agentId": "agt_review"})
	if got.Run.AgentID != "agt_review" {
		t.Fatalf("run agent = %q, want the mentioned one", got.Run.AgentID)
	}
}
