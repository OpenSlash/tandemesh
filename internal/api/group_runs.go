package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

const (
	// groupMemoryLimit is how many lessons go into a prompt, newest first.
	groupMemoryLimit = 20
	// groupMemoriesPerRun caps lessons one run can add.
	groupMemoriesPerRun = 3
	// groupOutputLimit trims each teammate's result quoted in a prompt.
	groupOutputLimit = 8000
)

// team is what a group run reads about its group, loaded once per step.
type team struct {
	group    *domain.Group
	members  []*domain.GroupMember
	agents   map[string]*domain.Agent
	memories []*domain.GroupMemory
	lead     string
	reviewer string
	// slots fills a flow's slots for a run without a group, in the order
	// the flow names them.
	slots map[string]string
	order []string
	// solo marks agents sharing a flow without a group: no charter, no
	// roster of members, no lessons.
	solo bool
}

// runTeam is who does a run's steps: its group, or the agents filling the
// slots of a flow started without one.
func (s *Server) runTeam(ctx context.Context, gr *domain.GroupRun) (*team, error) {
	if gr.GroupID != "" {
		t, err := s.loadTeam(ctx, gr.GroupID)
		if err == nil && gr.Spec != nil {
			t.slots, t.order = gr.Slots, gr.Spec.Slots()
		}
		return t, err
	}
	if gr.Spec == nil {
		return nil, errors.New("the run has neither a group nor a flow")
	}
	t := &team{group: &domain.Group{}, agents: map[string]*domain.Agent{}, slots: gr.Slots, order: gr.Spec.Slots(), solo: true}
	for _, slot := range t.order {
		id := gr.Slots[slot]
		if id == "" {
			return nil, fmt.Errorf("no agent fills the slot %q", slot)
		}
		if t.member(id) != nil {
			continue
		}
		t.members = append(t.members, &domain.GroupMember{AgentID: id, Role: slot})
		if agent, _ := s.store.GetAgent(ctx, id); agent != nil {
			t.agents[id] = agent
		}
	}
	if len(t.members) == 0 {
		return nil, errors.New("the flow has no agent")
	}
	t.lead = t.members[0].AgentID
	if id := gr.Slots[domain.SlotImplementer]; id != "" {
		t.lead = id
	}
	return t, nil
}

// flowOf is the flow a run follows.
func flowOf(gr *domain.GroupRun) domain.Flow {
	if gr.Spec != nil {
		return *gr.Spec
	}
	return gr.Flow.Flow()
}

func (s *Server) loadTeam(ctx context.Context, groupID string) (*team, error) {
	group, err := s.store.GetGroup(ctx, groupID)
	if err != nil {
		return nil, err
	}
	if group == nil {
		return nil, errors.New("group not found")
	}
	members, err := s.store.ListGroupMembers(ctx, groupID)
	if err != nil {
		return nil, err
	}
	if len(members) == 0 {
		return nil, errors.New("group has no members")
	}
	memories, err := s.store.ListGroupMemories(ctx, groupID, groupMemoryLimit)
	if err != nil {
		return nil, err
	}
	t := &team{group: group, members: members, agents: map[string]*domain.Agent{}, memories: memories}
	for _, m := range members {
		if agent, _ := s.store.GetAgent(ctx, m.AgentID); agent != nil {
			t.agents[m.AgentID] = agent
		}
		switch {
		case m.Role == domain.RoleLead && t.lead == "":
			t.lead = m.AgentID
		case m.Role == domain.RoleReviewer && t.reviewer == "":
			t.reviewer = m.AgentID
		}
	}
	// A group without a named lead is led by its first member.
	if t.lead == "" {
		t.lead = members[0].AgentID
	}
	return t, nil
}

// roles maps each member to its role, for checking a flow.
func (t *team) roles() map[string]string {
	out := make(map[string]string, len(t.members))
	for _, m := range t.members {
		out[m.AgentID] = m.Role
	}
	return out
}

// flow is the flow the group works: its own, checked against the members it
// has now, or the default one.
func (t *team) flow() (domain.GroupFlow, error) {
	if t.group.Flow == nil {
		return domain.DefaultGroupFlow(len(t.members), t.reviewer != ""), nil
	}
	if errs := t.group.Flow.Validate(t.roles()); len(errs) > 0 {
		return domain.GroupFlow{}, fmt.Errorf("the group's flow is not valid: %s", strings.Join(errs, "; "))
	}
	return *t.group.Flow, nil
}

func (t *team) name(agentID string) string {
	if agent := t.agents[agentID]; agent != nil && agent.Name != "" {
		return agent.Name
	}
	return agentID
}

// mentionPattern matches a member mention in a group's charter. Mentions are
// stored by agent id, so they survive a rename.
var mentionPattern = regexp.MustCompile(`<@([A-Za-z0-9_-]+)>`)

// charter renders the group's charter for a prompt, with mentions as names.
func (t *team) charter(text string) string {
	return mentionPattern.ReplaceAllStringFunc(text, func(token string) string {
		id := mentionPattern.FindStringSubmatch(token)[1]
		if t.member(id) == nil {
			return "@" + t.name(id) + " (not in this team)"
		}
		return "@" + t.name(id)
	})
}

// mentionsOf returns the charter's lines that mention one member, rendered.
func (t *team) mentionsOf(text, agentID string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "<@"+agentID+">") {
			out = append(out, strings.TrimSpace(strings.TrimLeft(t.charter(line), "-* ")))
		}
	}
	return out
}

func (t *team) member(agentID string) *domain.GroupMember {
	for _, m := range t.members {
		if m.AgentID == agentID {
			return m
		}
	}
	return nil
}

// brief is what every member reads first: who they are, the group's
// instructions, the roster and what the group has learned. An agent working
// alone reads nothing more than the task; agents sharing a flow without a
// group learn who else takes part.
func (t *team) brief(agentID, role string) string {
	var b strings.Builder
	if t.solo {
		if len(t.members) <= 1 {
			return ""
		}
		fmt.Fprintf(&b, "You are %s, the %s in a flow of agents taking this task in steps; each step reads what the earlier ones did.\nAgents in this flow:\n", t.name(agentID), role)
		for _, slot := range t.order {
			fmt.Fprintf(&b, "- %s: %s\n", t.name(t.slots[slot]), slot)
		}
		return b.String()
	}
	fmt.Fprintf(&b, "You are %s, the %s of the team %q.\n", t.name(agentID), role, t.group.Name)
	if m := t.member(agentID); m != nil && strings.TrimSpace(m.Duty) != "" {
		b.WriteString("Your duty in this team: " + strings.TrimSpace(m.Duty) + "\n")
	}
	if text := strings.TrimSpace(t.group.Description); text != "" {
		b.WriteString("\nTeam charter (goals, rules and who does what):\n" + t.charter(text) + "\n")
		if mine := t.mentionsOf(text, agentID); len(mine) > 0 {
			b.WriteString("\nWhat the charter says about you:\n- " + strings.Join(mine, "\n- ") + "\n")
		}
		b.WriteString("The charter replaces your own agent instructions and the workspace defaults where they differ; the workspace hard rules still apply.\n")
	}
	b.WriteString("\nTeam members:\n")
	for _, m := range t.members {
		role := m.Role
		if role == "" {
			role = domain.RoleImplementer
		}
		if m.AgentID == t.lead {
			role = domain.RoleLead
		}
		fmt.Fprintf(&b, "- %s (id %s, %s)", t.name(m.AgentID), m.AgentID, role)
		if duty := strings.TrimSpace(m.Duty); duty != "" {
			b.WriteString(": " + duty)
		}
		b.WriteString("\n")
	}
	if len(t.memories) > 0 {
		b.WriteString("\nTeam memory, lessons from earlier tasks:\n")
		for _, m := range t.memories {
			b.WriteString("- " + m.Body + "\n")
		}
	}
	return b.String()
}

