package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
)

// Automations, workflows, integrations and approvals.

var (
	automationFields = []string{"id", "kind", "name", "enabled", "agentId", "schedule", "provider", "instance", "triggerKind", "triggerValue", "prompt", "repo", "nextRun", "lastRun", "lastStatus", "lastError"}
	workflowFields   = []string{"id", "workspaceId", "name", "description", "nodes", "updatedAt"}
	workflowRunKeep  = []string{"id", "workflowId", "taskId", "status", "currentNode", "error", "createdAt", "updatedAt"}
)

// workflowNodeSchema describes one step of a workflow graph.
var workflowNodeSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"id":                str("unique within the workflow, e.g. review"),
		"kind":              enum("agent: one agent works the task; fanout: several agents in parallel; merge: joins branches; script: runs a shell command; parallel: runs several commands; condition: branches on an expression; gate: waits for a human; workflow: runs another workflow", "agent", "fanout", "merge", "script", "parallel", "condition", "gate", "workflow"),
		"name":              str("label shown on the canvas"),
		"agentId":           str("agent nodes: the agent"),
		"agentIds":          strList("fanout nodes: the agents"),
		"prompt":            str("agent and fanout nodes: what to do"),
		"command":           str("script nodes: shell command"),
		"commands":          strList("parallel nodes: shell commands"),
		"when":              str("condition nodes: expression over earlier outputs"),
		"workflowId":        str("workflow nodes: the workflow to run"),
		"needs":             strList("ids of nodes that must finish first"),
		"next":              str("id of the node that follows"),
		"onFail":            str("id of the node to run if this one fails"),
		"retries":           map[string]any{"type": "integer", "minimum": 0},
		"timeoutSeconds":    map[string]any{"type": "integer", "minimum": 0},
		"retryDelaySeconds": map[string]any{"type": "integer", "minimum": 0},
		"role":              str("agent nodes: role for this step"),
		"model":             str("agent nodes: model override"),
		"position":          map[string]any{"type": "object", "description": "canvas position; laid out from the graph when left out", "properties": map[string]any{"x": map[string]any{"type": "number"}, "y": map[string]any{"type": "number"}}},
	},
	"required":             []string{"id", "kind"},
	"additionalProperties": false,
}

