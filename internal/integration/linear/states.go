package linear

import (
	"context"
	"fmt"
	"strings"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

type stateNodes struct {
	Nodes []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Type string `json:"type"`
	} `json:"nodes"`
}

func (s stateNodes) states() []integration.State {
	out := make([]integration.State, 0, len(s.Nodes))
	for _, n := range s.Nodes {
		out = append(out, integration.State{ID: n.ID, Name: n.Name, Group: n.Type})
	}
	return out
}

// ListStates implements integration.StateLister: a team's workflow states.
// Linear's state types (backlog, unstarted, started, completed, canceled)
// are the groups.
func (a *Adapter) ListStates(ctx context.Context, cred integration.Credential, team string) ([]integration.State, error) {
	var out struct {
		Teams struct {
			Nodes []struct {
				States stateNodes `json:"states"`
			} `json:"nodes"`
		} `json:"teams"`
	}
	query := `query States($key: String!) { teams(filter: {key: {eq: $key}}) { nodes { states { nodes { id name type } } } } }`
	if err := a.graphql(ctx, cred, query, map[string]any{"key": team}, &out); err != nil {
		return nil, fmt.Errorf("linear states: %w", err)
	}
	if len(out.Teams.Nodes) == 0 {
		return nil, fmt.Errorf("linear states: team %q not found", team)
	}
	return out.Teams.Nodes[0].States.states(), nil
}

// stateAliases maps the generic targets the core may send to a state type.
var stateAliases = map[string]string{
	"todo": "unstarted", "open": "unstarted", "opened": "unstarted", "reopen": "unstarted",
	"in_progress": "started", "done": "completed", "closed": "completed", "close": "completed",
	"cancelled": "canceled",
}

// Transition implements integration.WorkWriter. to is a state ID (what the
// core resolves from ListStates), a state name, or a state type.
func (a *Adapter) Transition(ctx context.Context, work domain.WorkRef, cred integration.Credential, to string) error {
	var issue struct {
		Issue struct {
			Team struct {
				States stateNodes `json:"states"`
			} `json:"team"`
		} `json:"issue"`
	}
	query := `query IssueStates($id: String!) { issue(id: $id) { team { states { nodes { id name type } } } } }`
	if err := a.graphql(ctx, cred, query, map[string]any{"id": work.ID}, &issue); err != nil {
		return fmt.Errorf("linear transition: %w", err)
	}
	stateID := pickState(issue.Issue.Team.States.states(), to)
	if stateID == "" {
		return fmt.Errorf("linear transition: no state matches %q", to)
	}
	var updated struct {
		IssueUpdate struct {
			Success bool `json:"success"`
		} `json:"issueUpdate"`
	}
	mutation := `mutation Transition($id: String!, $stateId: String!) { issueUpdate(id: $id, input: {stateId: $stateId}) { success } }`
	if err := a.graphql(ctx, cred, mutation, map[string]any{"id": work.ID, "stateId": stateID}, &updated); err != nil {
		return fmt.Errorf("linear transition: %w", err)
	}
	if !updated.IssueUpdate.Success {
		return fmt.Errorf("linear transition: not updated")
	}
	return nil
}

func pickState(states []integration.State, to string) string {
	for _, s := range states {
		if s.ID == to {
			return s.ID
		}
	}
	for _, s := range states {
		if strings.EqualFold(s.Name, to) {
			return s.ID
		}
	}
	group := strings.ToLower(to)
	if alias, ok := stateAliases[group]; ok {
		group = alias
	}
	for _, s := range states {
		if s.Group == group {
			return s.ID
		}
	}
	return ""
}