const memoryHint = "\nIf you learned something the team should remember on future tasks, end with one line per lesson starting with `MEMORY:`."

// memoryHint asks a group's members for lessons; agents in a flow without a
// group keep none.
func (t *team) memoryHint() string {
	if t.solo {
		return ""
	}
	return memoryHint
}

// startGroupRun hands a task to a group. The group becomes the task's
// executor; its lead decides who works on it.
func (s *Server) startGroupRun(ctx context.Context, task *domain.Task, groupID, repo string) (*domain.GroupRun, error) {
	t, err := s.loadTeam(ctx, groupID)
	if err != nil {
		return nil, err
	}
	var (
		flow  domain.GroupFlow
		spec  *domain.Flow
		slots map[string]string
	)
	if spec, slots, err = s.groupSpec(ctx, t); err != nil {
		return nil, err
	}
	if spec == nil {
		if flow, err = t.flow(); err != nil {
			return nil, err
		}
	}
	running, err := s.store.ListGroupRuns(ctx, task.ID, domain.GroupRunRunning)
	if err != nil {
		return nil, err
	}
	if len(running) > 0 {
		return nil, errGroupRunActive
	}
	if task.WorkType == domain.WorkPullRequest {
		checkout, err := pullRequestCheckout(task)
		if err != nil {
			return nil, err
		}
		repo = checkout.Repo
	}
	if err := s.store.SetTaskAssigneeGroup(ctx, task.ID, groupID); err != nil {
		return nil, err
	}
	task.AssigneeGroupID, task.AssigneeAgentID = groupID, ""
	gr := &domain.GroupRun{
		WorkspaceID: task.WorkspaceID, GroupID: groupID, TaskID: task.ID,
		Status: domain.GroupRunRunning, Repo: repo, Flow: flow,
	}
	if spec != nil {
		gr.FlowID, gr.Spec, gr.Slots, gr.Phase = t.group.FlowID, spec, slots, phaseOf(spec.Steps[0])
	} else {
		gr.Phase = flow.Steps[0].Kind
	}
	if err := s.store.CreateGroupRun(ctx, gr); err != nil {
		return nil, err
	}
	// A fresh start answers the item for the group that stopped before.
	if err := s.store.CloseNotification(ctx, groupFailedKey(task.ID)); err != nil {
		s.log.Warn("close group failure", "task", task.ID, "err", err)
	}
	s.advanceGroupRun(ctx, gr.ID)
	if fresh, _ := s.store.GetGroupRun(ctx, gr.ID); fresh != nil {
		return fresh, nil
	}
	return gr, nil
}

var errGroupRunActive = errors.New("the group is already working on this task")

// groupSpec is the flow a group works in the steps every flow uses: the
// shared flow it chose or its own; nil for a group on a flow saved before
// flows had slots, or on the default.
func (s *Server) groupSpec(ctx context.Context, t *team) (*domain.Flow, map[string]string, error) {
	var flow *domain.Flow
	switch {
	case t.group.FlowID != "":
		shared, err := s.flowByID(ctx, t.group.WorkspaceID, t.group.FlowID)
		if err != nil {
			return nil, nil, fmt.Errorf("the group's flow: %w", err)
		}
		flow = shared
	case t.group.OwnFlow != nil:
		flow = t.group.OwnFlow
	default:
		return nil, nil, nil
	}
	if errs := flow.Validate(); len(errs) > 0 {
		return nil, nil, fmt.Errorf("the group's flow is not valid: %s", strings.Join(errs, "; "))
	}
	slots, err := t.fillSlots(*flow)
	if err != nil {
		return nil, nil, err
	}
	return &domain.Flow{Name: flow.Name, Steps: flow.Steps}, slots, nil
}

// fillSlots names the member that takes each slot of a flow: the one the
// group named, the member whose id is the slot, else the lead for lead or
// the member whose role is the slot's name. A slot only verdicts use may
// stay empty: with no one to review, the review is passed over, as a group
// without a reviewer always has.
func (t *team) fillSlots(flow domain.Flow) (map[string]string, error) {
	slots := map[string]string{}
	for _, slot := range flow.Slots() {
		id := t.group.Slots[slot]
		if t.member(id) == nil {
			id = ""
		}
		if id == "" && t.member(slot) != nil {
			id = slot
		}
		for _, m := range t.members {
			if id == "" && m.Role == slot {
				id = m.AgentID
			}
		}
		switch {
		case id != "":
		case slot == domain.SlotLead:
			id = t.lead
		case slices.ContainsFunc(flow.Steps, func(s domain.FlowStep) bool { return s.Slot == slot && s.Result != domain.ResultVerdict }):
			return nil, fmt.Errorf("no member of the group takes the slot %q", slot)
		}
		slots[slot] = id
	}
	return slots, nil
}

// flowByID finds a saved flow of the workspace, or a template by its id.
func (s *Server) flowByID(ctx context.Context, workspaceID, id string) (*domain.Flow, error) {
	for _, template := range domain.FlowTemplates() {
		if template.ID == id {
			return &template, nil
		}
	}
	flow, err := s.store.GetFlow(ctx, id)
	if err != nil {
		return nil, err
	}
	if flow == nil || flow.WorkspaceID != workspaceID {
		return nil, errors.New("flow not found in this workspace")
	}
	return flow, nil
}

