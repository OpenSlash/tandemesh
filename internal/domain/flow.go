package domain

import (
	"fmt"
	"slices"
	"time"
)

// Kinds of a flow step.
const (
	// FlowAgent has an agent work on the task.
	FlowAgent = "agent"
	// FlowPerson waits for a person to approve, or send the flow back.
	FlowPerson = "person"
	// FlowPublish sends the results out: a comment, a status, a draft pull
	// request. It comes last.
	FlowPublish = "publish"
)

// What an agent step's reply gives the flow.
const (
	// ResultFree passes the reply to later steps as it is.
	ResultFree = ""
	// ResultVerdict ends with a verdict; asking for changes sends the flow
	// back, a bounded number of times.
	ResultVerdict = "verdict"
	// ResultParts splits the work into parts a later step runs, and may
	// label the task.
	ResultParts = "parts"
	// ResultGather sums up the parts that ran; with one part there is
	// nothing to sum up and the step is passed over.
	ResultGather = "gather"
)

// Access says whether an agent step may change the worktree.
const (
	AccessChange = "change"
	AccessRead   = "read"
)

// Slots filled by a group's members.
const (
	SlotLead     = "lead"
	SlotReviewer = "reviewer"
)

// Flow is how agents execute a task: steps run top to bottom, a step limited
// to labels runs only when an earlier step gave the task one of them, and
// the only ways back are a verdict or a person sending the flow to an earlier
// step, a bounded number of times, so every flow ends.
type Flow struct {
	// A saved flow has an id, a workspace and a name; the flow a run copies
	// keeps only its steps.
	ID          string     `json:"id,omitempty"`
	WorkspaceID string     `json:"workspaceId,omitempty"`
	Name        string     `json:"name,omitempty"`
	Description string     `json:"description,omitempty"`
	Steps       []FlowStep `json:"steps"`
	CreatedAt   time.Time  `json:"createdAt,omitzero"`
	UpdatedAt   time.Time  `json:"updatedAt,omitzero"`
}

// Slots every template fills.
const (
	SlotImplementer = "implementer"
)

// FlowTemplates are the flows Tandemesh starts people with. They are copied,
// never run by reference, so changing one later changes no saved flow.
func FlowTemplates() []Flow {
	return []Flow{
		{ID: "one-agent", Name: "One agent", Description: "One agent does the task.", Steps: []FlowStep{
			{ID: "work", Kind: FlowAgent, Slot: SlotImplementer},
			{ID: "publish", Kind: FlowPublish},
		}},
		{ID: "work-and-review", Name: "Work and review", Description: "One agent does the task; another checks it in a fresh session and sends it back until it passes.", Steps: []FlowStep{
			{ID: "work", Kind: FlowAgent, Slot: SlotImplementer},
			{ID: "review", Kind: FlowAgent, Slot: SlotReviewer, Access: AccessRead, Result: ResultVerdict, Rounds: DefaultReviewRounds},
			{ID: "publish", Kind: FlowPublish},
		}},
		{ID: "investigate", Name: "Investigate", Description: "One agent finds the cause or answers the question, and changes nothing.", Steps: []FlowStep{
			{ID: "investigate", Kind: FlowAgent, Slot: SlotImplementer, Access: AccessRead},
			{ID: "publish", Kind: FlowPublish},
		}},
	}
}

// Slots lists the slots the flow's agent steps name, in order.
func (f Flow) Slots() []string {
	var out []string
	for _, s := range f.Steps {
		if s.Kind == FlowAgent && s.Slot != "" && !slices.Contains(out, s.Slot) {
			out = append(out, s.Slot)
		}
	}
	return out
}

// FlowStep is one step of a flow. It names a slot, not an agent: whoever
// runs the flow fills the slot.
type FlowStep struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	// Slot is who does an agent step. Empty, the step runs the parts an
	// earlier parts step handed out.
	Slot string `json:"slot,omitempty"`
	// Ask is what the step asks. Empty, the result's built-in instruction.
	Ask    string `json:"ask,omitempty"`
	Access string `json:"access,omitempty"`
	Result string `json:"result,omitempty"`
	// Labels are what a parts step may call the task.
	Labels []string `json:"labels,omitempty"`
	// Ends are labels for which a parts step that hands out no parts has
	// answered the task: its reply ends the flow.
	Ends []string `json:"ends,omitempty"`
	// When limits the step to tasks labelled one of these.
	When []string `json:"when,omitempty"`
	// Back is the step a person's changes send the flow to. A verdict
	// without it goes back to the last step before it that changed the work.
	Back string `json:"back,omitempty"`
	// Rounds caps how often a verdict sends the flow back.
	Rounds int `json:"rounds,omitempty"`
	// PullRequest has a publish step commit and push the work and open a
	// draft pull request, when the task has a repository. Without it the
	// changes stay in the worktree for a person to check and push.
	PullRequest bool `json:"pullRequest,omitempty"`
	// Comment has a publish step post the result on the task's tracker
	// item, where the tracker takes comments.
	Comment bool `json:"comment,omitempty"`
}

