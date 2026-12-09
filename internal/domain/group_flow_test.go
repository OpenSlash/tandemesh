package domain

import (
	"strings"
	"testing"
)

func TestDefaultGroupFlowIsValid(t *testing.T) {
	members := map[string]string{"lead": RoleLead, "dev": RoleImplementer, "rev": RoleReviewer}
	if errs := DefaultGroupFlow(3, true).Validate(members); len(errs) > 0 {
		t.Fatalf("default flow: %v", errs)
	}
	if errs := DefaultGroupFlow(2, false).Validate(map[string]string{"lead": RoleLead, "dev": ""}); len(errs) > 0 {
		t.Fatalf("default flow without reviewer: %v", errs)
	}
	if errs := DefaultGroupFlow(1, false).Validate(map[string]string{"lead": RoleLead}); len(errs) > 0 {
		t.Fatalf("one-member flow: %v", errs)
	}
}

func TestGroupFlowValidation(t *testing.T) {
	members := map[string]string{"lead": RoleLead, "dev": RoleImplementer, "rev": RoleReviewer}
	plan := GroupStep{ID: "plan", Kind: StepPlan}
	confirm := GroupStep{ID: "confirm", Kind: StepConfirm, When: []string{GroupKindFeature}}
	work := GroupStep{ID: "work", Kind: StepWork}
	review := GroupStep{ID: "review", Kind: StepReview}
	tests := []struct {
		name  string
		steps []GroupStep
		want  string
	}{
		{"empty", nil, "no steps"},
		{"no work", []GroupStep{plan}, "no work step"},
		{"plan not first", []GroupStep{work, plan}, "must be the first step"},
		{"two plans", []GroupStep{plan, {ID: "p2", Kind: StepPlan}, confirm, work}, "second plan"},
		{"repeated id", []GroupStep{plan, confirm, {ID: "plan", Kind: StepWork}}, "repeats the id"},
		{"unknown kind", []GroupStep{plan, confirm, work, {ID: "x", Kind: "deploy"}}, "unknown kind"},
		{"unknown task kind", []GroupStep{plan, confirm, {ID: "w", Kind: StepWork, When: []string{"chore"}}, work}, "unknown task kind"},
		{"when without plan", []GroupStep{{ID: "w", Kind: StepWork, AgentID: "dev", When: []string{GroupKindBug}}}, "no plan step before it"},
		{"stranger", []GroupStep{plan, confirm, {ID: "w", Kind: StepWork, AgentID: "ghost"}}, "not in the group"},
		{"agent confirms", []GroupStep{plan, {ID: "c", Kind: StepConfirm, AgentID: "dev"}, work}, "person's decision"},
		{"review first", []GroupStep{plan, confirm, review, work}, "no work step before it to review"},
		{"implementer reviews", []GroupStep{plan, confirm, work, {ID: "r", Kind: StepReview, AgentID: "dev"}}, "not a reviewer"},
		{"too many rounds", []GroupStep{plan, confirm, work, {ID: "r", Kind: StepReview, MaxRounds: 9}}, "rounds"},
		{"feature unconfirmed", []GroupStep{plan, work}, "before a person confirms"},
		{"bug never worked", []GroupStep{plan, confirm, {ID: "w", Kind: StepWork, When: []string{GroupKindFeature}}}, "bug tasks reach no work step"},
		{"prompt on planned work", []GroupStep{plan, confirm, {ID: "w", Kind: StepWork, Prompt: "write tests"}}, "only a work step with its own agent"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errs := GroupFlow{Steps: tt.steps}.Validate(members)
			if !strings.Contains(strings.Join(errs, "\n"), tt.want) {
				t.Fatalf("errors %q do not mention %q", errs, tt.want)
			}
		})
	}
}

func TestReviewNeedsAReviewer(t *testing.T) {
	flow := GroupFlow{Steps: []GroupStep{{ID: "p", Kind: StepPlan}, {ID: "c", Kind: StepConfirm, When: []string{GroupKindFeature}}, {ID: "w", Kind: StepWork}, {ID: "r", Kind: StepReview}}}
	errs := flow.Validate(map[string]string{"lead": RoleLead, "dev": RoleImplementer})
	if !strings.Contains(strings.Join(errs, "\n"), "no reviewer") {
		t.Fatalf("errors = %v", errs)
	}
}

func TestTestsFirstFlowIsValid(t *testing.T) {
	members := map[string]string{"lead": RoleLead, "dev": RoleImplementer, "rev": RoleReviewer}
	flow := GroupFlow{Steps: []GroupStep{
		{Kind: StepPlan},
		{Kind: StepConfirm, When: []string{GroupKindFeature}},
		{Kind: StepWork, AgentID: "dev", Prompt: "Write a failing test first.", When: []string{GroupKindBug}},
		{Kind: StepWork, When: []string{GroupKindBug, GroupKindFeature}},
		{Kind: StepReview, When: []string{GroupKindBug, GroupKindFeature}, MaxRounds: 2},
		{Kind: StepSummary},
	}}
	flow.Normalize()
	if flow.Steps[2].ID != "work-3" || flow.Steps[3].ID != "work-4" {
		t.Fatalf("ids = %+v", flow.Steps)
	}
	if errs := flow.Validate(members); len(errs) > 0 {
		t.Fatalf("errors = %v", errs)
	}
}
