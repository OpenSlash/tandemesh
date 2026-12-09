package domain

import (
	"fmt"
	"slices"
)

// Step kinds of a group flow.
const (
	StepPlan    = "plan"
	StepConfirm = "confirm"
	StepWork    = "work"
	StepReview  = "review"
	StepSummary = "summary"
)

const (
	// DefaultReviewRounds is how many work-review rounds a review allows
	// when its step does not say.
	DefaultReviewRounds = 3
	// MaxReviewRounds caps a review step's rounds.
	MaxReviewRounds = 5
	maxFlowSteps    = 20
)

// GroupKinds are the task kinds a lead's plan can name, which steps can be
// limited to.
var GroupKinds = []string{GroupKindInvestigate, GroupKindBug, GroupKindFeature}

// GroupFlow is the order a group works a task in. Steps run top to bottom; a
// step limited to task kinds runs only when the lead judged the task one of
// them. The one way back is a review sending work back to the work step
// before it, a bounded number of times, so every flow ends.
type GroupFlow struct {
	Steps []GroupStep `json:"steps"`
}

// GroupStep is one step of a group flow.
type GroupStep struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	// AgentID does the step. Left empty, the lead plans and sums up, the
	// lead's plan says who works, and the group's reviewer reviews. A
	// confirm step is always a person's.
	AgentID string `json:"agentId,omitempty"`
	// Prompt is what a work step with its own agent asks of it.
	Prompt string `json:"prompt,omitempty"`
	// When limits the step to these task kinds; empty runs it for every task.
	When []string `json:"when,omitempty"`
	// MaxRounds caps a review's work-review rounds.
	MaxRounds int `json:"maxRounds,omitempty"`
}

// RunsFor reports whether the step runs for a task of this kind.
func (s GroupStep) RunsFor(kind string) bool {
	return len(s.When) == 0 || slices.Contains(s.When, kind)
}

// Rounds is the review's round cap, with the default filled in.
func (s GroupStep) Rounds() int {
	if s.MaxRounds <= 0 {
		return DefaultReviewRounds
	}
	return s.MaxRounds
}

// DefaultGroupFlow is how a group works without a flow of its own: the lead
// plans, a person confirms features, members work, the reviewer reviews and
// the lead sums up. One member has no one to plan for.
func DefaultGroupFlow(members int, hasReviewer bool) GroupFlow {
	if members <= 1 {
		return GroupFlow{Steps: []GroupStep{{ID: "work", Kind: StepWork}}}
	}
	steps := []GroupStep{
		{ID: "plan", Kind: StepPlan},
		{ID: "confirm", Kind: StepConfirm, When: []string{GroupKindFeature}},
		{ID: "work", Kind: StepWork},
	}
	if hasReviewer {
		steps = append(steps, GroupStep{ID: "review", Kind: StepReview, MaxRounds: DefaultReviewRounds})
	}
	return GroupFlow{Steps: append(steps, GroupStep{ID: "summary", Kind: StepSummary})}
}

// Normalize fills in step ids, so a hand-written or drafted flow need not
// name its steps.
func (f *GroupFlow) Normalize() {
	used := map[string]bool{}
	for _, s := range f.Steps {
		used[s.ID] = true
	}
	for i := range f.Steps {
		if f.Steps[i].ID != "" {
			continue
		}
		for n := i + 1; ; n++ {
			id := fmt.Sprintf("%s-%d", f.Steps[i].Kind, n)
			if !used[id] {
				f.Steps[i].ID, used[id] = id, true
				break
			}
		}
	}
}

