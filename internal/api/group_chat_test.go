package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// A chat opened from a group's card is with its lead, knows the team, does
// what it is asked, and hands its outcome to the group once.
func TestGroupChatHandsItsWorkToTheGroup(t *testing.T) {
	ts, st, _ := newGroupTestServer(t)
	ctx := t.Context()
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"}, [2]string{"codex", "implementer"})

	sess := postJSON[domain.AgentSession](t, ts.URL+"/api/v1/groups/"+group.ID+"/chat", map[string]any{"repo": "acme/api"})
	if sess.AgentID != "claude" || sess.GroupID != group.ID || sess.TaskID != "" || sess.Repo != "acme/api" {
		t.Fatalf("session = %+v", sess)
	}
	other := postJSON[domain.AgentSession](t, ts.URL+"/api/v1/groups/"+group.ID+"/chat", map[string]any{})
	if other.ID == sess.ID {
		t.Fatal("each chat from the card is a new one")
	}
	if reused, _ := st.FindReusableAgentSessionForRepo(ctx, "ws_default", "", "claude", "acme/api"); reused != nil {
		t.Fatalf("group chat reused for the lead's own work: %+v", reused)
	}
	run := postJSON[domain.Run](t, ts.URL+"/api/v1/sessions/"+sess.ID+"/runs", map[string]any{"prompt": "Look into slow exports."})
	first, _ := st.GetRun(ctx, run.ID)
	for _, want := range []string{`team "Launch crew"`, "hand the outcome to the team", "Look into slow exports."} {
		if !strings.Contains(first.Prompt, want) {
			t.Fatalf("first message lacks %q: %q", want, first.Prompt)
		}
	}
	if strings.Contains(first.Prompt, "Do not change files") {
		t.Fatalf("a group chat may change files: %q", first.Prompt)
	}
	finishRun(t, st, run.ID, domain.RunSucceeded, "Stream the rows instead of buffering them.")

	out := postJSON[handOffResponse](t, ts.URL+"/api/v1/sessions/"+sess.ID+"/handoff", map[string]any{
		"title": "Stream CSV exports", "body": "Goal: exports start at once.",
	})
	task, _ := st.GetTask(ctx, out.Task.ID)
	if task.Title != "Stream CSV exports" || task.Body != "Goal: exports start at once." || task.Origin != "local" || task.AssigneeGroupID != group.ID {
		t.Fatalf("task = %+v", task)
	}
	if out.GroupRun.Status != domain.GroupRunRunning || out.GroupRun.TaskID != task.ID || out.GroupRun.Repo != "acme/api" {
		t.Fatalf("group run = %+v", out.GroupRun)
	}
	tied, _ := st.GetAgentSession(ctx, sess.ID)
	if tied.TaskID != task.ID || tied.GroupRunID != out.GroupRun.ID {
		t.Fatalf("chat after handoff = %+v", tied)
	}
	next := postJSON[domain.Run](t, ts.URL+"/api/v1/sessions/"+sess.ID+"/runs", map[string]any{"prompt": "Who does it?"})
	got, _ := st.GetRun(ctx, next.ID)
	if !strings.Contains(got.Prompt, `the task "Stream CSV exports"`) || !strings.HasSuffix(got.Prompt, "Who does it?") {
		t.Fatalf("message after handoff = %q", got.Prompt)
	}
	if code := postStatus(t, ts.URL+"/api/v1/sessions/"+sess.ID+"/handoff", map[string]any{"title": "Again"}); code != http.StatusConflict {
		t.Fatalf("second handoff = %d", code)
	}
}

func TestGroupChatNeedsMembersAndAGroup(t *testing.T) {
	ts, _, _ := newGroupTestServer(t)
	group := groupWithMembers(t, ts.URL)
	if code := postStatus(t, ts.URL+"/api/v1/groups/"+group.ID+"/chat", map[string]any{}); code != http.StatusConflict {
		t.Fatalf("chat with an empty group = %d", code)
	}
	plain := postJSON[domain.AgentSession](t, ts.URL+"/api/v1/sessions", map[string]any{"agentId": "claude"})
	if code := postStatus(t, ts.URL+"/api/v1/sessions/"+plain.ID+"/handoff", map[string]any{"title": "x"}); code != http.StatusConflict {
		t.Fatalf("handoff from a plain chat = %d", code)
	}
}
