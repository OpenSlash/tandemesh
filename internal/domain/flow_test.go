package domain

import (
	"reflect"
	"strings"
	"testing"
)

// groupFlows are the group flows a converted flow must keep: the defaults
// and flows people wrote.
func groupFlows() map[string]GroupFlow {
	testsFirst := GroupFlow{Steps: []GroupStep{
		{Kind: StepPlan},
		{Kind: StepConfirm, When: []string{GroupKindFeature}},
		{Kind: StepWork, AgentID: "dev", Prompt: "Write a failing test first.", When: []string{GroupKindBug}},
		{Kind: StepWork, When: []string{GroupKindBug, GroupKindFeature}},
		{Kind: StepReview, AgentID: "rev", When: []string{GroupKindBug, GroupKindFeature}, MaxRounds: 2},
		{Kind: StepSummary, AgentID: "dev"},
	}}
	testsFirst.Normalize()
	return map[string]GroupFlow{
		"default":         DefaultGroupFlow(3, true),
		"no reviewer":     DefaultGroupFlow(2, false),
		"one member":      DefaultGroupFlow(1, false),
		"tests first":     testsFirst,
		"work and review": {Steps: []GroupStep{{ID: "w", Kind: StepWork, AgentID: "dev", Prompt: "Fix it."}, {ID: "r", Kind: StepReview, AgentID: "rev"}}},
		"named publish":   {Steps: []GroupStep{{ID: "publish", Kind: StepWork}}},
	}
}

func TestGroupFlowConvertsBackUnchanged(t *testing.T) {
	for name, group := range groupFlows() {
		t.Run(name, func(t *testing.T) {
			flow := group.Flow()
			if errs := flow.Validate(); len(errs) > 0 {
				t.Fatalf("converted flow is not valid: %v", errs)
			}
			if last := flow.Steps[len(flow.Steps)-1]; last.Kind != FlowPublish {
				t.Fatalf("converted flow does not end by publishing: %+v", last)
			}
			back, ok := flow.GroupFlow()
			if !ok || !reflect.DeepEqual(back, group) {
				t.Fatalf("converted back to %+v, want %+v", back, group)
			}
		})
	}
}

func TestGroupStepsBecomeGenericSteps(t *testing.T) {
	flow := DefaultGroupFlow(3, true).Flow()
	want := []FlowStep{
		{ID: "plan", Kind: FlowAgent, Slot: SlotLead, Access: AccessRead, Result: ResultParts, Labels: GroupKinds, Ends: []string{GroupKindInvestigate}},
		{ID: "confirm", Kind: FlowPerson, When: []string{GroupKindFeature}, Back: "plan"},
		{ID: "work", Kind: FlowAgent},
		{ID: "review", Kind: FlowAgent, Slot: SlotReviewer, Access: AccessRead, Result: ResultVerdict, Rounds: DefaultReviewRounds},
		{ID: "summary", Kind: FlowAgent, Slot: SlotLead, Access: AccessRead, Result: ResultGather},
		{ID: "publish", Kind: FlowPublish, PullRequest: true, Comment: true},
	}
	if !reflect.DeepEqual(flow.Steps, want) {
		t.Fatalf("steps = %+v", flow.Steps)
	}
}

