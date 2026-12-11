package api

import (
	"net/http"
	"slices"
	"strings"

	"github.com/OpenSlash/tandemesh/internal/assistant"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/store"
)

// searchResults is what matches a query, by kind.
type searchResults struct {
	Tasks         []*domain.Task           `json:"tasks"`
	Groups        []*domain.Group          `json:"groups"`
	Agents        []*domain.Agent          `json:"agents"`
	Conversations []*domain.Conversation   `json:"conversations"`
	Automations   []*domain.Automation     `json:"automations"`
	Rules         []*domain.AssignmentRule `json:"rules"`
}

// searchLimit is how many results of one kind a search returns.
const searchLimit = 10

// search finds things by name in one workspace, or in all of them.
func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	workspaceID := r.URL.Query().Get("workspace")
	if workspaceID == "" {
		workspaceID = "ws_default"
	}
	scope, ok := s.scopeOf(w, r, workspaceID)
	if !ok {
		return
	}
	found := searchResults{
		Tasks: []*domain.Task{}, Groups: []*domain.Group{}, Agents: []*domain.Agent{},
		Conversations: []*domain.Conversation{}, Automations: []*domain.Automation{}, Rules: []*domain.AssignmentRule{},
	}
	if query == "" {
		writeJSON(w, http.StatusOK, found)
		return
	}
	if err := s.runSearch(r, query, scope, &found); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, found)
}

func (s *Server) runSearch(r *http.Request, query string, scope []string, found *searchResults) error {
	ctx := r.Context()
	lower := strings.ToLower(query)
	matches := func(texts ...string) bool {
		return slices.ContainsFunc(texts, func(text string) bool { return strings.Contains(strings.ToLower(text), lower) })
	}

	tasks, err := s.store.ListTasks(ctx, store.TaskFilter{Workspaces: scope, Query: query, Limit: 50})
	if err != nil {
		return err
	}
	// A title says more than a mention somewhere in the text.
	for _, inName := range []bool{true, false} {
		for _, task := range tasks {
			if matches(task.Title, task.WorkID) == inName {
				found.Tasks = append(found.Tasks, task)
			}
		}
	}

	agents, err := s.store.ListAgents(ctx, "")
	if err != nil {
		return err
	}
	for _, agent := range agents {
		inScope := slices.ContainsFunc(agentWorkspaces(agent), func(id string) bool { return slices.Contains(scope, id) })
		if inScope && agent.Role != assistant.Role && matches(agent.Name) {
			found.Agents = append(found.Agents, agent)
		}
	}

	for _, id := range scope {
		groups, err := s.store.ListGroups(ctx, id)
		if err != nil {
			return err
		}
		for _, group := range groups {
			if matches(group.Name, group.Description) {
				found.Groups = append(found.Groups, group)
			}
		}
		automations, err := s.store.ListAutomations(ctx, id)
		if err != nil {
			return err
		}
		for _, automation := range automations {
			if matches(automation.Name) {
				found.Automations = append(found.Automations, automation)
			}
		}
		rules, err := s.store.ListAssignmentRules(ctx, id)
		if err != nil {
			return err
		}
		for _, rule := range rules {
			if matches(rule.Name, rule.Instance) {
				found.Rules = append(found.Rules, rule)
			}
		}
	}

	// The most recent ones: an older conversation is found on its own page.
	conversations, _, err := s.store.ListConversations(ctx, scope, "", store.Page{Limit: 200})
	if err != nil {
		return err
	}
	for _, conversation := range conversations {
		if matches(conversation.Title) {
			found.Conversations = append(found.Conversations, conversation)
		}
	}

	found.Tasks = first(found.Tasks)
	found.Groups = first(found.Groups)
	found.Agents = first(found.Agents)
	found.Conversations = first(found.Conversations)
	found.Automations = first(found.Automations)
	found.Rules = first(found.Rules)
	return nil
}

func first[T any](items []T) []T {
	return items[:min(len(items), searchLimit)]
}
