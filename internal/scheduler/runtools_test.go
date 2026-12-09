package scheduler

import (
	"context"
	"testing"
	"time"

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
