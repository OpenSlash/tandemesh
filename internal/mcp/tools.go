package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// apiError turns a plane error response into a message a model can act on.
func apiError(status int, data json.RawMessage) error {
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(data, &body) == nil && body.Error.Message != "" {
		return fmt.Errorf("%s (%s, HTTP %d)", body.Error.Message, body.Error.Code, status)
	}
	return fmt.Errorf("HTTP %d: %s", status, strings.TrimSpace(string(data)))
}

func call(ctx context.Context, c Caller, method, path string, query url.Values, body any) (any, error) {
	status, data, err := c.Call(ctx, method, path, query, body)
	if err != nil {
		return nil, err
	}
	if status >= 300 {
		return nil, apiError(status, data)
	}
	var out any
	if len(data) == 0 {
		return map[string]any{}, nil
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("decode %s %s: %w", method, path, err)
	}
	return out, nil
}

// items returns the list in a {"items": [...]} response.
func items(v any) []any {
	if m, ok := v.(map[string]any); ok {
		if list, ok := m["items"].([]any); ok {
			return list
		}
	}
	if list, ok := v.([]any); ok {
		return list
	}
	return nil
}

// pick keeps the named fields of an object, dropping empty ones, so results
// stay small enough to read in a model's context.
func pick(v any, keys ...string) map[string]any {
	m, _ := v.(map[string]any)
	out := map[string]any{}
	for _, k := range keys {
		val, ok := m[k]
		if !ok || val == nil || val == "" || val == false {
			continue
		}
		if list, isList := val.([]any); isList && len(list) == 0 {
			continue
		}
		out[k] = val
	}
	return out
}

func pickAll(list []any, keys ...string) []map[string]any {
	out := make([]map[string]any, 0, len(list))
	for _, v := range list {
		out = append(out, pick(v, keys...))
	}
	return out
}

func decode[T any](args json.RawMessage) (T, error) {
	var v T
	if err := json.Unmarshal(args, &v); err != nil {
		return v, fmt.Errorf("invalid arguments: %w", err)
	}
	return v, nil
}

func required(name, value string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("%s is required", name)
	}
	return nil
}

