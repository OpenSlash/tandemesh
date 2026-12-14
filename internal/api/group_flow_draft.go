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

// flowDraftAttempts is how many times a flow is drafted: the first draft and
// up to two fixes of what the checks found.
const flowDraftAttempts = 3

// flowDraft is a flow drafted from a group's charter. It is never saved by
// itself: a person reviews it in the editor and saves it.
type flowDraft struct {
	Status  string       `json:"status"` // drafting, ready or failed
	RunID   string       `json:"runId"`
	Attempt int          `json:"attempt"`
	Spec    *domain.Flow `json:"spec,omitempty"`
	// Notes is the drafter's explanation of the draft.
	Notes  string   `json:"notes,omitempty"`
	Errors []string `json:"errors"`
	Error  string   `json:"error,omitempty"`

	drafter, drafterName string
}

const flowDraftInstructions = `A flow is a list of steps run top to bottom. Step fields:
- "id": short and unique.
- "kind": "agent", "person" or "publish".
- "slot" (agent steps): who does it: a member id listed above, or a role:
  "lead", "implementer" or "reviewer", taken by the member with that role.
- "access" (agent steps): "read" for a step that only reads; leave it out
  for a step that changes files.
- "result" (agent steps): leave it out to hand the reply to later steps, or:
  "parts": judge the task, give it one of "labels", and split the work into
  parts for members; a later agent step without a "slot" runs the parts. A
  flow splits the work once. "ends" lists labels for which the judgement
  alone answers the task, such as an investigation.
  "verdict": pass the work or send it back with what must change, at most
  "rounds" times (1 to 5); it goes back to the last step before it that
  changes files.
  "gather": sum up the parts that ran.
- "ask" (agent steps): what the step does. Leave it out for the task itself
  or a result's built-in instruction.
- "when": run the step only for tasks given one of these labels earlier.
- A "person" step waits for a person, who approves or sends the flow back to
  the agent step whose id is in "back".
- A "publish" step comes last: "pullRequest": true opens a draft pull
  request, "comment": true posts the result on the task's source. Without
  either, the changes stay on the machine for a person to check and push.
Follow what the charter says about order, who does what and when a person
decides; where it says nothing, keep the default flow below. Use as few
steps as the charter needs. Explain the flow in a few short lines, then end
with a JSON block. The default flow:
`

// draftGroupFlow has the flow drafted from the group's charter.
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
	draft := &flowDraft{Status: "drafting", Attempt: 1, Errors: []string{}}
	if draft.drafter, draft.drafterName, err = s.flowDrafter(r.Context(), t); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	run, err := s.flowDraftRun(r.Context(), t, draft, flowDraftPrompt(t))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	draft.RunID = run.ID
	s.flowDrafts.Store(group.ID, draft)
	writeJSON(w, http.StatusAccepted, draft)
}

// flowDrafter is who drafts: the assistant, when it works in the group's
// workspace, so drafting needs no member's time; else the group's lead.
func (s *Server) flowDrafter(ctx context.Context, t *team) (string, string, error) {
	assistant, err := s.findAssistant(ctx)
	if err != nil {
		return "", "", err
	}
	if assistant != nil && assistant.WorkspaceID == t.group.WorkspaceID {
		return assistant.ID, assistant.Name, nil
	}
	return t.lead, t.name(t.lead), nil
}

// getGroupFlowDraft reports the draft, moving it on when its run finished:
// a draft that fails the checks goes back to the drafter with the problems.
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
	output, done, err := s.runResult(ctx, draft.RunID, draft.drafterName)
	if !done || err != nil {
		return err
	}
	t, err := s.loadTeam(ctx, group.ID)
	if err != nil {
		return err
	}
	draft.Notes = strings.TrimSpace(jsonBlock.ReplaceAllString(output, ""))
	flow, errs := checkDraft(output, t)
	if len(errs) > 0 && draft.Attempt < flowDraftAttempts {
		prompt := flowDraftPrompt(t) + "\n\nYour previous draft:\n" + trimOutput(output) +
			"\n\nIt failed these checks; fix them and send the whole flow again:\n- " + strings.Join(errs, "\n- ")
		run, err := s.flowDraftRun(ctx, t, draft, prompt)
		if err != nil {
			return err
		}
		draft.RunID = run.ID
		draft.Attempt++
		return nil
	}
	draft.Status, draft.Spec, draft.Errors = "ready", flow, errs
	return nil
}

// checkDraft reads the flow from the drafter's reply and checks it against
// the group's members, as saving it would.
func checkDraft(output string, t *team) (*domain.Flow, []string) {
	raw := ""
	if blocks := jsonBlock.FindAllStringSubmatch(output, -1); len(blocks) > 0 {
		raw = blocks[len(blocks)-1][1]
	}
	var flow domain.Flow
	if err := json.Unmarshal([]byte(raw), &flow); err != nil {
		return nil, []string{"the reply has no JSON block with the flow"}
	}
	for i := range flow.Steps {
		if flow.Steps[i].ID == "" {
			flow.Steps[i].ID = fmt.Sprintf("step-%d", i+1)
		}
	}
	return &flow, ownFlowErrors(t, flow)
}

func flowDraftPrompt(t *team) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Draft the flow the team %q works every task in, from its charter.\n\nTeam members (id, role):\n", t.group.Name)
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
	// The default is written out from the flow itself, so it cannot drift.
	example, _ := json.Marshal(domain.DefaultGroupFlow(len(t.members), t.reviewer != "").Flow())
	b.WriteString("```json\n" + string(example) + "\n```")
	return b.String()
}

// flowDraftRun starts the drafter. The run belongs to no task: it only reads
// the charter and answers.
func (s *Server) flowDraftRun(ctx context.Context, t *team, draft *flowDraft, prompt string) (*domain.Run, error) {
	run := &domain.Run{
		ID:          "run_" + ulid.Make().String(),
		WorkspaceID: t.group.WorkspaceID,
		Work:        domain.WorkRef{Provider: "tandemesh", Type: "group-flow", ID: t.group.ID},
		Snapshot:    domain.Snapshot{Title: "Draft the flow of " + t.group.Name, Body: prompt},
		AgentID:     draft.drafter,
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
