package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// flowSpecDraft is a flow an agent proposed from what a person described.
// It is never saved by itself: the person reviews it and saves it.
type flowSpecDraft struct {
	ID      string       `json:"id"`
	Status  string       `json:"status"` // drafting, ready or failed
	RunID   string       `json:"runId"`
	Attempt int          `json:"attempt"`
	Flow    *domain.Flow `json:"flow,omitempty"`
	// Notes is the agent's explanation of the draft.
	Notes  string   `json:"notes,omitempty"`
	Errors []string `json:"errors"`
	Error  string   `json:"error,omitempty"`

	workspaceID, agentID, description string
	mu                                sync.Mutex
}

const flowSpecDraftInstructions = `Turn the description above into a flow: the steps agents and people
take a task through. Steps run top to bottom. Step fields:
- "kind": "agent", "person" or "publish".
- "slot" (agent steps): who does the step, as a role, not an agent:
  "implementer", "reviewer", "lead", or a short name of your own.
  Agents are chosen for each slot when a task starts.
- "access" (agent steps): "change" to change files, "read" to only read.
- "result" (agent steps): leave it out to hand the reply to later steps, or
  "verdict" to pass the work or send it back with what must change, at most
  "rounds" times (1 to 5). A verdict goes back to the last step before it
  that changes files, or to the agent step whose "id" is in "back".
- "ask" (agent steps): what the step does. Leave it out for the task itself,
  or for a verdict's built-in review.
- A "person" step waits for a person, who approves or sends the flow back to
  the agent step whose "id" is in "back".
- A "publish" step comes last: "pullRequest": true opens a draft pull
  request, "comment": true posts the result on the task's source. Without
  either, the changes stay on the machine for a person to check and push.
Give every step a short "id". Use as few steps as the description needs.
Explain the flow in a few short lines, then end with a JSON block:
` + "```json" + `
{"name": "Work and review", "steps": [{"id": "work", "kind": "agent", "slot": "implementer"}, {"id": "review", "kind": "agent", "slot": "reviewer", "access": "read", "result": "verdict", "rounds": 3}, {"id": "publish", "kind": "publish"}]}
` + "```"

// draftFlow asks an agent to draft a flow from a description.
func (s *Server) draftFlow(w http.ResponseWriter, r *http.Request) {
	var req struct {
		WorkspaceID string `json:"workspaceId"`
		AgentID     string `json:"agentId"`
		Description string `json:"description"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if req.WorkspaceID == "" {
		req.WorkspaceID = "ws_default"
	}
	if !s.requireWorkspace(w, r, req.WorkspaceID) {
		return
	}
	req.Description = strings.TrimSpace(req.Description)
	if req.Description == "" {
		writeErr(w, http.StatusBadRequest, "E_DESCRIPTION", "describe the flow first")
		return
	}
	agent, err := s.store.GetAgent(r.Context(), req.AgentID)
	if err != nil || agent == nil || !s.agentInWorkspace(agent, req.WorkspaceID) {
		writeErr(w, http.StatusBadRequest, "E_AGENT", "agent not found in this workspace")
		return
	}
	draft := &flowSpecDraft{ID: "fdr_" + ulid.Make().String(), Status: "drafting", Attempt: 1, Errors: []string{},
		workspaceID: req.WorkspaceID, agentID: agent.ID, description: req.Description}
	run, err := s.flowSpecDraftRun(r.Context(), draft, flowSpecDraftPrompt(req.Description))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	draft.RunID = run.ID
	s.flowDrafts.Store(draft.ID, draft)
	writeJSON(w, http.StatusAccepted, draft)
}

// getFlowDraft reports a draft, moving it on when its run finished: a draft
// that fails the checks goes back to the agent with the problems.
func (s *Server) getFlowDraft(w http.ResponseWriter, r *http.Request) {
	value, ok := s.flowDrafts.Load(chi.URLParam(r, "id"))
	draft, isSpec := value.(*flowSpecDraft)
	if !ok || !isSpec || !s.requireWorkspace(w, r, draft.workspaceID) {
		if !ok || !isSpec {
			writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "no such draft")
		}
		return
	}
	draft.mu.Lock()
	defer draft.mu.Unlock()
	if draft.Status == "drafting" {
		if err := s.advanceFlowSpecDraft(r.Context(), draft); err != nil {
			draft.Status, draft.Error = "failed", err.Error()
		}
	}
	writeJSON(w, http.StatusOK, draft)
}

func (s *Server) advanceFlowSpecDraft(ctx context.Context, draft *flowSpecDraft) error {
	output, done, err := s.runResult(ctx, draft.RunID, draft.agentID)
	if !done || err != nil {
		return err
	}
	draft.Notes = strings.TrimSpace(jsonBlock.ReplaceAllString(output, ""))
	flow, errs := checkFlowDraft(output)
	if len(errs) > 0 && draft.Attempt < flowDraftAttempts {
		prompt := flowSpecDraftPrompt(draft.description) + "\n\nYour previous draft:\n" + trimOutput(output) +
			"\n\nIt failed these checks; fix them and send the whole flow again:\n- " + strings.Join(errs, "\n- ")
		run, err := s.flowSpecDraftRun(ctx, draft, prompt)
		if err != nil {
			return err
		}
		draft.RunID = run.ID
		draft.Attempt++
		return nil
	}
	draft.Status, draft.Flow, draft.Errors = "ready", flow, errs
	if draft.Errors == nil {
		draft.Errors = []string{}
	}
	return nil
}

// checkFlowDraft reads the flow from the agent's reply and checks it.
func checkFlowDraft(output string) (*domain.Flow, []string) {
	raw := ""
	if blocks := jsonBlock.FindAllStringSubmatch(output, -1); len(blocks) > 0 {
		raw = blocks[len(blocks)-1][1]
	}
	var flow domain.Flow
	if err := json.Unmarshal([]byte(raw), &flow); err != nil {
		return nil, []string{"the reply has no JSON block with the flow"}
	}
	flow.ID, flow.WorkspaceID, flow.CreatedAt, flow.UpdatedAt = "", "", time.Time{}, time.Time{}
	for i := range flow.Steps {
		if flow.Steps[i].ID == "" {
			flow.Steps[i].ID = fmt.Sprintf("step-%d", i+1)
		}
	}
	return &flow, flow.Validate()
}

func flowSpecDraftPrompt(description string) string {
	return "A person describes how agents and people should take a task. Their description:\n" +
		description + "\n\n" + flowSpecDraftInstructions
}

// flowSpecDraftRun starts the agent on a draft. It belongs to no task: it
// only reads the description and answers.
func (s *Server) flowSpecDraftRun(ctx context.Context, draft *flowSpecDraft, prompt string) (*domain.Run, error) {
	id := "run_" + ulid.Make().String()
	run := &domain.Run{
		ID:          id,
		WorkspaceID: draft.workspaceID,
		Work:        domain.WorkRef{Provider: "tandemesh", Type: "flow-draft", ID: draft.ID},
		Snapshot:    domain.Snapshot{Title: "Draft a flow", Body: prompt},
		AgentID:     draft.agentID,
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