func TestFlowValidation(t *testing.T) {
	work := FlowStep{ID: "work", Kind: FlowAgent, Slot: "implementer"}
	check := FlowStep{ID: "check", Kind: FlowAgent, Slot: "reviewer", Access: AccessRead, Result: ResultVerdict}
	sort := FlowStep{ID: "sort", Kind: FlowAgent, Slot: "lead", Result: ResultParts, Labels: []string{"bug", "question"}}
	publish := FlowStep{ID: "publish", Kind: FlowPublish}
	tests := []struct {
		name  string
		steps []FlowStep
		want  string
	}{
		{"empty", nil, "no steps"},
		{"no agent", []FlowStep{publish}, "no agent step"},
		{"repeated id", []FlowStep{work, {ID: "work", Kind: FlowAgent, Slot: "x"}}, "repeats the id"},
		{"unknown kind", []FlowStep{work, {ID: "x", Kind: "deploy"}}, "unknown kind"},
		{"unknown result", []FlowStep{{ID: "x", Kind: FlowAgent, Slot: "a", Result: "vote"}}, "unknown result"},
		{"unknown access", []FlowStep{{ID: "x", Kind: FlowAgent, Slot: "a", Access: "admin"}}, "unknown access"},
		{"publish not last", []FlowStep{work, publish, check}, "must be the last step"},
		{"verdict first", []FlowStep{check, work}, "no step before it that changes the work"},
		{"back to a later step", []FlowStep{work, {ID: "c", Kind: FlowAgent, Slot: "r", Result: ResultVerdict, Back: "z"}, {ID: "z", Kind: FlowAgent, Slot: "x"}}, "not a step before it"},
		{"back from free", []FlowStep{work, {ID: "x", Kind: FlowAgent, Slot: "a", Back: "work"}}, "only a person or a verdict"},
		{"person without back", []FlowStep{work, {ID: "ok", Kind: FlowPerson}}, "which step a person's changes"},
		{"person with a slot", []FlowStep{work, {ID: "ok", Kind: FlowPerson, Slot: "x", Back: "work"}}, "only an agent step"},
		{"too many rounds", []FlowStep{work, {ID: "c", Kind: FlowAgent, Slot: "r", Result: ResultVerdict, Rounds: 9}}, "use 1 to 5"},
		{"rounds without verdict", []FlowStep{{ID: "x", Kind: FlowAgent, Slot: "a", Rounds: 2}}, "only a verdict"},
		{"unknown label", []FlowStep{sort, {ID: "x", Kind: FlowAgent, Slot: "a", When: []string{"feature"}}}, "no step before it labels"},
		{"label before labelling", []FlowStep{{ID: "x", Kind: FlowAgent, Slot: "a", When: []string{"bug"}}, sort}, "no step before it labels"},
		{"labels without parts", []FlowStep{{ID: "x", Kind: FlowAgent, Slot: "a", Labels: []string{"bug"}}}, "only a parts step"},
		{"ends unlabelled", []FlowStep{{ID: "s", Kind: FlowAgent, Slot: "a", Result: ResultParts, Labels: []string{"bug"}, Ends: []string{"question"}}}, "does not label"},
		{"two parts steps", []FlowStep{sort, {ID: "s2", Kind: FlowAgent, Slot: "a", Result: ResultParts}}, "second parts step"},
		{"gather without parts", []FlowStep{work, {ID: "g", Kind: FlowAgent, Slot: "a", Result: ResultGather}}, "no parts step before it"},
		{"pull request off publish", []FlowStep{{ID: "x", Kind: FlowAgent, Slot: "a", PullRequest: true}}, "only a publish step"},
		{"comment off publish", []FlowStep{{ID: "x", Kind: FlowAgent, Slot: "a", Comment: true}}, "only a publish step"},
		{"verdict without slot", []FlowStep{work, {ID: "c", Kind: FlowAgent, Result: ResultVerdict}}, "has no slot"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errs := Flow{Steps: tt.steps}.Validate()
			if !strings.Contains(strings.Join(errs, "\n"), tt.want) {
				t.Fatalf("errors %q do not mention %q", errs, tt.want)
			}
		})
	}
	if (Flow{Steps: []FlowStep{work, publish}}).OpensPullRequest() || !(Flow{Steps: []FlowStep{work, {ID: "p", Kind: FlowPublish, PullRequest: true}}}).OpensPullRequest() {
		t.Fatal("OpensPullRequest does not follow the publish step")
	}
	if _, ok := (Flow{Steps: []FlowStep{work, publish}}).GroupFlow(); ok {
		t.Fatal("a flow that keeps its changes converted to a group flow, which always publishes")
	}
	valid := Flow{Steps: []FlowStep{sort, {ID: "fix", Kind: FlowAgent, When: []string{"bug"}}, {ID: "ok", Kind: FlowPerson, Back: "fix"}, check, publish}}
	if errs := valid.Validate(); len(errs) > 0 {
		t.Fatalf("valid flow: %v", errs)
	}
}

func TestTemplatesAreValid(t *testing.T) {
	for _, flow := range FlowTemplates() {
		if errs := flow.Validate(); len(errs) > 0 {
			t.Errorf("%s: %v", flow.ID, errs)
		}
		if flow.OpensPullRequest() || flow.Comments() {
			t.Errorf("%s publishes; people turn that on", flow.ID)
		}
	}
	if got := FlowTemplates()[1].Slots(); !reflect.DeepEqual(got, []string{SlotImplementer, SlotReviewer}) {
		t.Fatalf("slots = %v", got)
	}
}