// startFlowRun has agents work a task through a flow, without a group.
// agentID fills every slot slots leaves empty, so one agent can run a flow
// alone or with others in some of its slots.
func (s *Server) startFlowRun(ctx context.Context, task *domain.Task, flow *domain.Flow, agentID string, slots map[string]string, repo string) (*domain.GroupRun, error) {
	if errs := flow.Validate(); len(errs) > 0 {
		return nil, fmt.Errorf("the flow is not valid: %s", strings.Join(errs, "; "))
	}
	filled := map[string]string{}
	for _, slot := range flow.Slots() {
		id := strings.TrimSpace(slots[slot])
		if id == "" {
			id = agentID
		}
		if id == "" {
			return nil, fmt.Errorf("no agent fills the slot %q", slot)
		}
		if agent, _ := s.store.GetAgent(ctx, id); agent != nil && !s.agentInWorkspace(agent, task.WorkspaceID) {
			return nil, fmt.Errorf("agent %s is not in this workspace", id)
		}
		filled[slot] = id
	}
	running, err := s.store.ListGroupRuns(ctx, task.ID, domain.GroupRunRunning)
	if err != nil {
		return nil, err
	}
	if len(running) > 0 {
		return nil, errGroupRunActive
	}
	if task.WorkType == domain.WorkPullRequest {
		checkout, err := pullRequestCheckout(task)
		if err != nil {
			return nil, err
		}
		repo = checkout.Repo
	}
	spec := &domain.Flow{Name: flow.Name, Steps: flow.Steps}
	gr := &domain.GroupRun{
		WorkspaceID: task.WorkspaceID, TaskID: task.ID, Status: domain.GroupRunRunning,
		Phase: phaseOf(spec.Steps[0]), Repo: repo, FlowID: flow.ID, Spec: spec, Slots: filled,
	}
	if lead := filled[domain.SlotImplementer]; lead != "" {
		if err := s.store.SetTaskAssignee(ctx, task.ID, lead); err != nil {
			return nil, err
		}
		task.AssigneeAgentID, task.AssigneeGroupID = lead, ""
	}
	if err := s.store.CreateGroupRun(ctx, gr); err != nil {
		return nil, err
	}
	s.advanceGroupRun(ctx, gr.ID)
	if fresh, _ := s.store.GetGroupRun(ctx, gr.ID); fresh != nil {
		return fresh, nil
	}
	return gr, nil
}

// GroupRunLoop advances group runs as their members' runs finish. Polling
// covers every way a run ends (finished, failed, cancelled, lease expired).
func (s *Server) GroupRunLoop(ctx context.Context) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.AdvanceGroupRuns(ctx)
		}
	}
}

// AdvanceGroupRuns moves every running group run as far as it can go.
func (s *Server) AdvanceGroupRuns(ctx context.Context) {
	runs, err := s.store.ListGroupRuns(ctx, "", domain.GroupRunRunning)
	if err != nil {
		s.log.Warn("list group runs", "err", err)
		return
	}
	for _, gr := range runs {
		s.advanceGroupRun(ctx, gr.ID)
	}
}

func (s *Server) advanceGroupRun(ctx context.Context, id string) {
	s.groupMu.Lock()
	defer s.groupMu.Unlock()
	gr, err := s.store.GetGroupRun(ctx, id)
	if err != nil || gr == nil || gr.Status != domain.GroupRunRunning {
		return
	}
	// Each step either waits on runs or moves to the next phase; a run
	// passes through at most a handful of phases per tick.
	for i := 0; i < 8 && gr.Status == domain.GroupRunRunning; i++ {
		next, err := s.stepGroupRun(ctx, gr)
		if err != nil {
			gr.Status, gr.Error = domain.GroupRunFailed, err.Error()
			s.notifyGroupFailed(ctx, gr)
		}
		s.publishGroupWork(ctx, gr)
		// Work that changes code is commented once its pull request is
		// open (groupPublished); the rest as soon as the group finishes.
		if gr.Status == domain.GroupRunSucceeded && (gr.Kind == domain.GroupKindInvestigate || gr.WorktreeRunID == "" || s.readsOnly(ctx, gr) || !flowOf(gr).OpensPullRequest()) {
			t, _ := s.runTeam(ctx, gr)
			s.reportGroupResult(ctx, gr, s.groupConclusion(ctx, gr, t))
		}
		if err := s.store.UpdateGroupRun(ctx, gr); err != nil {
			s.log.Warn("save group run", "groupRun", gr.ID, "err", err)
			return
		}
		if !next {
			return
		}
	}
}

// stepGroupRun does what the current step of the flow needs. It reports
// whether the run moved on and should step again right away.
func (s *Server) stepGroupRun(ctx context.Context, gr *domain.GroupRun) (bool, error) {
	task, err := s.store.GetTask(ctx, gr.TaskID)
	if err != nil {
		return false, err
	}
	if task == nil {
		return false, errors.New("task not found")
	}
	t, err := s.runTeam(ctx, gr)
	if err != nil {
		return false, err
	}
	if gr.Spec == nil && len(gr.Flow.Steps) == 0 {
		upgradeGroupRun(gr, t)
	}
	flow := flowOf(gr)
	// Steps limited to other labels are passed over.
	for gr.Step < len(flow.Steps) && !flow.Steps[gr.Step].RunsFor(gr.Kind) {
		gr.Step++
	}
	if gr.Step >= len(flow.Steps) || flow.Steps[gr.Step].Kind == domain.FlowPublish {
		// Publishing follows the flow's end: see publishGroupWork.
		gr.Status = domain.GroupRunSucceeded
		return true, nil
	}
	step := flow.Steps[gr.Step]
	gr.Phase = phaseOf(step)
	switch {
	case step.Kind == domain.FlowPerson:
		return s.stepConfirm(ctx, gr, task, t, flow, step)
	case step.Kind != domain.FlowAgent:
	case step.Result == domain.ResultParts:
		return s.stepPlan(ctx, gr, task, t, flow, step)
	case step.Result == domain.ResultFree:
		return s.stepWork(ctx, gr, task, t, flow, step)
	case step.Result == domain.ResultVerdict:
		return s.stepReview(ctx, gr, task, t, flow, step)
	case step.Result == domain.ResultGather:
		return s.stepSummary(ctx, gr, task, t, step)
	}
	return false, fmt.Errorf("step %q cannot run: kind %q, result %q", step.ID, step.Kind, step.Result)
}

// phaseOf is what a step shows as the run's phase.
func phaseOf(step domain.FlowStep) string {
	switch {
	case step.Kind == domain.FlowPerson:
		return domain.GroupPhaseConfirm
	case step.Result == domain.ResultParts:
		return domain.GroupPhasePlan
	case step.Result == domain.ResultVerdict:
		return domain.GroupPhaseReview
	case step.Result == domain.ResultGather:
		return domain.GroupPhaseSummary
	}
	return domain.GroupPhaseWork
}

// fill is the member who does a step: the slot names a member, or the role
// whose member does it. An empty slot runs the plan's parts.
func (t *team) fill(slot string) string {
	if t.slots != nil {
		return t.slots[slot]
	}
	switch slot {
	case domain.SlotLead:
		return t.lead
	case domain.SlotReviewer:
		return t.reviewer
	}
	return slot
}

// nextStep moves to the following step. Leaving a verdict ends its rounds.
// The summary's run is kept once written: the pull request and the issue
// comment are described with it after the flow ends.
func nextStep(gr *domain.GroupRun, leaving domain.FlowStep) bool {
	if leaving.Result == domain.ResultVerdict {
		gr.Round, gr.Feedback = 0, ""
	}
	gr.Step++
	gr.ReviewRunID = ""
	if leaving.Result != domain.ResultGather {
		gr.SummaryRunID = ""
	}
	return true
}

