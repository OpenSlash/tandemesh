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
	AskTools   []string          `json:"askTools"`
	Skills     []string          `json:"skills"`
	Model      string            `json:"model,omitempty"`
	MCPServers []agent.MCPServer `json:"mcpServers"`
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
	out := RunTools{AskTools: []string{}, Skills: []string{}, Model: run.Model}
	if run.AgentID == "" {
		return out
	}
	a, err := st.GetAgent(ctx, run.AgentID)
	if err != nil || a == nil {
		return out
	}
	out.AskTools = extractAskTools(a.Tools)
	if a.Skills != nil {
		out.Skills = a.Skills
	}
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