// Validate checks a flow against the group's members (agent id to role)
// and returns every problem found. Checks are plain rules, so a drafted flow
// is judged the same way each time.
func (f GroupFlow) Validate(members map[string]string) []string {
	var errs []string
	add := func(format string, args ...any) { errs = append(errs, fmt.Sprintf(format, args...)) }
	if len(f.Steps) == 0 {
		return []string{"the flow has no steps"}
	}
	if len(f.Steps) > maxFlowSteps {
		add("the flow has %d steps; at most %d are allowed", len(f.Steps), maxFlowSteps)
	}
	hasReviewer := false
	for _, role := range members {
		if role == RoleReviewer {
			hasReviewer = true
		}
	}
	ids := map[string]bool{}
	plan := -1
	for i, s := range f.Steps {
		name := fmt.Sprintf("step %d (%s)", i+1, s.Kind)
		if s.ID == "" {
			add("%s has no id", name)
		} else if ids[s.ID] {
			add("%s repeats the id %q", name, s.ID)
		}
		ids[s.ID] = true
		for j, kind := range s.When {
			if !slices.Contains(GroupKinds, kind) {
				add("%s names an unknown task kind %q", name, kind)
			} else if slices.Contains(s.When[:j], kind) {
				add("%s names the task kind %q twice", name, kind)
			}
		}
		if len(s.When) > 0 && plan < 0 {
			add("%s is limited to task kinds, but no plan step before it judges the kind", name)
		}
		if s.AgentID != "" && s.Kind != StepConfirm {
			if _, ok := members[s.AgentID]; !ok {
				add("%s is done by %s, who is not in the group", name, s.AgentID)
			}
		}
		if s.MaxRounds != 0 && s.Kind != StepReview {
			add("%s sets rounds, which only a review step has", name)
		}
		if s.Prompt != "" && (s.Kind != StepWork || s.AgentID == "") {
			add("%s has a prompt, which only a work step with its own agent uses", name)
		}
		switch s.Kind {
		case StepPlan:
			if plan >= 0 {
				add("%s is a second plan step; a flow plans once", name)
			} else if i != 0 {
				add("%s must be the first step", name)
			}
			if plan < 0 {
				plan = i
			}
		case StepConfirm:
			if plan < 0 || plan > i {
				add("%s has no plan step before it to confirm", name)
			}
			if s.AgentID != "" {
				add("%s is a person's decision and cannot be given to an agent", name)
			}
		case StepWork:
			if s.AgentID == "" && plan < 0 && len(members) > 1 {
				add("%s takes its parts from the lead's plan, but there is no plan step", name)
			}
		case StepReview:
			if s.MaxRounds < 0 || s.MaxRounds > MaxReviewRounds {
				add("%s allows %d rounds; use 1 to %d", name, s.MaxRounds, MaxReviewRounds)
			}
			if role, ok := members[s.AgentID]; s.AgentID != "" && ok && role != RoleReviewer {
				add("%s is given to a member who is not a reviewer; reviewers do not change code", name)
			}
			if s.AgentID == "" && !hasReviewer {
				add("%s has no agent and the group has no reviewer", name)
			}
			for _, kind := range kindsOf(s) {
				if WorkBefore(f.Steps[:i], kind) < 0 {
					add("%s has no work step before it to review for %s tasks", name, kindName(kind))
				}
			}
		case StepSummary:
			if !anyWork(f.Steps[:i]) {
				add("%s has no work step before it to sum up", name)
			}
		default:
			add("step %d has an unknown kind %q", i+1, s.Kind)
		}
	}
	if !anyWork(f.Steps) {
		add("the flow has no work step")
	}
	if plan >= 0 {
		errs = append(errs, f.kindPaths()...)
	}
	return errs
}

// kindPaths walks the flow once per task kind: a feature must be confirmed
// before any work on it, and a bug must reach work. An investigation may end
// at the plan, where the lead answers it.
func (f GroupFlow) kindPaths() []string {
	var errs []string
	for _, kind := range GroupKinds {
		confirmed, worked := false, false
		for _, s := range f.Steps {
			if !s.RunsFor(kind) {
				continue
			}
			switch s.Kind {
			case StepConfirm:
				confirmed = true
			case StepWork:
				if kind == GroupKindFeature && !confirmed && !worked {
					errs = append(errs, "feature tasks reach work before a person confirms the plan")
				}
				worked = true
			}
		}
		if kind == GroupKindBug && !worked {
			errs = append(errs, "bug tasks reach no work step")
		}
		if kind == GroupKindFeature && !worked {
			errs = append(errs, "feature tasks reach no work step")
		}
	}
	return errs
}

// WorkBefore returns the index of the last work step in steps that runs for
// a task of kind, or -1. An unjudged kind ("") runs only unlimited steps.
func WorkBefore(steps []GroupStep, kind string) int {
	for i := len(steps) - 1; i >= 0; i-- {
		if steps[i].Kind != StepWork {
			continue
		}
		if kind == "" && len(steps[i].When) == 0 || kind != "" && steps[i].RunsFor(kind) {
			return i
		}
	}
	return -1
}

func anyWork(steps []GroupStep) bool {
	return slices.ContainsFunc(steps, func(s GroupStep) bool { return s.Kind == StepWork })
}

// kindsOf lists the kinds a step runs for; "" stands for a task whose kind
// was not judged, which only unlimited steps run for.
func kindsOf(s GroupStep) []string {
	if len(s.When) > 0 {
		return s.When
	}
	return append([]string{""}, GroupKinds...)
}

func kindName(kind string) string {
	if kind == "" {
		return "unjudged"
	}
	return kind
}