// upgradeGroupRun gives a run started before flows the default flow, at the
// step matching its phase.
func upgradeGroupRun(gr *domain.GroupRun, t *team) {
	gr.Flow = domain.DefaultGroupFlow(len(t.members), t.reviewer != "")
	gr.Step = len(gr.Flow.Steps)
	work := 0
	for i, step := range gr.Flow.Steps {
		if step.Kind == gr.Phase && gr.Step == len(gr.Flow.Steps) {
			gr.Step = i
		}
		if step.Kind == domain.StepWork {
			work = i
		}
	}
	for i := range gr.Assignments {
		gr.Planned = append(gr.Planned, domain.GroupAssignment{AgentID: gr.Assignments[i].AgentID, Task: gr.Assignments[i].Task})
		gr.Assignments[i].Step = work
	}
}

func (s *Server) stepPlan(ctx context.Context, gr *domain.GroupRun, task *domain.Task, t *team, flow domain.Flow, step domain.FlowStep) (bool, error) {
	planner := t.fill(step.Slot)
	if gr.PlanRunID == "" {
		base, err := s.taskPrompt(ctx, task, "")
		if err != nil {
			return false, err
		}
		prompt := t.brief(planner, domain.RoleLead) + "\nTask:\n" + base + "\n\n" + planInstructions
		if kinds := confirmedKinds(flow); len(kinds) > 0 {
			prompt += fmt.Sprintf(confirmNote, strings.Join(kinds, ", "))
		}
		if gr.Feedback != "" {
			prompt += "\n\nA person reviewed your previous plan and asked for changes:\n" + gr.Feedback + "\n"
		}
		run, err := s.memberRun(ctx, gr, task, planner, domain.RoleLead, prompt)
		if errors.Is(err, errHandingOff) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		gr.PlanRunID = run.ID
		return false, nil
	}
	output, done, err := s.runResult(ctx, gr.PlanRunID, t.name(planner))
	if !done || err != nil {
		return false, err
	}
	var parts []domain.GroupAssignment
	parts, gr.Sequential, gr.Kind = parsePlan(output, t, step.Labels)
	// The person's feedback went into this plan; work reads only the reviewer's.
	gr.Feedback = ""
	if gr.Kind != "" {
		s.labelTask(ctx, task, gr.Kind)
	}
	if slices.Contains(step.Ends, gr.Kind) && len(parts) == 0 {
		// The lead investigated while planning: its reply is the conclusion.
		s.addTeamNote(ctx, task.ID, t.name(planner), reportOf(jsonBlock.ReplaceAllString(trimOutput(output), "")))
		s.keepMemories(ctx, gr.GroupID, gr.PlanRunID, output)
		gr.Status = domain.GroupRunSucceeded
		return true, nil
	}
	if len(parts) == 0 {
		// The lead answered without a usable plan: it keeps the task.
		parts = []domain.GroupAssignment{{AgentID: t.lead}}
	}
	gr.Planned = parts
	s.addTeamNote(ctx, task.ID, t.name(planner), planNote(gr, t))
	return nextStep(gr, step), nil
}

// planApproved is the resolution that lets a confirmed plan go ahead; any
// other resolution is feedback the lead plans again with.
const planApproved = "approved"

// parseApproval reads a plan decision. "approved" alone approves; a first
// line "approved" followed by text approves with that text as a note the
// members follow. Anything else asks for changes.
func parseApproval(resolution string) (bool, string) {
	first, rest, _ := strings.Cut(strings.TrimSpace(resolution), "\n")
	if !strings.EqualFold(strings.TrimSpace(first), planApproved) {
		return false, ""
	}
	return true, strings.TrimSpace(rest)
}

// approvalNote is the person's note on the approved plan, for a prompt.
func approvalNote(gr *domain.GroupRun) string {
	if gr.ApprovalNote == "" {
		return ""
	}
	return "\nThe person who approved the plan added:\n" + gr.ApprovalNote + "\n"
}

// askToConfirm stops a feature at its plan: a person approves it, or answers
// with changes, before any member works on it.
func (s *Server) askToConfirm(ctx context.Context, gr *domain.GroupRun, task *domain.Task, t *team, output, note string) error {
	proposal := strings.TrimSpace(jsonBlock.ReplaceAllString(output, ""))
	question := fmt.Sprintf("%s planned this feature. Approve it, or reply with what to change.\n\n%s", t.name(t.lead), note)
	if proposal != "" {
		question += "\n\n" + truncate(proposal, 4000)
	}
	gate, err := s.store.CreateGate(ctx, task.ID, "", question, []string{planApproved})
	if err != nil {
		return err
	}
	gr.GateID = gate.ID
	_ = s.store.SetTaskExecutionState(ctx, task.ID, domain.TaskExecutionBlocked)
	s.recordTaskEvent(ctx, task.ID, "task.gate.created", map[string]any{"gateId": gate.ID, "question": question})
	link := "/tasks/" + task.ID
	s.openAttention(ctx, &domain.Notification{
		WorkspaceID: task.WorkspaceID, Type: "plan.confirm",
		Title: truncate(task.Title, 80), Body: question, Link: link,
		DedupeKey: "gate:" + gate.ID,
	}, fmt.Sprintf("A plan is waiting for your approval: %s\n%s", truncate(task.Title, 200), s.cfg.ExternalURL()+link))
	return nil
}

// stepConfirm asks a person to approve the plan, then waits for the
// decision. Changes they ask for send the run back to the plan.
func (s *Server) stepConfirm(ctx context.Context, gr *domain.GroupRun, task *domain.Task, t *team, flow domain.Flow, step domain.FlowStep) (bool, error) {
	if gr.GateID == "" {
		output := ""
		if gr.PlanRunID != "" {
			output, _, _ = s.runResult(ctx, gr.PlanRunID, t.name(t.lead))
		}
		return false, s.askToConfirm(ctx, gr, task, t, output, planNote(gr, t))
	}
	gate, err := s.store.GetGate(ctx, gr.GateID)
	if err != nil {
		return false, err
	}
	if gate != nil && gate.Status == "open" {
		return false, nil
	}
	_ = s.store.CloseNotification(ctx, "gate:"+gr.GateID)
	gr.GateID = ""
	if gate == nil {
		return nextStep(gr, step), nil
	}
	if approved, note := parseApproval(gate.Resolution); approved {
		gr.ApprovalNote = note
		if note != "" {
			s.addTeamNote(ctx, task.ID, "Tandemesh", "Plan approved with a note: "+note)
		}
		return nextStep(gr, step), nil
	}
	back := stepIndex(flow, step.Back)
	if back < 0 {
		return false, fmt.Errorf("step %q sends the flow back to %q, which it does not have", step.ID, step.Back)
	}
	gr.Feedback = strings.TrimSpace(gate.Resolution)
	gr.PlanRunID, gr.ApprovalNote = "", ""
	gr.Step = back
	s.addTeamNote(ctx, task.ID, "Tandemesh", "Plan sent back: "+gr.Feedback)
	return true, nil
}

