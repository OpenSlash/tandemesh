package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// flowDraftAttempts is how many times the lead drafts a flow: the first
// draft and up to two fixes of what the checks found.
const flowDraftAttempts = 3

// flowDraft is a flow the group's lead proposed from the charter. It is
// never saved by itself: a person reviews it in the editor and saves it.
type flowDraft struct {
	Status  string            `json:"status"` // drafting, ready or failed
	RunID   string            `json:"runId"`
	Attempt int               `json:"attempt"`
	Flow    *domain.GroupFlow `json:"flow,omitempty"`
	// Spec is the draft in the steps every flow uses, for the editor.
	Spec *domain.Flow `json:"spec,omitempty"`
	// Notes is the lead's explanation of the draft.
	Notes  string   `json:"notes,omitempty"`
	Errors []string `json:"errors"`
	Error  string   `json:"error,omitempty"`
}

const flowDraftInstructions = `Turn the team charter above into the flow the team works every task in.
A flow is a list of steps run top to bottom. Step kinds:
- "plan": the lead judges the task's kind (investigate, bug or feature) and
  splits the work. At most one, and it must be the first step.
- "confirm": a person approves the plan. Never give it an agent.
- "work": members do the work. Without "agentId" the lead's plan decides who;
  with "agentId", that member does what "prompt" says.
- "review": a reviewer checks the work; asking for changes sends it back to
  the work step before it, at most "maxRounds" times (1 to 5).
  Only a member whose role is reviewer may review.
- "summary": the lead sums up the results.
"when" limits a step to task kinds; leave it out to run the step for every task.
Rules: feature tasks must reach a confirm step before any work step, bug and
feature tasks must reach a work step, and every "agentId" must be a member id
listed above. Follow what the charter says about order and who does what;
where it says nothing, keep plan, confirm features, work, review, summary.
Explain the flow in a few short lines, then end with a JSON block:
` + "```json" + `
{"steps": [{"kind": "plan"}, {"kind": "confirm", "when": ["feature"]}, {"kind": "work"}]}
` + "```"

// draftGroupFlow asks the group's lead to draft a flow from the charter.
func (s *Server) draftGroupFlow(w http.ResponseWriter, r *http.Request) {
	group := s.groupFor(w, r)
	if group == nil {
		return
	}
	if strings.TrimSpace(group.Description) == "" {
		writeErr(w, http.StatusBadRequest, "E_CHARTER", "write the team charter first")
		return
	}
	t, err := s.loadTeam(r.Context(), group.ID)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "E_GROUP", err.Error())
		return
	}
	run, err := s.flowDraftRun(r.Context(), t, flowDraftPrompt(t))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	draft := &flowDraft{Status: "drafting", RunID: run.ID, Attempt: 1, Errors: []string{}}
	s.flowDrafts.Store(group.ID, draft)
	writeJSON(w, http.StatusAccepted, draft)
}

// getGroupFlowDraft reports the draft, moving it on when its run finished:
// a draft that fails the checks goes back to the lead with the problems.
func (s *Server) getGroupFlowDraft(w http.ResponseWriter, r *http.Request) {
	group := s.groupFor(w, r)
	if group == nil {
		return
	}
	value, ok := s.flowDrafts.Load(group.ID)
	if !ok {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "no draft for this group")
		return
	}
	draft := value.(*flowDraft)
	// Two polls at once must not both start a fix.
	s.groupMu.Lock()
	defer s.groupMu.Unlock()
	if draft.Status == "drafting" {
		if err := s.advanceFlowDraft(r.Context(), group, draft); err != nil {
			draft.Status, draft.Error = "failed", err.Error()
		}
	}
	writeJSON(w, http.StatusOK, draft)
}

func (s *Server) advanceFlowDraft(ctx context.Context, group *domain.Group, draft *flowDraft) error {
	t, err := s.loadTeam(ctx, group.ID)
	if err != nil {
		return err
	}
	output, done, err := s.runResult(ctx, draft.RunID, t.name(t.lead))
	if !done || err != nil {
		return err
	}
	draft.Notes = strings.TrimSpace(jsonBlock.ReplaceAllString(output, ""))
	flow, errs := checkDraft(output, t)
	if len(errs) > 0 && draft.Attempt < flowDraftAttempts {
		prompt := flowDraftPrompt(t) + "\n\nYour previous draft:\n" + trimOutput(output) +
			"\n\nIt failed these checks; fix them and send the whole flow again:\n- " + strings.Join(errs, "\n- ")
		run, err := s.flowDraftRun(ctx, t, prompt)
		if err != nil {
			return err
		}
		draft.RunID = run.ID
		draft.Attempt++
		return nil
	}
	draft.Status, draft.Flow, draft.Errors = "ready", flow, errs
	if flow != nil {
		spec := flow.Flow()
		draft.Spec = &spec
	}
	if draft.Errors == nil {
		draft.Errors = []string{}
	}
	return nil
}

// checkDraft reads the flow from the lead's reply and checks it.
func checkDraft(output string, t *team) (*domain.GroupFlow, []string) {
	raw := ""
	if blocks := jsonBlock.FindAllStringSubmatch(output, -1); len(blocks) > 0 {
		raw = blocks[len(blocks)-1][1]
	}
	var flow domain.GroupFlow
	if err := json.Unmarshal([]byte(raw), &flow); err != nil {
		return nil, []string{"the reply has no JSON block with the flow"}
	}
	flow.Normalize()
	return &flow, flow.Validate(t.roles())
}

func flowDraftPrompt(t *team) string {
	var b strings.Builder
	fmt.Fprintf(&b, "You are %s, the lead of the team %q.\n\nTeam members (id, role):\n", t.name(t.lead), t.group.Name)
	for _, m := range t.members {
		role := m.Role
		if role == "" {
			role = domain.RoleImplementer
		}
		fmt.Fprintf(&b, "- %s: id %s, %s\n", t.name(m.AgentID), m.AgentID, role)
	}
	b.WriteString("\nTeam charter (a member mentioned as <@id> is the member with that id):\n")
	b.WriteString(strings.TrimSpace(t.group.Description))
	b.WriteString("\n\n" + flowDraftInstructions)
	return b.String()
}

// flowDraftRun starts the lead on a draft. It belongs to no task: it only
// reads the charter and answers.
func (s *Server) flowDraftRun(ctx context.Context, t *team, prompt string) (*domain.Run, error) {
	id := "run_" + ulid.Make().String()
	title := "Draft the flow of " + t.group.Name
	run := &domain.Run{
		ID:          id,
		WorkspaceID: t.group.WorkspaceID,
		Work:        domain.WorkRef{Provider: "tandemesh", Type: "group-flow", ID: t.group.ID},
		Snapshot:    domain.Snapshot{Title: title, Body: prompt},
		AgentID:     t.lead,
		Status:      domain.RunQueued,
		Prompt:      prompt,
		CreatedAt:   time.Now().UTC(),
	}
	if err := s.store.CreateRun(ctx, run); err != nil {
		return nil, err
	}
	_, _ = s.store.AppendEvent(ctx, run.ID, domain.EventRunCreated, map[string]any{"provider": "tandemesh", "agent": run.AgentID})
	return run, nil
}