func setupTools() []Tool {
	return []Tool{
		{
			Name:        "list_automations",
			Description: "List automations: scheduled ones (cron) and ones triggered by tracker events, with their last outcome.",
			Schema:      schema(map[string]any{"workspaceId": str("workspace; default ws_default")}),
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
				v, err := call(ctx, c, http.MethodGet, "/api/v1/automations", q, nil)
				return pickAll(items(v), automationFields...), err
			},
		},
		{
			Name: "create_automation",
			Description: "Create an automation that starts an agent run. Give schedule (standard 5-field cron, e.g. \"0 9 * * 1-5\") for a scheduled one, " +
				"or provider plus triggerKind for one triggered by tracker events (a task created, labelled, assigned or commented on).",
			Schema: schema(map[string]any{
				"name":         str("display name"),
				"agentId":      str("agent that runs"),
				"prompt":       str("what the agent does each time"),
				"workspaceId":  str("workspace; default ws_default"),
				"schedule":     str("cron schedule, for scheduled automations"),
				"provider":     str("tracker for event automations, e.g. github, linear"),
				"instance":     str("tracker instance, when the provider has several"),
				"triggerKind":  enum("event that triggers it (default created)", "any", "created", "updated", "label", "assign", "comment"),
				"triggerValue": str("label name or assignee for label and assign triggers"),
				"repo":         str("repository, owner/name"),
				"enabled":      map[string]any{"type": "boolean", "description": "default true"},
			}, "name", "agentId"),
			Run: func(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
				a, err := decode[map[string]any](args)
				if err != nil {
					return nil, err
				}
				name, _ := a["name"].(string)
				agent, _ := a["agentId"].(string)
				if err := errors.Join(required("name", name), required("agentId", agent)); err != nil {
					return nil, err
				}
				schedule, _ := a["schedule"].(string)
				provider, _ := a["provider"].(string)
				switch {
				case schedule != "" && provider != "":
					return nil, errors.New("give either schedule or provider, not both")
				case schedule != "":
					a["kind"] = "schedule"
				case provider != "":
					a["kind"] = "event"
				default:
					return nil, errors.New("give schedule (cron) or provider (tracker events)")
				}
				v, err := call(ctx, c, http.MethodPost, "/api/v1/automations", nil, a)
				return pick(v, automationFields...), err
			},
		},
		{
			Name:        "update_automation",
			Description: "Change an automation, e.g. pause it (enabled false), reschedule it or change its prompt. Only the fields given change.",
			Schema: schema(map[string]any{
				"id":           str("automation id"),
				"name":         str("display name"),
				"enabled":      map[string]any{"type": "boolean"},
				"schedule":     str("cron schedule"),
				"prompt":       str("what the agent does"),
				"agentId":      str("agent that runs"),
				"repo":         str("repository"),
				"triggerKind":  enum("event that triggers it", "any", "created", "updated", "label", "assign", "comment"),
				"triggerValue": str("label name or assignee"),
			}, "id"),
			Run: updateAutomation,
		},
		{
			Name:        "run_automation",
			Description: "Run an automation once now, outside its schedule.",
			Schema:      schema(map[string]any{"id": str("automation id")}, "id"),
			Run: func(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
				id, err := idArg(args)
				if err != nil {
					return nil, err
				}
				return call(ctx, c, http.MethodPost, "/api/v1/automations/"+url.PathEscape(id)+"/run", nil, map[string]any{})
			},
		},
		{
			Name:        "list_workflows",
			Description: "List workflows: graphs of steps (agents, scripts, gates) run on a task.",
			Schema:      schema(map[string]any{"workspaceId": str("workspace; default ws_default")}),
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
				v, err := call(ctx, c, http.MethodGet, "/api/v1/workflows", q, nil)
				list := items(v)
				out := make([]map[string]any, 0, len(list))
				for _, wf := range list {
					m := pick(wf, "id", "name", "description", "updatedAt")
					if nodes, ok := wf.(map[string]any)["nodes"].([]any); ok {
						m["steps"] = len(nodes)
					}
					out = append(out, m)
				}
				return out, err
			},
		},
		{
			Name:        "get_workflow",
			Description: "One workflow with all its nodes.",
			Schema:      schema(map[string]any{"id": str("workflow id")}, "id"),
			Run: func(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
				id, err := idArg(args)
				if err != nil {
					return nil, err
				}
				v, err := call(ctx, c, http.MethodGet, "/api/v1/workflows/"+url.PathEscape(id), nil, nil)
				return pick(v, workflowFields...), err
			},
		},
		{
			Name: "create_workflow",
			Description: "Create (draw) a workflow. Nodes connect through needs (run after those nodes), next and onFail. " +
				"Nodes without a position are laid out left to right by their dependencies, so the canvas shows the flow.",
			Schema: schema(map[string]any{
				"name":        str("display name"),
				"description": str("what it is for"),
				"workspaceId": str("workspace; default ws_default"),
				"nodes":       map[string]any{"type": "array", "items": workflowNodeSchema, "minItems": 1},
			}, "name", "nodes"),
			Run: func(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
				a, err := decode[struct {
					Name        string           `json:"name"`
					Description string           `json:"description"`
					WorkspaceID string           `json:"workspaceId"`
					Nodes       []map[string]any `json:"nodes"`
				}](args)
				if err != nil {
					return nil, err
				}
				if err := required("name", a.Name); err != nil {
					return nil, err
				}
				layoutWorkflow(a.Nodes)
				v, err := call(ctx, c, http.MethodPost, "/api/v1/workflows", nil, map[string]any{
					"name": a.Name, "description": a.Description, "workspaceId": a.WorkspaceID, "nodes": a.Nodes,
				})
				return pick(v, workflowFields...), err
			},
		},
		{
			Name:        "update_workflow",
			Description: "Change a workflow. nodes, when given, replace all nodes; nodes without a position are laid out again.",
			Schema: schema(map[string]any{
				"id":          str("workflow id"),
				"name":        str("display name"),
				"description": str("what it is for"),
				"nodes":       map[string]any{"type": "array", "items": workflowNodeSchema, "minItems": 1},
			}, "id"),
			Run: updateWorkflow,
		},
		{
			Name:        "start_workflow",
			Description: "Run a workflow, on a task when it has agent steps.",
			Schema:      schema(map[string]any{"id": str("workflow id"), "taskId": str("task the agent steps work on")}, "id"),
			Run: func(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
				a, err := decode[struct {
					ID     string `json:"id"`
					TaskID string `json:"taskId"`
				}](args)
				if err != nil {
					return nil, err
				}
				if err := required("id", a.ID); err != nil {
					return nil, err
				}
				v, err := call(ctx, c, http.MethodPost, "/api/v1/workflows/"+url.PathEscape(a.ID)+"/runs", nil, map[string]any{"taskId": a.TaskID})
				return pick(v, workflowRunKeep...), err
			},
		},
		{
			Name:        "get_workflow_run",
			Description: "Progress of a workflow run, step by step.",
			Schema:      schema(map[string]any{"id": str("workflow run id")}, "id"),
			Run: func(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
				id, err := idArg(args)
				if err != nil {
					return nil, err
				}
				v, err := call(ctx, c, http.MethodGet, "/api/v1/workflow-runs/"+url.PathEscape(id), nil, nil)
				if err != nil {
					return nil, err
				}
				out := pick(v, workflowRunKeep...)
				if nodes, ok := v.(map[string]any)["nodes"].([]any); ok {
					out["steps"] = pickAll(nodes, "nodeId", "kind", "name", "status", "error", "runId", "startedAt", "finishedAt")
				}
				return out, nil
			},
		},
		{
			Name:        "list_integrations",
			Description: "Trackers and other systems: the ones connected (with their status) and every one that can be connected.",
			Schema:      schema(map[string]any{}),
			Run: func(ctx context.Context, c Caller, _ json.RawMessage) (any, error) {
				conns, err := call(ctx, c, http.MethodGet, "/api/v1/connections", nil, nil)
				if err != nil {
					return nil, err
				}
				providers, err := call(ctx, c, http.MethodGet, "/api/v1/providers", nil, nil)
				if err != nil {
					return nil, err
				}
				return map[string]any{
					"connected": pickAll(items(conns), "id", "provider", "name", "status", "instance", "accountLogin", "enabled"),
					"available": pickAll(items(providers), "id", "name", "kind", "auth", "authOptions"),
				}, nil
			},
		},
		{
			Name: "connect_integration",
			Description: "Start connecting a tracker or other system. Credentials never pass through this tool: " +
				"it says where the user signs in or pastes a token, which they do in the Tandemesh app.",
			Schema: schema(map[string]any{"provider": str("provider id from list_integrations, e.g. github, linear, jira")}, "provider"),
			Run: func(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
				a, err := decode[struct {
					Provider string `json:"provider"`
				}](args)
				if err != nil {
					return nil, err
				}
				if err := required("provider", a.Provider); err != nil {
					return nil, err
				}
				providers, err := call(ctx, c, http.MethodGet, "/api/v1/providers", nil, nil)
				if err != nil {
					return nil, err
				}
				for _, p := range items(providers) {
					if m, _ := p.(map[string]any); m["id"] == a.Provider {
						return map[string]any{
							"provider": pick(m, "id", "name", "auth", "authOptions", "configFields"),
							"next":     "Ask the user to open Integrations (the /providers page) in the Tandemesh app and connect " + a.Provider + " there; list_integrations shows it once connected, and bind_resource then brings its repositories or projects into a workspace.",
						}, nil
					}
				}
				return nil, errors.New("unknown provider " + a.Provider + "; list_integrations shows the available ones")
			},
		},
		{
			Name:        "list_approvals",
			Description: "Tool calls of running agents waiting for a human decision (pending by default).",
			Schema: schema(map[string]any{
				"status":      enum("default pending", "pending", "approved", "denied", "expired"),
				"workspaceId": str("workspace"),
			}),
			Run: func(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
				a, err := decode[struct {
					Status      string `json:"status"`
					WorkspaceID string `json:"workspaceId"`
				}](args)
				if err != nil {
					return nil, err
				}
				if a.Status == "" {
					a.Status = "pending"
				}
				q := url.Values{"status": {a.Status}}
				if a.WorkspaceID != "" {
					q.Set("workspace", a.WorkspaceID)
				}
				v, err := call(ctx, c, http.MethodGet, "/api/v1/approvals", q, nil)
				return pickAll(items(v), "id", "runId", "tool", "command", "risk", "status", "requestedAt", "expiresAt"), err
			},
		},
		{
			Name:        "decide_approval",
			Description: "Approve or deny an agent's pending tool call. Decide only what the user asked you to; show them the command first when in doubt.",
			Schema:      schema(map[string]any{"id": str("approval id"), "decision": enum("the decision", "approved", "denied")}, "id", "decision"),
			Run: func(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
				a, err := decode[struct {
					ID       string `json:"id"`
					Decision string `json:"decision"`
				}](args)
				if err != nil {
					return nil, err
				}
				if err := errors.Join(required("id", a.ID), required("decision", a.Decision)); err != nil {
					return nil, err
				}
				v, err := call(ctx, c, http.MethodPost, "/api/v1/approvals/"+url.PathEscape(a.ID)+"/decision", nil, map[string]any{"decision": a.Decision})
				return pick(v, "id", "status", "decidedAt", "decidedBy", "tool", "command"), err
			},
		},
	}
}