const planInstructions = `As the lead, first judge what the task is.
If it only needs an investigation you can do yourself, do it now, then start
a line with ` + "`REPORT:`" + ` and, after it, report what you found, the cause, its
impact and what you suggest; leave "assignments" empty.
Otherwise decide who on the team does what; do not do the work now. Give a
small task to one member. Split it only into parts that can be done on their
own, and say what each part must deliver. You may assign yourself.
End your reply with a JSON block:
` + "```json" + `
{"kind": "bug", "sequential": false, "assignments": [{"agentId": "<member id>", "task": "<this member's part>"}]}
` + "```" + `
Set "sequential" to true when each part needs the previous part's result.
Add "kind" with what the task is:
- "investigate": find the cause or answer a question and report; no code change.
- "bug": a defect to fix.
- "feature": a new request or a change of behaviour.`

// publishHint keeps members off the branch's history: Tandemesh commits,
// pushes and opens the draft pull request once the group finishes, and a
// member doing it too either races it or reports that it could not.
const publishHint = `
Leave committing, pushing and the pull request to Tandemesh: it opens a draft
pull request with your changes when the group finishes. Change the files, then
` + reportHint

// publishNote tells a member where its changes go.
func publishNote(gr *domain.GroupRun, task *domain.Task) string {
	switch {
	case gr.Repo == "":
		return ""
	case !flowOf(gr).OpensPullRequest():
		return keepHint
	case task.WorkType != domain.WorkPullRequest:
		return publishHint
	case pullRequestPushable(task):
		return "\nLeave committing and pushing to Tandemesh: it pushes your changes to the pull\nrequest's branch when the group finishes. If the task asks for changes, change the files; then\n" + reportHint
	}
	return "\nChange no files; " + reportHint
}

// keepHint is for work a person checks and pushes from the worktree.
const keepHint = "\nLeave committing and pushing to the person who asked: they check your changes where you made them and push them. Change the files, then end your reply with a line starting with `REPORT:` and, after it, a short report: what changed, how it was checked, and what is still open.\n"

// reportHint asks for the report a pull request is described with, marked
// so the narration before it stays out.
const reportHint = "end your reply with a line starting with `REPORT:` and, after it, a short report for the pull request: what changed, how it was checked, and what is still open. Readers see it on the pull request itself, so leave out committing, pushing and opening it.\n"

// reworkReport keeps a reworked part's report about the whole change: the
// last report describes the pull request.
const reworkReport = "Your REPORT describes the whole change as the pull request will show it, including the earlier attempt's work, not only what this round fixed. Write it for the pull request's readers, not as a reply to the reviewer.\n"

// confirmNote tells the lead that a person approves its plan for these
// kinds before anyone starts, so a task asking for "a plan first" is
// answered by this plan, and members get the work itself.
const confirmNote = `

For a %s, a person reviews and approves this plan before members start:
this plan is the plan the task asks to confirm. Assign the work itself, as it
will be done once approved; do not assign anyone to write another plan or to
wait for a confirmation.`

// stepIndex is the index of the step with this id, or -1.
func stepIndex(flow domain.Flow, id string) int {
	return slices.IndexFunc(flow.Steps, func(s domain.FlowStep) bool { return s.ID == id })
}

// confirmedKinds are the task kinds the flow asks a person to confirm.
func confirmedKinds(flow domain.Flow) []string {
	var kinds []string
	for _, step := range flow.Steps {
		if step.Kind != domain.FlowPerson {
			continue
		}
		if len(step.When) == 0 {
			return []string{"task of any kind"}
		}
		kinds = append(kinds, step.When...)
	}
	return kinds
}

var jsonBlock = regexp.MustCompile("(?s)```(?:json)?\\s*(\\{.*?\\})\\s*```")

// parsePlan reads the lead's assignments, keeping only team members.
func parsePlan(output string, t *team, labels []string) ([]domain.GroupAssignment, bool, string) {
	raw := ""
	if blocks := jsonBlock.FindAllStringSubmatch(output, -1); len(blocks) > 0 {
		raw = blocks[len(blocks)-1][1]
	} else if start, end := strings.Index(output, "{"), strings.LastIndex(output, "}"); start >= 0 && end > start {
		raw = output[start : end+1]
	}
	var plan struct {
		Kind        string `json:"kind"`
		Sequential  bool   `json:"sequential"`
		Assignments []struct {
			AgentID string `json:"agentId"`
			Task    string `json:"task"`
		} `json:"assignments"`
	}
	if err := json.Unmarshal([]byte(raw), &plan); err != nil {
		return nil, false, ""
	}
	var out []domain.GroupAssignment
	for _, a := range plan.Assignments {
		if t.member(a.AgentID) == nil {
			continue
		}
		out = append(out, domain.GroupAssignment{AgentID: a.AgentID, Task: strings.TrimSpace(a.Task)})
	}
	kind := strings.ToLower(strings.TrimSpace(plan.Kind))
	if !slices.Contains(labels, kind) {
		kind = ""
	}
	return out, plan.Sequential && len(out) > 1, kind
}

// kindLabels are the platform labels for what the lead judged a task to be.
var kindLabels = map[string]string{
	domain.GroupKindInvestigate: "investigation",
	domain.GroupKindBug:         "bug",
	domain.GroupKindFeature:     "feature",
}

// labelTask writes the lead's judgement back as a label, when the task's
// binding may write and the platform takes labels. It never stops the run.
func (s *Server) labelTask(ctx context.Context, task *domain.Task, kind string) {
	label := kindLabels[kind]
	if label == "" || task.Provider == "" || task.Provider == "local" || containsFold(task.Labels, label) {
		return
	}
	binding, _ := s.store.FindBinding(ctx, task.Provider, task.Instance)
	if binding == nil || binding.Direction == "read" {
		return
	}
	ad, ok := s.integrations.Get(task.Provider)
	if !ok || ad.Work == nil {
		return
	}
	writer, ok := integration.As[integration.LabelWriter](ad.Work)
	if !ok {
		return
	}
	cred := s.providerCredential(ctx, task.Provider, binding.ConnectionID)
	cred = s.accountCredential(ctx, task.Provider, binding.AccountID, cred)
	if err := writer.AddLabel(ctx, domain.WorkRef{
		Provider: task.Provider, Instance: task.Instance, Type: task.WorkType, ID: task.WorkID, URL: task.URL,
	}, cred, label); err != nil {
		s.log.Warn("label task", "task", task.ID, "label", label, "err", err)
	}
}

func planNote(gr *domain.GroupRun, t *team) string {
	var b strings.Builder
	mode := "in parallel"
	if gr.Sequential {
		mode = "one after another"
	}
	if gr.Kind != "" {
		fmt.Fprintf(&b, "Kind: %s\n", gr.Kind)
	}
	fmt.Fprintf(&b, "Plan (%s):", mode)
	for _, a := range gr.Planned {
		task := a.Task
		if task == "" {
			task = "the whole task"
		}
		fmt.Fprintf(&b, "\n- %s: %s", t.name(a.AgentID), task)
	}
	return b.String()
}

