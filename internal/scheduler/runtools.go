package scheduler

import (
	"context"
	"time"

	"github.com/OpenSlash/tandemesh/internal/agent"
	"github.com/OpenSlash/tandemesh/internal/assistant"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/store"
)

// RunTools is what a run's agent brings into its session. Both lease paths
// (the WebSocket offer and the HTTP long poll) send the same.
type RunTools struct {
	AskTools []string `json:"askTools"`
	// SkillDocs are the run's workspace skills. agentd saves them as files
	// and lists them in the prompt; the agent reads the ones it needs.
	SkillDocs  []SkillDoc        `json:"skillDocs"`
	Model      string            `json:"model,omitempty"`
	MCPServers []agent.MCPServer `json:"mcpServers"`
}

// SkillDoc is one skill as a run receives it.
type SkillDoc struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Body        string `json:"body"`
	// FilesChecksum identifies the files beside SKILL.md, which agentd
	// fetches once and keeps. Empty when there are none.
	FilesChecksum string `json:"filesChecksum,omitempty"`
}

// workspaceSkills returns the enabled skills of a workspace: every agent
// working there may use them.
func workspaceSkills(ctx context.Context, st *store.Store, workspaceID string) []SkillDoc {
	out := []SkillDoc{}
	items, err := st.ListSkills(ctx, workspaceID)
	if err != nil {
		return out
	}
	for _, s := range items {
		if s.Enabled {
			out = append(out, SkillDoc{ID: s.ID, Name: s.Name, Description: s.Description, Body: s.Body, FilesChecksum: domain.SkillFilesChecksum(s.Files)})
		}
	}
	return out
}

// AssistantAuth signs the plane tokens given to assistant runs.
type AssistantAuth struct {
	Key []byte
	// User acts for runs whose session records no creator.
	User string
}

// ToolsForRun reads the run's agent configuration. An assistant agent also
// gets the plane's MCP server with a token acting for the session's user.
func ToolsForRun(ctx context.Context, st *store.Store, run *domain.Run, auth AssistantAuth, now time.Time) RunTools {
	out := RunTools{AskTools: []string{}, SkillDocs: workspaceSkills(ctx, st, run.WorkspaceID), Model: run.Model}
	if run.AgentID == "" {
		return out
	}
	a, err := st.GetAgent(ctx, run.AgentID)
	if err != nil || a == nil {
		return out
	}
	out.AskTools = extractAskTools(a.Tools)
	if out.Model == "" {
		out.Model = a.Model
	}
	out.MCPServers = extractMCPServers(a.Tools)
	if a.Role == assistant.Role {
		user := auth.User
		if run.SessionID != "" {
			if sess, err := st.GetAgentSession(ctx, run.SessionID); err == nil && sess != nil && sess.CreatedBy != "" {
				user = sess.CreatedBy
			}
		}
		token, err := assistant.Issue(auth.Key, assistant.Claims{User: user, SessionID: run.SessionID, RunID: run.ID}, now, assistant.TokenTTL)
		if err == nil {
			out.MCPServers = append(out.MCPServers, assistant.MCPServer(token))
		}
	}
	return out
}
