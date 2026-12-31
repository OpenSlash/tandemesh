package scheduler

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/assistant"
	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestRunsGetTheirWorkspaceEnabledSkills(t *testing.T) {
	st := resumeStore(t)
	ctx := context.Background()
	for _, s := range []*domain.Skill{
		{ID: "skl_on", WorkspaceID: "ws_default", Name: "review", Description: "check diffs", Body: "look", Enabled: true},
		{ID: "skl_off", WorkspaceID: "ws_default", Name: "old", Body: "x", Enabled: false},
	} {
		if err := st.UpsertSkill(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	tools := ToolsForRun(ctx, st, &domain.Run{ID: "run_1", WorkspaceID: "ws_default"}, AssistantAuth{}, time.Now())
	if len(tools.SkillDocs) != 1 || tools.SkillDocs[0].Name != "review" || tools.SkillDocs[0].Body != "look" {
		t.Fatalf("skills = %+v", tools.SkillDocs)
	}
	other := ToolsForRun(ctx, st, &domain.Run{ID: "run_2", WorkspaceID: "ws_other"}, AssistantAuth{}, time.Now())
	if len(other.SkillDocs) != 0 {
		t.Fatalf("another workspace got %+v", other.SkillDocs)
	}
}

// A run gets the document tools, with a token for its own workspace, only
// where that workspace can read connected documents.
func TestRunsGetDocumentToolsWhereDocsAreConnected(t *testing.T) {
	st := resumeStore(t)
	ctx := context.Background()
	auth := AssistantAuth{Key: []byte("k"), User: "me", Docs: func(_ context.Context, ws string) bool { return ws == "ws_docs" }}
	with := ToolsForRun(ctx, st, &domain.Run{ID: "run_1", WorkspaceID: "ws_docs"}, auth, time.Now())
	if len(with.MCPServers) != 1 || with.MCPServers[0].URL != assistant.RunMCPPath {
		t.Fatalf("servers = %+v", with.MCPServers)
	}
	claims, err := assistant.Verify([]byte("k"), strings.TrimPrefix(with.MCPServers[0].Headers["Authorization"], "Bearer "), time.Now())
	if err != nil || claims.Scope != assistant.ScopeRun || !claims.Docs || claims.Workspace != "ws_docs" || claims.RunID != "run_1" {
		t.Fatalf("claims = %+v, %v", claims, err)
	}
	if without := ToolsForRun(ctx, st, &domain.Run{ID: "run_2", WorkspaceID: "ws_default"}, auth, time.Now()); len(without.MCPServers) != 0 {
		t.Fatalf("a workspace without documents got %+v", without.MCPServers)
	}
}

// A task run gets its own tools whether or not documents are connected,
// with a token that reads none.
func TestTaskRunsGetTheirOwnTools(t *testing.T) {
	st := resumeStore(t)
	ctx := context.Background()
	auth := AssistantAuth{Key: []byte("k"), User: "me", Docs: func(context.Context, string) bool { return false }}
	got := ToolsForRun(ctx, st, &domain.Run{ID: "run_1", WorkspaceID: "ws_default", TaskID: "task_1"}, auth, time.Now())
	if len(got.MCPServers) != 1 || got.MCPServers[0].URL != assistant.RunMCPPath {
		t.Fatalf("servers = %+v", got.MCPServers)
	}
	claims, err := assistant.Verify([]byte("k"), strings.TrimPrefix(got.MCPServers[0].Headers["Authorization"], "Bearer "), time.Now())
	if err != nil || claims.Scope != assistant.ScopeRun || claims.Docs || claims.RunID != "run_1" {
		t.Fatalf("claims = %+v, %v", claims, err)
	}
}

// A task run's agent is told how to say it skipped the task or handed it
// back; other runs have no such tool.
func TestTaskPromptsTellHowToReportTheOutcome(t *testing.T) {
	st := resumeStore(t)
	ctx := context.Background()
	if got := PromptForRun(ctx, st, &domain.Run{ID: "run_1", TaskID: "task_1", Prompt: "fix it"}); !strings.HasPrefix(got, "fix it") || !strings.Contains(got, "report_outcome") {
		t.Fatalf("task prompt = %q", got)
	}
	if got := PromptForRun(ctx, st, &domain.Run{ID: "run_2", Prompt: "hello"}); got != "hello" {
		t.Fatalf("chat prompt = %q", got)
	}
	if got := PromptForRun(ctx, st, &domain.Run{ID: "run_3", TaskID: "task_1", Role: "chat", Prompt: "why?"}); got != "why?" {
		t.Fatalf("task chat prompt = %q", got)
	}
}

// A finished attempt overwrites the run's model with the one it reported,
// which is no choice of the user's.
func TestRunModelIsTheOneChosen(t *testing.T) {
	st, ctx, now := resumeStore(t), t.Context(), time.Now().UTC()
	if err := st.UpsertAgent(ctx, &domain.Agent{ID: "ag", WorkspaceID: "ws_default", Name: "Dev", Backend: "codex", Model: "agent-choice", SessionMode: "off", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	sess, err := st.CreateAgentSession(ctx, &domain.AgentSession{WorkspaceID: "ws_default", AgentID: "ag", Model: "session-choice", Mode: "chat", Title: "Hi"})
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		run  domain.Run
		want string
	}{
		"a task":           {domain.Run{ID: "r1"}, "agent-choice"},
		"a session":        {domain.Run{ID: "r2", SessionID: sess.ID}, "session-choice"},
		"a leased session": {domain.Run{ID: "r3", SessionID: "the agent's own", SessionRecordID: sess.ID}, "session-choice"},
	} {
		tc.run.WorkspaceID, tc.run.AgentID, tc.run.Model = "ws_default", "ag", "reported"
		if got := ToolsForRun(ctx, st, &tc.run, AssistantAuth{}, now).Model; got != tc.want {
			t.Errorf("%s: model = %q, want %q", name, got, tc.want)
		}
	}
}

// A group's member says nothing of the task's outcome: the group's flow
// decides it, so the member is neither told nor given the tool.
func TestGroupMembersReportNoOutcome(t *testing.T) {
	st := resumeStore(t)
	ctx := context.Background()
	if err := st.CreateGroupRun(ctx, &domain.GroupRun{WorkspaceID: "ws_default", GroupID: "g", TaskID: "task_1", Status: domain.GroupRunRunning}); err != nil {
		t.Fatal(err)
	}
	run := &domain.Run{ID: "run_1", WorkspaceID: "ws_default", TaskID: "task_1", Prompt: "fix it"}
	if got := PromptForRun(ctx, st, run); got != "fix it" {
		t.Fatalf("prompt = %q", got)
	}
	auth := AssistantAuth{Key: []byte("k"), User: "me", Docs: func(context.Context, string) bool { return false }}
	if got := ToolsForRun(ctx, st, run, auth, time.Now()); len(got.MCPServers) != 0 {
		t.Fatalf("servers = %+v", got.MCPServers)
	}
}