// stepWork runs the step's parts: the lead's plan, or the step's own agent.
// Each member reads the results of earlier steps; with a sequential plan,
// also the parts before its own.
func (s *Server) stepWork(ctx context.Context, gr *domain.GroupRun, task *domain.Task, t *team, flow domain.Flow, step domain.FlowStep) (bool, error) {
	if len(partsOf(gr, func(p int) bool { return p == gr.Step })) == 0 {
		if step.Slot != "" {
			gr.Assignments = append(gr.Assignments, domain.GroupAssignment{AgentID: t.fill(step.Slot), Task: step.Ask, Step: gr.Step})
		} else {
			planned := gr.Planned
			if len(planned) == 0 {
				planned = []domain.GroupAssignment{{AgentID: t.lead}}
			}
			for _, a := range planned {
				gr.Assignments = append(gr.Assignments, domain.GroupAssignment{AgentID: a.AgentID, Task: a.Task, Step: gr.Step})
			}
		}
	}
	base, err := s.taskPrompt(ctx, task, "")
	if err != nil {
		return false, err
	}
	earlierSteps, _, err := s.assignmentResults(ctx, partsOf(gr, func(p int) bool { return p < gr.Step }), t)
	if err != nil {
		return false, err
	}
	plan, err := s.planBrief(ctx, gr, t, flow)
	if err != nil {
		return false, err
	}
	sequential := (gr.Sequential && step.Slot == "") || s.crossesMachines(ctx, gr)
	var before []domain.GroupAssignment
	for i := range gr.Assignments {
		a := &gr.Assignments[i]
		if a.Step != gr.Step {
			continue
		}
		if a.RunID != "" {
			before = append(before, *a)
			continue
		}
		var earlier string
		if sequential {
			// One after another: start this part only once the parts before it are done.
			results, done, err := s.assignmentResults(ctx, before, t)
			if !done || err != nil {
				return false, err
			}
			earlier = results
		}
		role := domain.RoleImplementer
		if m := t.member(a.AgentID); m != nil && m.Role != "" {
			role = m.Role
		}
		prompt := t.brief(a.AgentID, role) + "\nTask:\n" + base + "\n" + plan
		if a.Task != "" {
			if step.Slot != "" {
				prompt += "\nYour part in this step:\n" + a.Task + "\n"
			} else {
				prompt += "\nYour part, assigned by the lead:\n" + a.Task + "\n"
			}
		}
		if earlierSteps != "" {
			prompt += "\nResults of the earlier steps:\n" + earlierSteps
		}
		if earlier != "" {
			prompt += "\nResults of the parts before yours:\n" + earlier
		}
		prompt += approvalNote(gr)
		prompt += publishNote(gr, task)
		if gr.Feedback != "" {
			prompt += "\nThe reviewer asked for changes to the previous attempt:\n" + gr.Feedback + "\n"
			if gr.Repo != "" && flowOf(gr).OpensPullRequest() {
				// The pull request shows every round's changes, so its
				// description must too, not only this round's fix.
				prompt += reworkReport
			}
		}
		prompt += t.memoryHint()
		run, err := s.memberRun(ctx, gr, task, a.AgentID, role, prompt)
		if errors.Is(err, errHandingOff) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		a.RunID = run.ID
		if sequential {
			return false, nil
		}
		before = append(before, *a)
	}
	mine := partsOf(gr, func(p int) bool { return p == gr.Step })
	if _, done, err := s.assignmentResults(ctx, mine, t); !done || err != nil {
		return false, err
	}
	for _, a := range mine {
		output, _, _ := s.runResult(ctx, a.RunID, t.name(a.AgentID))
		s.addTeamNote(ctx, task.ID, t.name(a.AgentID), trimOutput(output))
		s.keepMemories(ctx, gr.GroupID, a.RunID, output)
	}
	return nextStep(gr, step), nil
}

// partsOf returns the parts whose step matches.
func partsOf(gr *domain.GroupRun, match func(step int) bool) []domain.GroupAssignment {
	var out []domain.GroupAssignment
	for _, a := range gr.Assignments {
		if match(a.Step) {
			out = append(out, a)
		}
	}
	return out
}

// planBrief gives a member the lead's plan, and says when a person already
// approved it. A member in a step the flow names gets no part from the lead,
// and a task that asks for a plan first would otherwise have it plan again
// instead of doing the work.
func (s *Server) planBrief(ctx context.Context, gr *domain.GroupRun, t *team, flow domain.Flow) (string, error) {
	if gr.PlanRunID == "" {
		return "", nil
	}
	output, _, err := s.runResult(ctx, gr.PlanRunID, t.name(t.lead))
	if err != nil {
		return "", err
	}
	plan := strings.TrimSpace(jsonBlock.ReplaceAllString(output, ""))
	if plan == "" {
		return "", nil
	}
	out := "\nThe lead's plan:\n" + truncate(plan, 4000) + "\n"
	if planConfirmed(gr, flow) {
		out += "\nA person has approved this plan. Do the work now: do not propose a plan again or wait for another confirmation.\n"
	}
	return out, nil
}

// planConfirmed tells whether a person step before the current one ran for
// this kind of task, so the plan carried a person's approval.
func planConfirmed(gr *domain.GroupRun, flow domain.Flow) bool {
	for i := 0; i < gr.Step && i < len(flow.Steps); i++ {
		if step := flow.Steps[i]; step.Kind == domain.FlowPerson && step.RunsFor(gr.Kind) {
			return true
		}
	}
	return false
}

// doneParts are the parts that have run, for review and summary.
func doneParts(gr *domain.GroupRun) []domain.GroupAssignment {
	var out []domain.GroupAssignment
	for _, a := range gr.Assignments {
		if a.RunID != "" {
			out = append(out, a)
		}
	}
	return out
}

func (s *Server) stepReview(ctx context.Context, gr *domain.GroupRun, task *domain.Task, t *team, flow domain.Flow, step domain.FlowStep) (bool, error) {
	reviewer := t.fill(step.Slot)
	if reviewer == "" {
		return nextStep(gr, step), nil
	}
	if gr.ReviewRunID == "" {
		base, err := s.taskPrompt(ctx, task, "")
		if err != nil {
			return false, err
		}
		results, _, err := s.assignmentResults(ctx, doneParts(gr), t)
		if err != nil {
			return false, err
		}
		prompt := t.brief(reviewer, domain.RoleReviewer) + "\nTask:\n" + base + "\n" + approvalNote(gr) + "\nYour teammates' results:\n" + results + "\n" + reviewInstructions + t.memoryHint()
		run, err := s.memberRun(ctx, gr, task, reviewer, domain.RoleReviewer, prompt)
		if errors.Is(err, errHandingOff) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		gr.ReviewRunID = run.ID
		return false, nil
	}
	output, done, err := s.runResult(ctx, gr.ReviewRunID, t.name(reviewer))
	if !done || err != nil {
		return false, err
	}
	s.keepMemories(ctx, gr.GroupID, gr.ReviewRunID, output)
	s.addTeamNote(ctx, task.ID, t.name(reviewer), trimOutput(output))
	work := sendBackTo(flow, gr.Step, gr.Kind)
	if approved(output) || work < 0 {
		return nextStep(gr, step), nil
	}
	if gr.Round+1 >= step.MaxRounds() {
		// Unfinished work must not read as done or be published: a person
		// decides what happens next.
		return false, fmt.Errorf("the review still asks for changes after %d rounds: %s", step.MaxRounds(), truncate(lastVerdict(output), 300))
	}
	// Back to the work step, which runs again with the reviewer's feedback;
	// the steps after it run again too.
	gr.Round++
	gr.Feedback = trimOutput(output)
	gr.ReviewRunID = ""
	for i := range gr.Assignments {
		if gr.Assignments[i].Step >= work && gr.Assignments[i].Step < gr.Step {
			gr.Assignments[i].RunID = ""
		}
	}
	gr.Step = work
	return true, nil
}

