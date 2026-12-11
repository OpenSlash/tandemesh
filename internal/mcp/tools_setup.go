package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
)

// Automations, integrations and approvals.

var automationFields = []string{"id", "kind", "name", "enabled", "agentId", "schedule", "provider", "instance", "triggerKind", "triggerValue", "prompt", "repo", "nextRun", "lastRun", "lastStatus", "lastError"}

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
				"instance":     str("repository or project its events come from, e.g. acme/api; an owner alone covers all of its repositories"),
				"triggerKind":  enum("event that triggers it", "any", "created", "updated", "label", "assign", "comment", "pull_request", "pull_request_merged"),
				"triggerValue": str("label name or assignee; for pull requests, words to find in labels or the title"),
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
	delete(a, "id")
	v, err := call(ctx, c, http.MethodPut, "/api/v1/automations/"+url.PathEscape(id), nil, a)
	return pick(v, automationFields...), err
}