func schema(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func str(description string) map[string]any {
	return map[string]any{"type": "string", "description": description}
}

func enum(description string, values ...string) map[string]any {
	return map[string]any{"type": "string", "description": description, "enum": values}
}

func strList(description string) map[string]any {
	return map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": description}
}

var limitProp = map[string]any{"type": "integer", "description": "maximum items to return (default 20)", "minimum": 1, "maximum": 200}

func limitQuery(q url.Values, limit int) url.Values {
	if limit <= 0 {
		limit = 20
	}
	q.Set("limit", strconv.Itoa(limit))
	return q
}

var (
	taskFields    = []string{"id", "workspaceId", "title", "status", "executionState", "provider", "url", "labels", "assigneeAgentId", "assigneeGroupId", "assignee", "activeRuns", "failedRuns", "succeededRuns", "updatedAt"}
	runFields     = []string{"id", "workspaceId", "taskId", "agentId", "backend", "machineId", "status", "errorCode", "errorMessage", "branch", "createdAt", "startedAt", "endedAt"}
	agentFields   = []string{"id", "name", "backend", "role", "model", "machineId", "workspaceIds", "instructions", "skills", "repos", "sessionMode"}
	machineFields = []string{"id", "name", "status", "version", "labels", "runtimes", "lastSeen"}
	// agentWritable are the fields PUT /agents/{id} takes; it rejects others.
	agentWritable = []string{"workspaceIds", "machineId", "name", "instructions", "backend", "role", "capabilities", "model", "skills", "repos", "tools", "sessionMode"}
)

// sessionModeProp is the agent's context setting, which the panel calls
// Context.
var sessionModeProp = enum("context: off starts every run fresh (default); task resumes the same task's earlier session; agent keeps one session across all its tasks",
	"off", "task", "agent")

// Tools is the plane's tool set. Each tool reaches the plane through its
// REST routes as the calling user.
func Tools() []Tool {
	return slices.Concat(workTools(), setupTools(), skillTools(), bindingTools(), DocTools())
}

func workTools() []Tool {
	return []Tool{
		{
			Name:        "overview",
			Description: "How the work is going: workspaces, online machines with the agent runtimes they can run, active and failed runs, tasks in progress and pending approvals. Call this first.",
			Schema:      schema(map[string]any{"workspaceId": str("limit tasks and runs to one workspace; default: all")}),
			Run:         overview,
		},
		{
			Name:        "list_workspaces",
			Description: "List workspaces. Tasks, agents and automations belong to a workspace; ws_default always exists.",
			Schema:      schema(map[string]any{}),
			Run: func(ctx context.Context, c Caller, _ json.RawMessage) (any, error) {
				v, err := call(ctx, c, http.MethodGet, "/api/v1/workspaces", nil, nil)
				return pickAll(items(v), "id", "name", "slug", "workdir"), err
			},
		},
		{
			Name:        "create_workspace",
			Description: "Create a workspace. workdir is a local directory agents work in when a task names no repository.",
			Schema:      schema(map[string]any{"name": str("display name"), "workdir": str("optional default working directory on the machines")}, "name"),
			Run: func(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
				a, err := decode[struct {
					Name    string  `json:"name"`
					Workdir *string `json:"workdir"`
				}](args)
				if err != nil {
					return nil, err
				}
				if err := required("name", a.Name); err != nil {
					return nil, err
				}
				v, err := call(ctx, c, http.MethodPost, "/api/v1/workspaces", nil, map[string]any{"name": a.Name, "workdir": a.Workdir})
				return pick(v, "id", "name", "slug", "workdir"), err
			},
		},
		{
			Name:        "list_runtimes",
			Description: "The agent runtimes (backends) Tandemesh knows, such as claude, codex or deepseek. Which ones a machine can run now is in list_machines.",
			Schema:      schema(map[string]any{}),
			Run: func(ctx context.Context, c Caller, _ json.RawMessage) (any, error) {
				v, err := call(ctx, c, http.MethodGet, "/api/v1/runtimes", nil, nil)
				return pickAll(items(v), "id", "name", "install", "docs"), err
			},
		},
		{
			Name:        "list_machines",
			Description: "Execution machines: whether they are online, their agentd version and the runtimes each can run now (backend -> version).",
			Schema:      schema(map[string]any{}),
			Run: func(ctx context.Context, c Caller, _ json.RawMessage) (any, error) {
				v, err := call(ctx, c, http.MethodGet, "/api/v1/machines", nil, nil)
				return pickAll(items(v), machineFields...), err
			},
		},
		{
			Name:        "list_agents",
			Description: "List configured agents. An agent is a named configuration (backend runtime, instructions, model) that tasks are assigned to.",
			Schema:      schema(map[string]any{"workspaceId": str("only agents of this workspace")}),
			Run: func(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
				a, err := decode[struct {
					WorkspaceID string `json:"workspaceId"`
				}](args)
				if err != nil {
					return nil, err
				}
				q := url.Values{}
				if a.WorkspaceID != "" {
					q.Set("workspace", a.WorkspaceID)
				}
				v, err := call(ctx, c, http.MethodGet, "/api/v1/agents", q, nil)
				return pickAll(items(v), agentFields...), err
			},
		},
		{
			Name:        "create_agent",
			Description: "Create an agent. backend is a runtime id from list_runtimes that some machine can run (see list_machines). machineId pins it to one machine; otherwise any machine with the runtime takes its work.",
			Schema: schema(map[string]any{
				"name":         str("display name"),
				"backend":      str("runtime id, e.g. claude, codex, deepseek"),
				"instructions": str("standing instructions for every task"),
				"role":         str("free-form role, e.g. reviewer"),
				"model":        str("model name for the runtime, if it takes one"),
				"machineId":    str("pin to this machine"),
				"workspaceIds": strList("workspaces it serves; default ws_default"),
				"skills":       strList("skill ids to load"),
				"repos":        strList("repositories it works on, owner/name"),
				"sessionMode":  sessionModeProp,
			}, "name", "backend"),
			Run: func(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
				a, err := decode[map[string]any](args)
				if err != nil {
					return nil, err
				}
				name, _ := a["name"].(string)
				backend, _ := a["backend"].(string)
				if err := errors.Join(required("name", name), required("backend", backend)); err != nil {
					return nil, err
				}
				v, err := call(ctx, c, http.MethodPost, "/api/v1/agents", nil, a)
				return pick(v, agentFields...), err
			},
		},
		{
			Name:        "update_agent",
			Description: "Change an agent. Only the fields given change.",
			Schema: schema(map[string]any{
				"id":           str("agent id"),
				"name":         str("display name"),
				"backend":      str("runtime id"),
				"instructions": str("standing instructions"),
				"role":         str("role"),
				"model":        str("model name"),
				"machineId":    str("pin to this machine; empty string unpins"),
				"workspaceIds": strList("workspaces it serves"),
				"skills":       strList("skill ids"),
				"repos":        strList("repositories"),
				"sessionMode":  sessionModeProp,
			}, "id"),
			Run: updateAgent,
		},
		{
			Name:        "list_tasks",
			Description: "List tasks, newest activity first. Tasks come from connected trackers (GitHub, Linear, Jira) or are created here.",
			Schema: schema(map[string]any{
				"workspaceId": str("workspace; default ws_default; \"all\" for every workspace"),
				"status":      enum("filter by status", "open", "in_progress", "done", "cancelled"),
				"agentId":     str("only tasks assigned to this agent"),
				"limit":       limitProp,
			}),
			Run: func(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
				a, err := decode[struct {
					WorkspaceID string `json:"workspaceId"`
					Status      string `json:"status"`
					AgentID     string `json:"agentId"`
					Limit       int    `json:"limit"`
				}](args)
				if err != nil {
					return nil, err
				}
				q := limitQuery(url.Values{}, a.Limit)
				for k, v := range map[string]string{"workspace": a.WorkspaceID, "status": a.Status, "agent": a.AgentID} {
					if v != "" {
						q.Set(k, v)
					}
				}
				v, err := call(ctx, c, http.MethodGet, "/api/v1/tasks", q, nil)
				return pickAll(items(v), taskFields...), err
			},
		},
		{
			Name:        "get_task",
			Description: "One task with its description and latest comments.",
			Schema:      schema(map[string]any{"id": str("task id")}, "id"),
			Run: func(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
				a, err := decode[struct {
					ID string `json:"id"`
				}](args)
				if err != nil {
					return nil, err
				}
				if err := required("id", a.ID); err != nil {
					return nil, err
				}
				task, err := call(ctx, c, http.MethodGet, "/api/v1/tasks/"+url.PathEscape(a.ID), nil, nil)
				if err != nil {
					return nil, err
				}
				out := pick(task, append(taskFields, "body")...)
				if comments, err := call(ctx, c, http.MethodGet, "/api/v1/tasks/"+url.PathEscape(a.ID)+"/comments", nil, nil); err == nil {
					list := items(comments)
					if len(list) > 10 {
						list = list[len(list)-10:]
					}
					out["comments"] = pickAll(list, "author", "body", "createdAt")
				}
				return out, nil
			},
		},
		{
			Name:        "create_task",
			Description: "Create a task in Tandemesh. Assigning an agent (agentId) lets it start working on the task.",
			Schema: schema(map[string]any{
				"title":       str("short title"),
				"body":        str("what needs doing, in Markdown"),
				"workspaceId": str("workspace; default ws_default"),
				"agentId":     str("assign to this agent"),
				"labels":      strList("labels"),
			}, "title"),
			Run: func(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
				a, err := decode[struct {
					Title       string   `json:"title"`
					Body        string   `json:"body"`
					WorkspaceID string   `json:"workspaceId"`
					AgentID     string   `json:"agentId"`
					Labels      []string `json:"labels"`
				}](args)
				if err != nil {
					return nil, err
				}
				if err := required("title", a.Title); err != nil {
					return nil, err
				}
				v, err := call(ctx, c, http.MethodPost, "/api/v1/tasks", nil, map[string]any{
					"title": a.Title, "body": a.Body, "workspaceId": a.WorkspaceID, "agentId": a.AgentID, "labels": a.Labels,
				})
				return pick(v, taskFields...), err
			},
		},
		{
			Name:        "update_task",
			Description: "Move a task forward: change its status and/or assign it to an agent. Changes to tasks from a tracker are written back to it.",
			Schema: schema(map[string]any{
				"id":      str("task id"),
				"status":  enum("new status", "open", "in_progress", "done", "cancelled"),
				"agentId": str("assign to this agent; empty string unassigns"),
			}, "id"),
			Run: updateTask,
		},
		{
			Name:        "comment_task",
			Description: "Add a comment to a task.",
			Schema:      schema(map[string]any{"id": str("task id"), "body": str("comment, in Markdown")}, "id", "body"),
			Run: func(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
				a, err := decode[struct {
					ID   string `json:"id"`
					Body string `json:"body"`
				}](args)
				if err != nil {
					return nil, err
				}
				if err := errors.Join(required("id", a.ID), required("body", a.Body)); err != nil {
					return nil, err
				}
				v, err := call(ctx, c, http.MethodPost, "/api/v1/tasks/"+url.PathEscape(a.ID)+"/comments", nil, map[string]any{"body": a.Body})
				return pick(v, "id", "author", "createdAt"), err
			},
		},
		{
			Name:        "list_runs",
			Description: "List runs (one agent's attempt at a task), newest first.",
			Schema: schema(map[string]any{
				"workspaceId": str("workspace; default: all"),
				"status":      enum("filter by status", "queued", "leased", "preparing", "running", "waiting_approval", "succeeded", "failed", "cancelled"),
				"limit":       limitProp,
			}),
			Run: func(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
				a, err := decode[struct {
					WorkspaceID string `json:"workspaceId"`
					Status      string `json:"status"`
					Limit       int    `json:"limit"`
				}](args)
				if err != nil {
					return nil, err
				}
				q := limitQuery(url.Values{}, a.Limit)
				if a.WorkspaceID != "" {
					q.Set("workspace", a.WorkspaceID)
				}
				if a.Status != "" {
					q.Set("status", a.Status)
				}
				v, err := call(ctx, c, http.MethodGet, "/api/v1/runs", q, nil)
				return pickAll(items(v), runFields...), err
			},
		},
		{
			Name:        "get_run",
			Description: "One run, with its error when it failed.",
			Schema:      schema(map[string]any{"id": str("run id")}, "id"),
			Run: func(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
				a, err := decode[struct {
					ID string `json:"id"`
				}](args)
				if err != nil {
					return nil, err
				}
				if err := required("id", a.ID); err != nil {
					return nil, err
				}
				v, err := call(ctx, c, http.MethodGet, "/api/v1/runs/"+url.PathEscape(a.ID), nil, nil)
				return pick(v, append(runFields, "prompt", "repo", "worktreePath", "costUsd")...), err
			},
		},
		{
			Name:        "start_run",
			Description: "Have an agent work on a task now. The run is queued for a machine that can run the agent's runtime.",
			Schema: schema(map[string]any{
				"taskId":  str("task id"),
				"agentId": str("agent id"),
				"prompt":  str("extra instructions for this run"),
				"repo":    str("repository, owner/name, if the task names none"),
			}, "taskId", "agentId"),
			Run: func(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
				a, err := decode[struct {
					TaskID  string `json:"taskId"`
					AgentID string `json:"agentId"`
					Prompt  string `json:"prompt"`
					Repo    string `json:"repo"`
				}](args)
				if err != nil {
					return nil, err
				}
				if err := errors.Join(required("taskId", a.TaskID), required("agentId", a.AgentID)); err != nil {
					return nil, err
				}
				v, err := call(ctx, c, http.MethodPost, "/api/v1/tasks/"+url.PathEscape(a.TaskID)+"/runs", nil, map[string]any{
					"agentId": a.AgentID, "prompt": a.Prompt, "repo": a.Repo,
				})
				return pick(v, runFields...), err
			},
		},
		{
			Name:        "cancel_run",
			Description: "Cancel a queued or running run.",
			Schema:      schema(map[string]any{"id": str("run id")}, "id"),
			Run: func(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
				a, err := decode[struct {
					ID string `json:"id"`
				}](args)
				if err != nil {
					return nil, err
				}
				if err := required("id", a.ID); err != nil {
					return nil, err
				}
				v, err := call(ctx, c, http.MethodPost, "/api/v1/runs/"+url.PathEscape(a.ID)+"/cancel", nil, map[string]any{})
				return pick(v, runFields...), err
			},
		},
	}
}

func overview(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
	a, err := decode[struct {
		WorkspaceID string `json:"workspaceId"`
	}](args)
	if err != nil {
		return nil, err
	}
	workspace := a.WorkspaceID
	if workspace == "" {
		workspace = "all"
	}
	out := map[string]any{}
	get := func(key, path string, q url.Values, keep func(any) any) {
		v, err := call(ctx, c, http.MethodGet, path, q, nil)
		if err != nil {
			out[key] = map[string]any{"error": err.Error()}
			return
		}
		out[key] = keep(v)
	}
	get("workspaces", "/api/v1/workspaces", nil, func(v any) any { return pickAll(items(v), "id", "name") })
	get("machines", "/api/v1/machines", nil, func(v any) any { return pickAll(items(v), "id", "name", "status", "version", "runtimes") })
	runs := url.Values{"limit": {"50"}}
	if a.WorkspaceID != "" {
		runs.Set("workspace", a.WorkspaceID)
	}
	get("activeRuns", "/api/v1/runs", runs, func(v any) any {
		active, failed := []map[string]any{}, []map[string]any{}
		for _, r := range items(v) {
			switch status, _ := r.(map[string]any)["status"].(string); status {
			case "queued", "leased", "preparing", "running", "waiting_approval":
				active = append(active, pick(r, "id", "taskId", "agentId", "machineId", "status", "startedAt"))
			case "failed":
				if len(failed) < 10 {
					failed = append(failed, pick(r, "id", "taskId", "agentId", "errorCode", "errorMessage", "endedAt"))
				}
			}
		}
		out["recentFailedRuns"] = failed
		return active
	})
	get("tasksInProgress", "/api/v1/tasks", url.Values{"workspace": {workspace}, "status": {"in_progress"}, "limit": {"30"}}, func(v any) any {
		return pickAll(items(v), "id", "title", "assigneeAgentId", "activeRuns", "failedRuns", "updatedAt")
	})
	get("pendingApprovals", "/api/v1/approvals", url.Values{"status": {"pending"}}, func(v any) any {
		return pickAll(items(v), "id", "runId", "tool", "command", "risk", "requestedAt")
	})
	return out, nil
}

func updateAgent(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
	a, err := decode[map[string]any](args)
	if err != nil {
		return nil, err
	}
	id, _ := a["id"].(string)
	if err := required("id", id); err != nil {
		return nil, err
	}
	// The REST update replaces every field; start from what is there.
	current, err := call(ctx, c, http.MethodGet, "/api/v1/agents/"+url.PathEscape(id), nil, nil)
	if err != nil {
		return nil, err
	}
	merged := pick(current, agentWritable...)
	for k, v := range a {
		if k != "id" {
			merged[k] = v
		}
	}
	v, err := call(ctx, c, http.MethodPut, "/api/v1/agents/"+url.PathEscape(id), nil, merged)
	return pick(v, agentFields...), err
}

func updateTask(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
	a, err := decode[struct {
		ID      string  `json:"id"`
		Status  string  `json:"status"`
		AgentID *string `json:"agentId"`
	}](args)
	if err != nil {
		return nil, err
	}
	if err := required("id", a.ID); err != nil {
		return nil, err
	}
	if a.Status == "" && a.AgentID == nil {
		return nil, errors.New("give a status, an agentId or both")
	}
	path := "/api/v1/tasks/" + url.PathEscape(a.ID)
	var last any
	if a.AgentID != nil {
		if last, err = call(ctx, c, http.MethodPatch, path+"/assignee", nil, map[string]any{"agentId": *a.AgentID}); err != nil {
			return nil, err
		}
	}
	if a.Status != "" {
		if last, err = call(ctx, c, http.MethodPatch, path, nil, map[string]any{"status": a.Status}); err != nil {
			return nil, err
		}
	}
	return pick(last, taskFields...), nil
}