func idArg(args json.RawMessage) (string, error) {
	a, err := decode[struct {
		ID string `json:"id"`
	}](args)
	if err != nil {
		return "", err
	}
	return a.ID, required("id", a.ID)
}

func updateAutomation(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
	a, err := decode[map[string]any](args)
	if err != nil {
		return nil, err
	}
	id, _ := a["id"].(string)
	if err := required("id", id); err != nil {
		return nil, err
	}
	// The REST update overwrites prompt and repo; start from what is there.
	current, err := call(ctx, c, http.MethodGet, "/api/v1/automations/"+url.PathEscape(id), nil, nil)
	if err != nil {
		return nil, err
	}
	merged := pick(current, "name", "enabled", "agentId", "schedule", "prompt", "repo", "provider", "instance", "triggerKind", "triggerValue")
	if cur, _ := current.(map[string]any); cur != nil {
		if b, ok := cur["base"].(string); ok && b != "" {
			merged["base"] = b
		}
		if s, _ := cur["schedule"].(string); s == "" {
			merged["kind"] = "event"
		} else {
			merged["kind"] = "schedule"
		}
	}
	for k, v := range a {
		if k != "id" {
			merged[k] = v
		}
	}
	v, err := call(ctx, c, http.MethodPut, "/api/v1/automations/"+url.PathEscape(id), nil, merged)
	return pick(v, automationFields...), err
}