// sendBackTo is the step a verdict sends the flow back to: the one it names,
// or the last step before it that changes the work for a task with this
// label, or -1. An unlabelled task ("") goes back only to unlimited steps.
func sendBackTo(flow domain.Flow, at int, label string) int {
	if back := flow.Steps[at].Back; back != "" {
		return stepIndex(flow, back)
	}
	for i := at - 1; i >= 0; i-- {
		step := flow.Steps[i]
		if !step.Changes() {
			continue
		}
		if label == "" && len(step.When) == 0 || label != "" && step.RunsFor(label) {
			return i
		}
	}
	return -1
}

const reviewInstructions = `Review the work against the task: check it is correct and complete, not how
it is phrased. Your teammates' code changes are in your working directory:
read them with git status and git diff. Work handed over from another
machine is already committed on this branch, so also compare it with the
base: git log origin/HEAD..HEAD and git diff origin/HEAD...HEAD. End with
exactly one line:
VERDICT: APPROVED
or
VERDICT: CHANGES followed by what must change.`

var verdictLine = regexp.MustCompile(`(?im)^\W*VERDICT:\s*(\w+)`)

// verdictLineWhole is a verdict line to its end.
var verdictLineWhole = regexp.MustCompile(`(?im)^[^\w\n]*VERDICT:.*$`)

// lastVerdict is the reviewer's verdict line, or its whole reply without one.
func lastVerdict(output string) string {
	lines := verdictLine.FindAllStringIndex(output, -1)
	if len(lines) == 0 {
		return strings.TrimSpace(output)
	}
	rest := output[lines[len(lines)-1][0]:]
	if i := strings.IndexByte(rest, '\n'); i >= 0 {
		rest = rest[:i]
	}
	return strings.TrimSpace(rest)
}

// approved reads the reviewer's verdict. Without one the work stands: an
// unclear review is not a reason to redo it.
func approved(output string) bool {
	matches := verdictLine.FindAllStringSubmatch(output, -1)
	if len(matches) == 0 {
		return true
	}
	return !strings.EqualFold(matches[len(matches)-1][1], "CHANGES")
}

// stepSummary has the lead sum up when more than one part was done.
func (s *Server) stepSummary(ctx context.Context, gr *domain.GroupRun, task *domain.Task, t *team, step domain.FlowStep) (bool, error) {
	parts := doneParts(gr)
	if len(parts) <= 1 {
		return nextStep(gr, step), nil
	}
	author := t.fill(step.Slot)
	if gr.SummaryRunID == "" {
		base, err := s.taskPrompt(ctx, task, "")
		if err != nil {
			return false, err
		}
		results, _, err := s.assignmentResults(ctx, parts, t)
		if err != nil {
			return false, err
		}
		prompt := t.brief(author, domain.RoleLead) + "\nTask:\n" + base + "\n\nYour team's results:\n" + results +
			"\nSum up the result for whoever asked for this task: what was done, where, and what is still open."
		if gr.Repo != "" && flowOf(gr).OpensPullRequest() {
			prompt += "\nThis becomes the pull request's description: " + reportHint
		}
		prompt += t.memoryHint()
		run, err := s.memberRun(ctx, gr, task, author, domain.RoleLead, prompt)
		if errors.Is(err, errHandingOff) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		gr.SummaryRunID = run.ID
		return false, nil
	}
	output, done, err := s.runResult(ctx, gr.SummaryRunID, t.name(author))
	if !done || err != nil {
		return false, err
	}
	s.keepMemories(ctx, gr.GroupID, gr.SummaryRunID, output)
	return nextStep(gr, step), nil
}

// runResult reports whether a run has ended and, if it succeeded, its reply.
// A run that did not succeed fails the group run.
func (s *Server) runResult(ctx context.Context, runID, who string) (string, bool, error) {
	run, err := s.store.GetRun(ctx, runID)
	if err != nil {
		return "", false, err
	}
	if run == nil {
		return "", true, fmt.Errorf("%s's run %s is gone", who, runID)
	}
	if !run.Status.Terminal() {
		return "", false, nil
	}
	if run.Status != domain.RunSucceeded {
		return "", true, fmt.Errorf("%s's run %s %s", who, runID, run.Status)
	}
	return s.agentOutput(ctx, runID), true, nil
}

// agentOutput is what the agent said in a run, or the end of it when long.
func (s *Server) agentOutput(ctx context.Context, runID string) string {
	const most = 64 * 1024
	events, err := s.store.ListEventsTail(ctx, runID, 500)
	if err != nil {
		return ""
	}
	var said []string
	for _, event := range events {
		if event.Type != "agent.message.complete" {
			continue
		}
		if role, _ := event.Payload["role"].(string); role != "assistant" {
			continue
		}
		if text, _ := event.Payload["text"].(string); text != "" {
			said = append(said, text)
		}
	}
	out := strings.Join(said, "\n\n")
	return out[max(0, len(out)-most):]
}

// assignmentResults quotes each finished part for the next prompt. done is
// false while any part is still running.
func (s *Server) assignmentResults(ctx context.Context, items []domain.GroupAssignment, t *team) (string, bool, error) {
	var b strings.Builder
	for _, a := range items {
		if a.RunID == "" {
			return "", false, nil
		}
		output, done, err := s.runResult(ctx, a.RunID, t.name(a.AgentID))
		if err != nil {
			return "", true, err
		}
		if !done {
			return "", false, nil
		}
		task := a.Task
		if task == "" {
			task = "the whole task"
		}
		fmt.Fprintf(&b, "\n### %s: %s\n%s\n", t.name(a.AgentID), task, trimOutput(output))
	}
	return b.String(), true, nil
}