// RunsFor reports whether the step runs for a task with this label.
func (s FlowStep) RunsFor(label string) bool {
	return len(s.When) == 0 || slices.Contains(s.When, label)
}

// Changes reports whether the step may change the worktree.
func (s FlowStep) Changes() bool {
	return s.Kind == FlowAgent && s.Access != AccessRead
}

// OpensPullRequest reports whether the flow ends by opening a draft pull
// request for the work.
func (f Flow) OpensPullRequest() bool {
	n := len(f.Steps)
	return n > 0 && f.Steps[n-1].Kind == FlowPublish && f.Steps[n-1].PullRequest
}

// Comments reports whether the flow ends by commenting its result on the
// task's tracker item.
func (f Flow) Comments() bool {
	n := len(f.Steps)
	return n > 0 && f.Steps[n-1].Kind == FlowPublish && f.Steps[n-1].Comment
}

// MaxRounds is the verdict's round cap, with the default filled in.
func (s FlowStep) MaxRounds() int {
	if s.Rounds <= 0 {
		return DefaultReviewRounds
	}
	return s.Rounds
}

// Validate checks a flow's structure and returns every problem found. Who
// fills the slots is checked when a run starts.
func (f Flow) Validate() []string {
	var errs []string
	add := func(format string, args ...any) { errs = append(errs, fmt.Sprintf(format, args...)) }
	if len(f.Steps) == 0 {
		return []string{"the flow has no steps"}
	}
	if len(f.Steps) > maxFlowSteps+1 {
		add("the flow has %d steps; at most %d are allowed", len(f.Steps), maxFlowSteps+1)
	}
	index := map[string]int{}
	labels := map[string]bool{}
	parts, agents := false, false
	for i, s := range f.Steps {
		name := fmt.Sprintf("step %d (%s)", i+1, s.Kind)
		if s.ID == "" {
			add("%s has no id", name)
		} else if _, ok := index[s.ID]; ok {
			add("%s repeats the id %q", name, s.ID)
		} else {
			index[s.ID] = i
		}
		for j, label := range s.When {
			if !labels[label] {
				add("%s runs only for %q, which no step before it labels a task", name, label)
			} else if slices.Contains(s.When[:j], label) {
				add("%s names %q twice", name, label)
			}
		}
		if s.Kind != FlowAgent && (s.Slot != "" || s.Ask != "" || s.Access != "" || s.Result != "") {
			add("%s sets what only an agent step has", name)
		}
		if s.Access != "" && s.Access != AccessChange && s.Access != AccessRead {
			add("%s has an unknown access %q", name, s.Access)
		}
		if (len(s.Labels) > 0 || len(s.Ends) > 0) && s.Result != ResultParts {
			add("%s labels the task, which only a parts step does", name)
		}
		for _, label := range s.Ends {
			if !slices.Contains(s.Labels, label) {
				add("%s ends for %q, which it does not label", name, label)
			}
		}
		if (s.PullRequest || s.Comment) && s.Kind != FlowPublish {
			add("%s publishes, which only a publish step does", name)
		}
		if s.Rounds != 0 && s.Result != ResultVerdict {
			add("%s sets rounds, which only a verdict has", name)
		}
		if s.Back != "" {
			back, ok := index[s.Back]
			switch {
			case s.Kind != FlowPerson && s.Result != ResultVerdict:
				add("%s sends the flow back, which only a person or a verdict does", name)
			case !ok || back >= i:
				add("%s sends the flow back to %q, which is not a step before it", name, s.Back)
			case f.Steps[back].Kind != FlowAgent:
				add("%s sends the flow back to %q, which is not an agent step", name, s.Back)
			}
		}
		switch s.Kind {
		case FlowAgent:
			agents = true
			switch s.Result {
			case ResultFree:
			case ResultParts:
				if parts {
					add("%s is a second parts step; a flow splits the work once", name)
				}
				parts = true
				for _, label := range s.Labels {
					labels[label] = true
				}
			case ResultVerdict:
				if s.Rounds < 0 || s.Rounds > MaxReviewRounds {
					add("%s allows %d rounds; use 1 to %d", name, s.Rounds, MaxReviewRounds)
				}
				if s.Back == "" && !slices.ContainsFunc(f.Steps[:i], FlowStep.Changes) {
					add("%s has no step before it that changes the work to send back to", name)
				}
			case ResultGather:
				if !parts {
					add("%s has no parts step before it to gather", name)
				}
			default:
				add("%s has an unknown result %q", name, s.Result)
			}
			if s.Slot == "" && s.Result != ResultFree {
				add("%s has no slot; only a step that runs the parts may leave it empty", name)
			}
		case FlowPerson:
			if s.Back == "" {
				add("%s does not say which step a person's changes send the flow back to", name)
			}
		case FlowPublish:
			if i != len(f.Steps)-1 {
				add("%s must be the last step", name)
			}
		default:
			add("step %d has an unknown kind %q", i+1, s.Kind)
		}
	}
	if !agents {
		add("the flow has no agent step")
	}
	return errs
}