func updateWorkflow(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
	a, err := decode[struct {
		ID          string           `json:"id"`
		Name        *string          `json:"name"`
		Description *string          `json:"description"`
		Nodes       []map[string]any `json:"nodes"`
	}](args)
	if err != nil {
		return nil, err
	}
	if err := required("id", a.ID); err != nil {
		return nil, err
	}
	current, err := call(ctx, c, http.MethodGet, "/api/v1/workflows/"+url.PathEscape(a.ID), nil, nil)
	if err != nil {
		return nil, err
	}
	cur, _ := current.(map[string]any)
	body := map[string]any{"name": cur["name"], "description": cur["description"], "nodes": cur["nodes"]}
	if a.Name != nil {
		body["name"] = *a.Name
	}
	if a.Description != nil {
		body["description"] = *a.Description
	}
	if a.Nodes != nil {
		layoutWorkflow(a.Nodes)
		body["nodes"] = a.Nodes
	}
	v, err := call(ctx, c, http.MethodPut, "/api/v1/workflows/"+url.PathEscape(a.ID), nil, body)
	return pick(v, workflowFields...), err
}

// layoutWorkflow places nodes that have no position: one column per
// dependency depth, left to right, so a drawn workflow reads as a flow
// instead of the canvas's plain grid.
func layoutWorkflow(nodes []map[string]any) {
	index := map[string]int{}
	for i, n := range nodes {
		if id, _ := n["id"].(string); id != "" {
			index[id] = i
		}
	}
	// Edges point from a node to what runs after it.
	after := make([][]int, len(nodes))
	indegree := make([]int, len(nodes))
	link := func(from, to string) {
		f, ok1 := index[from]
		t, ok2 := index[to]
		if ok1 && ok2 && f != t {
			after[f] = append(after[f], t)
			indegree[t]++
		}
	}
	for _, n := range nodes {
		id, _ := n["id"].(string)
		if needs, ok := n["needs"].([]any); ok {
			for _, need := range needs {
				if s, ok := need.(string); ok {
					link(s, id)
				}
			}
		}
		for _, key := range []string{"next", "onFail"} {
			if to, _ := n[key].(string); to != "" {
				link(id, to)
			}
		}
	}
	depth := make([]int, len(nodes))
	queue := []int{}
	for i := range nodes {
		if indegree[i] == 0 {
			queue = append(queue, i)
		}
	}
	for len(queue) > 0 {
		i := queue[0]
		queue = queue[1:]
		for _, j := range after[i] {
			depth[j] = max(depth[j], depth[i]+1)
			if indegree[j]--; indegree[j] == 0 {
				queue = append(queue, j)
			}
		}
	}
	// A cycle leaves nodes unvisited at depth 0; the plane rejects cycles anyway.
	row := map[int]int{}
	for i, n := range nodes {
		if _, has := n["position"]; has {
			continue
		}
		n["position"] = map[string]any{"x": 60 + depth[i]*260, "y": 60 + row[depth[i]]*130}
		row[depth[i]]++
	}
}