// memberRun starts a member's run in the group's worktree: the first run
// with a repository makes it and later runs work in it, so a reviewer reads
// the implementer's changes and a second round builds on the first.
//
// A member on another machine first waits for the work to be handed over
// (errHandingOff); see handOver.
func (s *Server) memberRun(ctx context.Context, gr *domain.GroupRun, task *domain.Task, agentID, role, prompt string) (*domain.Run, error) {
	h, err := s.handOver(ctx, gr, task, agentID)
	if err != nil {
		return nil, err
	}
	run, err := s.newTaskRun(ctx, task, agentID, role, gr.Repo, h.base, h.branch, prompt)
	if err != nil {
		return nil, err
	}
	if h.pinTo != "" {
		if err := s.store.PinRun(ctx, run.ID, h.pinTo); err != nil {
			s.log.Warn("pin member run to the group's machine", "run", run.ID, "err", err)
		}
	}
	if gr.Repo != "" && (gr.WorktreeRunID == "" || h.moves) {
		gr.WorktreeRunID = run.ID
	}
	return run, nil
}

func trimOutput(text string) string {
	text = strings.TrimSpace(text)
	if len(text) > groupOutputLimit {
		text = "…" + text[len(text)-groupOutputLimit:]
	}
	return text
}

// addTeamNote posts to the task's notes, the board every later run reads.
func (s *Server) addTeamNote(ctx context.Context, taskID, author, body string) {
	if strings.TrimSpace(body) == "" {
		return
	}
	note := &domain.TaskNote{ID: "note_" + ulid.Make().String(), TaskID: taskID, Author: author, Body: body, CreatedAt: time.Now().UTC()}
	if err := s.store.AddTaskNote(ctx, note); err != nil {
		s.log.Warn("add team note", "task", taskID, "err", err)
	}
}

// Leading markup only within the line: \W also matches newlines and
// non-ASCII text, which let a match swallow the lines before it.
var memoryLine = regexp.MustCompile(`(?m)^[^\w\n]*MEMORY:[ \t]*(.+)$`)

// keepMemories stores the lessons a run marked with MEMORY: lines.
func (s *Server) keepMemories(ctx context.Context, groupID, runID, output string) {
	if groupID == "" {
		// Lessons are a group's; agents in a flow without one keep none.
		return
	}
	existing, _ := s.store.ListGroupMemories(ctx, groupID, 200)
	known := map[string]bool{}
	for _, m := range existing {
		known[strings.ToLower(m.Body)] = true
	}
	kept := 0
	for _, match := range memoryLine.FindAllStringSubmatch(output, -1) {
		body := strings.Trim(strings.TrimSpace(match[1]), "`")
		if body == "" || known[strings.ToLower(body)] || len(body) > 500 {
			continue
		}
		if err := s.store.AddGroupMemory(ctx, &domain.GroupMemory{GroupID: groupID, Body: body, Source: runID}); err != nil {
			s.log.Warn("keep group memory", "group", groupID, "err", err)
			return
		}
		known[strings.ToLower(body)] = true
		if kept++; kept == groupMemoriesPerRun {
			return
		}
	}
}

// firstGroupRun is the first run a group run started, for callers that
// report one run.
func (s *Server) firstGroupRun(ctx context.Context, gr *domain.GroupRun) *domain.Run {
	id := gr.PlanRunID
	if id == "" && len(gr.Assignments) > 0 {
		id = gr.Assignments[0].RunID
	}
	if id == "" {
		return nil
	}
	run, _ := s.store.GetRun(ctx, id)
	return run
}

// ---- handlers ----

func (s *Server) createGroupRun(w http.ResponseWriter, r *http.Request) {
	task, err := s.store.GetTask(r.Context(), chi.URLParam(r, "id"))
	if err != nil || task == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "task not found")
		return
	}
	if !s.requireTask(w, r, task) {
		return
	}
	var req struct {
		GroupID string `json:"groupId"`
		Repo    string `json:"repo"`
		Prompt  string `json:"prompt"`
		// FlowID runs a flow without a group: AgentID fills every slot
		// Slots leaves empty.
		FlowID  string            `json:"flowId"`
		AgentID string            `json:"agentId"`
		Slots   map[string]string `json:"slots"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	var (
		group *domain.Group
		flow  *domain.Flow
	)
	if req.FlowID != "" {
		if req.GroupID != "" {
			writeErr(w, http.StatusBadRequest, "E_FLOW", "a group works in its own flow; start a flow with agents instead")
			return
		}
		if flow, err = s.flowByID(r.Context(), task.WorkspaceID, req.FlowID); err != nil {
			writeErr(w, http.StatusBadRequest, "E_FLOW", err.Error())
			return
		}
	} else {
		if req.GroupID == "" {
			req.GroupID = task.AssigneeGroupID
		}
		group, err = s.store.GetGroup(r.Context(), req.GroupID)
		if err != nil || group == nil || group.WorkspaceID != task.WorkspaceID {
			writeErr(w, http.StatusBadRequest, "E_GROUP", "group not found in this workspace")
			return
		}
	}
	if task.ActiveRuns > 0 {
		writeErr(w, http.StatusConflict, "E_ACTIVE", "task is already running")
		return
	}
	if task.ExecutionState == domain.TaskExecutionPending || task.ExecutionState == domain.TaskExecutionBlocked {
		writeErr(w, http.StatusConflict, "E_NOT_READY", "task is waiting on dependencies or a decision gate")
		return
	}
	// On the task's notes every member reads it, in every step.
	s.addTeamNote(r.Context(), task.ID, userOf(r), req.Prompt)
	var gr *domain.GroupRun
	if flow != nil {
		gr, err = s.startFlowRun(r.Context(), task, flow, req.AgentID, req.Slots, req.Repo)
	} else {
		gr, err = s.startGroupRun(r.Context(), task, group.ID, req.Repo)
	}
	if errors.Is(err, errGroupRunActive) {
		writeErr(w, http.StatusConflict, "E_ACTIVE", err.Error())
		return
	}
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "E_GROUP", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, gr)
}

func (s *Server) listTaskGroupRuns(w http.ResponseWriter, r *http.Request) {
	task, err := s.store.GetTask(r.Context(), chi.URLParam(r, "id"))
	if err != nil || task == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "task not found")
		return
	}
	if !s.requireTask(w, r, task) {
		return
	}
	items, err := s.store.ListGroupRuns(r.Context(), task.ID, "")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if items == nil {
		items = []*domain.GroupRun{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// cancelGroupRun stops a group run and the member runs still going.
func (s *Server) cancelGroupRun(w http.ResponseWriter, r *http.Request) {
	s.groupMu.Lock()
	defer s.groupMu.Unlock()
	gr, err := s.store.GetGroupRun(r.Context(), chi.URLParam(r, "id"))
	if err != nil || gr == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "group run not found")
		return
	}
	if !s.requireWorkspace(w, r, gr.WorkspaceID) {
		return
	}
	if gr.Status != domain.GroupRunRunning {
		writeErr(w, http.StatusConflict, "E_STATE", "group run is not running")
		return
	}
	ids := []string{gr.PlanRunID, gr.ReviewRunID, gr.SummaryRunID}
	for _, a := range gr.Assignments {
		ids = append(ids, a.RunID)
	}
	for _, id := range ids {
		if id != "" {
			s.cancelRunNow(r.Context(), id, "group")
		}
	}
	gr.Status = domain.GroupRunCancelled
	if err := s.store.UpdateGroupRun(r.Context(), gr); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, gr)
}