// Flow is the group flow as a flow: the lead's plan splits the work and
// labels the task, a confirm is a person sending the plan back, members'
// work runs the parts, and the results are published at the end, as a
// group's always were.
func (f GroupFlow) Flow() Flow {
	out := Flow{Steps: make([]FlowStep, 0, len(f.Steps)+1)}
	plan, used := "", map[string]bool{}
	for _, g := range f.Steps {
		s := FlowStep{ID: g.ID, When: slices.Clone(g.When)}
		switch g.Kind {
		case StepPlan:
			plan = g.ID
			s.Kind, s.Slot, s.Access, s.Result = FlowAgent, slotOr(g.AgentID, SlotLead), AccessRead, ResultParts
			s.Labels, s.Ends = slices.Clone(GroupKinds), []string{GroupKindInvestigate}
		case StepConfirm:
			s.Kind, s.Back = FlowPerson, plan
		case StepWork:
			s.Kind, s.Slot, s.Ask = FlowAgent, g.AgentID, g.Prompt
		case StepReview:
			s.Kind, s.Slot, s.Access, s.Result, s.Rounds = FlowAgent, slotOr(g.AgentID, SlotReviewer), AccessRead, ResultVerdict, g.MaxRounds
		case StepSummary:
			s.Kind, s.Slot, s.Access, s.Result = FlowAgent, slotOr(g.AgentID, SlotLead), AccessRead, ResultGather
		default:
			s.Kind = g.Kind
		}
		used[g.ID] = true
		out.Steps = append(out.Steps, s)
	}
	publish := "publish"
	for n := 2; used[publish]; n++ {
		publish = fmt.Sprintf("publish-%d", n)
	}
	return Flow{Steps: append(out.Steps, FlowStep{ID: publish, Kind: FlowPublish, PullRequest: true, Comment: true})}
}

// GroupFlow turns a flow made from a group flow back into one, for the
// group's editor. ok is false when the flow uses what a group flow cannot
// say.
func (f Flow) GroupFlow() (GroupFlow, bool) {
	out := GroupFlow{Steps: make([]GroupStep, 0, len(f.Steps))}
	for i, s := range f.Steps {
		g := GroupStep{ID: s.ID, When: slices.Clone(s.When)}
		switch {
		case s.Kind == FlowPublish && i == len(f.Steps)-1 && s.PullRequest && s.Comment:
			continue
		case s.Kind == FlowPerson:
			g.Kind = StepConfirm
		case s.Kind == FlowAgent && s.Result == ResultParts:
			g.Kind, g.AgentID = StepPlan, agentOf(s.Slot, SlotLead)
		case s.Kind == FlowAgent && s.Result == ResultVerdict:
			g.Kind, g.AgentID, g.MaxRounds = StepReview, agentOf(s.Slot, SlotReviewer), s.Rounds
		case s.Kind == FlowAgent && s.Result == ResultGather:
			g.Kind, g.AgentID = StepSummary, agentOf(s.Slot, SlotLead)
		case s.Kind == FlowAgent && s.Result == ResultFree:
			g.Kind, g.AgentID, g.Prompt = StepWork, s.Slot, s.Ask
		default:
			return GroupFlow{}, false
		}
		out.Steps = append(out.Steps, g)
	}
	return out, true
}

// slotOr is the slot a group step's agent fills: the member it names, or the
// role that does the step by default.
func slotOr(agentID, role string) string {
	if agentID != "" {
		return agentID
	}
	return role
}

func agentOf(slot, role string) string {
	if slot == role {
		return ""
	}
	return slot
}
