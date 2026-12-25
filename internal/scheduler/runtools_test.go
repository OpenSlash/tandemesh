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

// A task run gets the document tools, with a token for its own workspace,
// only where that workspace can read connected documents.
func TestRunsGetDocumentToolsWhereDocsAreConnected(t *testing.T) {
	st := resumeStore(t)
	ctx := context.Background()
	auth := AssistantAuth{Key: []byte("k"), User: "me", Docs: func(_ context.Context, ws string) bool { return ws == "ws_docs" }}
	with := ToolsForRun(ctx, st, &domain.Run{ID: "run_1", WorkspaceID: "ws_docs"}, auth, time.Now())
	if len(with.MCPServers) != 1 || with.MCPServers[0].URL != assistant.DocsMCPPath {
		t.Fatalf("servers = %+v", with.MCPServers)
	}
	claims, err := assistant.Verify([]byte("k"), strings.TrimPrefix(with.MCPServers[0].Headers["Authorization"], "Bearer "), time.Now())
	if err != nil || claims.Scope != assistant.ScopeDocs || claims.Workspace != "ws_docs" {
		t.Fatalf("claims = %+v, %v", claims, err)
	}
	if without := ToolsForRun(ctx, st, &domain.Run{ID: "run_2", WorkspaceID: "ws_default"}, auth, time.Now()); len(without.MCPServers) != 0 {
		t.Fatalf("a workspace without documents got %+v", without.MCPServers)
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
	for want, run := range map[string]*domain.Run{
		"agent-choice":   {ID: "r1", WorkspaceID: "ws_default", AgentID: "ag", Model: "reported"},
		"session-choice": {ID: "r2", WorkspaceID: "ws_default", AgentID: "ag", SessionID: sess.ID, Model: "reported"},
	} {
		if got := ToolsForRun(ctx, st, run, AssistantAuth{}, now).Model; got != want {
			t.Errorf("model = %q, want %q", got, want)
		}
	}
}
