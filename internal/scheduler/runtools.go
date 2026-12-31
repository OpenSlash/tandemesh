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

// AssistantAuth signs the plane tokens given to runs: the assistant's, and
// the document tools' of a task run.
type AssistantAuth struct {
	Key []byte
	// User acts for runs whose session records no creator.
	User string
	// Docs reports whether a workspace can read any connected documents;
	// its runs then get the document tools. Nil gives none.
	Docs func(ctx context.Context, workspaceID string) bool
}

// ToolsForRun reads the run's agent configuration. An assistant agent also
// gets the plane's MCP server with a token acting for the session's user.
func ToolsForRun(ctx context.Context, st *store.Store, run *domain.Run, auth AssistantAuth, now time.Time) RunTools {
	// A run being leased may already hold the agent's own session id instead.
	sessionID := run.SessionRecordID
	if sessionID == "" {
		sessionID = run.SessionID
	}
	out := RunTools{AskTools: []string{}, SkillDocs: workspaceSkills(ctx, st, run.WorkspaceID)}
	// Not run.Model: once an attempt reported its usage that is what it used,
	// under a name the agent may not accept back.
	var sess *domain.AgentSession
	if sessionID != "" {
		sess, _ = st.GetAgentSession(ctx, sessionID)
	}
	if sess != nil {
		out.Model = sess.Model
	}
	var a *domain.Agent
	if run.AgentID != "" {
		a, _ = st.GetAgent(ctx, run.AgentID)
	}
	if a == nil {
		return withDocTools(ctx, st, out, run, auth, now)
	}
	out.AskTools = extractAskTools(a.Tools)
	if out.Model == "" {
		out.Model = a.Model
	}
	out.MCPServers = extractMCPServers(a.Tools)
	if a.Role == assistant.Role {
		user := auth.User
		if sess != nil && sess.CreatedBy != "" {
			user = sess.CreatedBy
		}
		token, err := assistant.Issue(auth.Key, assistant.Claims{User: user, SessionID: sessionID, RunID: run.ID}, now, assistant.TokenTTL)
		if err == nil {
			out.MCPServers = append(out.MCPServers, assistant.MCPServer(token))
		}
		return out
	}
	return withDocTools(ctx, st, out, run, auth, now)
}

// withDocTools gives a run the plane's MCP server with a token that reaches
// that run alone: report_outcome for a task run, and the document tools when
// its workspace can read connected documents, which the token then reads in
// that workspace alone.
func withDocTools(ctx context.Context, st *store.Store, out RunTools, run *domain.Run, auth AssistantAuth, now time.Time) RunTools {
	// Connected documents are more than the guest was shown.
	docs := domain.GuestIDOf(run.CreatedBy) == "" && auth.Docs != nil && auth.Docs(ctx, run.WorkspaceID)
	if !docs && !reportsOutcome(ctx, st, run) {
		return out
	}
	user := run.CreatedBy
	if user == "" {
		user = auth.User
	}
	if user == "" {
		user = "agent"
	}
	claims := assistant.Claims{User: user, RunID: run.ID, Scope: assistant.ScopeRun, Workspace: run.WorkspaceID, Docs: docs}
	if token, err := assistant.Issue(auth.Key, claims, now, assistant.TokenTTL); err == nil {
		out.MCPServers = append(out.MCPServers, assistant.RunMCPServer(token))
	}
	return out
}

// replyNote asks the agent to close with words meant for the task's readers,
// since its last message is what goes to the platform as a comment.
const replyNote = "\n\nWhen you finish, end with a short summary for the people on the task: what you found and what you changed. It is posted as a comment on the task."

// PromptForRun is the run's prompt as the agent gets it: with the note
// about its closing words when the result will be posted on the platform.
func PromptForRun(ctx context.Context, st *store.Store, run *domain.Run) string {
	prompt := run.Prompt
	if reportsOutcome(ctx, st, run) && !isAssistant(ctx, st, run) {
		prompt += outcomeNote
	}
	if run.Work.Provider == "" || run.Work.Provider == "local" {
		return prompt
	}
	if asked, err := st.IdempotencyClaimed(ctx, domain.ExplicitCommentKey+run.ID); err == nil && asked {
		return prompt + replyNote
	}
	binding, err := st.FindBindingForWorkspace(ctx, run.WorkspaceID, run.Work.Provider, run.Work.Instance)
	if err != nil || binding == nil || binding.Settings[domain.SettingWritebackComment] == "off" {
		return prompt
	}
	return prompt + replyNote
}

// outcomeNote tells a task run's agent how to say what came of the task,
// so a run with nothing to do or one for a person does not wait as work to
// review.
const outcomeNote = "\n\nBefore you finish, call the report_outcome tool of the tandemesh MCP server if this task needs no review: " +
	"skipped when there was nothing to do (a repeated or unrelated event, work already handled), " +
	"handed_back when a person should take it (outside what you may do, a decision only they can make, missing information). " +
	"Give a one-sentence reason in the task's language. Without a call the task waits for review as done."

// reportsOutcome reports whether the run says what came of its task: a
// task run outside a group, whose flow decides that for its members.
func reportsOutcome(ctx context.Context, st *store.Store, run *domain.Run) bool {
	if !run.WorksOnTask() {
		return false
	}
	groups, err := st.ListGroupRuns(ctx, run.TaskID, domain.GroupRunRunning)
	return err == nil && len(groups) == 0
}

// isAssistant reports whether the run's agent is the assistant, which has
// the plane's whole tool set instead of a task run's.
func isAssistant(ctx context.Context, st *store.Store, run *domain.Run) bool {
	if run.AgentID == "" {
		return false
	}
	a, err := st.GetAgent(ctx, run.AgentID)
	return err == nil && a != nil && a.Role == assistant.Role
}
