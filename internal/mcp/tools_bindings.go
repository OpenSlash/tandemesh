package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
)

// Bindings bring a connected platform's repositories and projects into
// workspaces.

var bindingFields = []string{"id", "workspaceId", "connectionId", "provider", "externalId", "name", "kind", "direction", "enabled", "lastSyncedAt", "lastError"}

func bindingTools() []Tool {
	return []Tool{
		{
			Name: "list_bindings",
			Description: "The repositories and projects (resources) bound to workspaces, with when each last synced or why it failed. " +
				"A workspace can have many; a resource belongs to one workspace.",
			Schema: schema(map[string]any{"workspaceId": str("limit to one workspace; default: all")}),
			Run: func(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
				a, err := decode[struct {
					WorkspaceID string `json:"workspaceId"`
				}](args)
				if err != nil {
					return nil, err
				}
				all, err := bindings(ctx, c)
				if err != nil {
					return nil, err
				}
				out := []map[string]any{}
				for _, b := range all {
					if a.WorkspaceID == "" || b["workspaceId"] == a.WorkspaceID {
						out = append(out, b)
					}
				}
				return out, nil
			},
		},
		{
			Name: "list_bindable_resources",
			Description: "What a connection can bring into a workspace. Without group it lists the platform's groups " +
				"(GitHub owners, Plane workspaces, Linear organizations); with one, the repositories or projects in it. " +
				"An entry's externalId is what bind_resource takes; entries without one only group others. " +
				"boundTo is the workspace that already has it.",
			Schema: schema(map[string]any{
				"connectionId": str("connection id, from list_integrations"),
				"group":        str("a group's id from an earlier call, e.g. a GitHub owner"),
			}, "connectionId"),
			Run: listBindableResources,
		},
		{
			Name: "bind_resource",
			Description: "Bind a repository or project to a workspace: its issues and pull requests sync in as tasks. " +
				"It starts no agent; automations do that. Call once for each resource; a workspace takes any number, from any platform. " +
				"Bind only what the user asked for; when you chose the resource or the workspace yourself, name both and wait for a yes first.",
			Schema: schema(map[string]any{
				"connectionId": str("connection id, from list_integrations"),
				"externalId":   str("the resource, from list_bindable_resources, e.g. acme/api on GitHub"),
				"workspaceId":  str("workspace id, from list_workspaces"),
				"name":         str("display name; default: the resource's"),
			}, "connectionId", "externalId", "workspaceId"),
			Run: bindResource,
		},
		{
			Name: "unbind_resource",
			Description: "Remove a binding. Its synced tasks that were never worked on and the automations made for it are deleted with it. " +
				"Call it first without confirm to see what goes, tell the user, and only after their yes call it with confirm.",
			Schema: schema(map[string]any{
				"id":      str("binding id, from list_bindings"),
				"confirm": map[string]any{"type": "boolean", "description": "true once the user agreed to what the first call showed"},
			}, "id"),
			Run: unbindResource,
		},
	}
}

// bindings lists every binding the caller can see.
func bindings(ctx context.Context, c Caller) ([]map[string]any, error) {
	v, err := call(ctx, c, http.MethodGet, "/api/v1/connections", nil, nil)
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, conn := range items(v) {
		m, _ := conn.(map[string]any)
		list, _ := m["allBindings"].([]any)
		out = append(out, pickAll(list, bindingFields...)...)
	}
	return out, nil
}

func listBindableResources(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
	a, err := decode[struct {
		ConnectionID string `json:"connectionId"`
		Group        string `json:"group"`
	}](args)
	if err != nil {
		return nil, err
	}
	if err := required("connectionId", a.ConnectionID); err != nil {
		return nil, err
	}
	conns, err := call(ctx, c, http.MethodGet, "/api/v1/connections", nil, nil)
	if err != nil {
		return nil, err
	}
	provider := ""
	for _, conn := range items(conns) {
		if m, _ := conn.(map[string]any); m["id"] == a.ConnectionID {
			provider, _ = m["provider"].(string)
		}
	}
	if provider == "" {
		return nil, errors.New("unknown connection " + a.ConnectionID + "; list_integrations shows the connected ones")
	}
	v, err := call(ctx, c, http.MethodPost, "/api/v1/integrations/"+url.PathEscape(provider)+"/catalog", nil,
		map[string]any{"connectionId": a.ConnectionID, "workspace": a.Group})
	if err != nil {
		return nil, err
	}
	bound, err := bindings(ctx, c)
	if err != nil {
		return nil, err
	}
	m, _ := v.(map[string]any)
	list, _ := m["projects"].([]any)
	if a.Group == "" {
		list, _ = m["workspaces"].([]any)
	}
	out := []map[string]any{}
	for _, item := range list {
		im, _ := item.(map[string]any)
		entry := pick(item, "name")
		if a.Group == "" {
			// The catalog is asked for a group by its slug, where it has one.
			entry["group"] = im["id"]
			if slug, _ := im["slug"].(string); slug != "" {
				entry["group"] = slug
			}
		}
		if external, _ := im["instance"].(string); external != "" {
			entry["externalId"] = external
			for _, b := range bound {
				if id, _ := b["externalId"].(string); b["provider"] == provider && strings.EqualFold(id, external) {
					entry["boundTo"] = b["workspaceId"]
				}
			}
		}
		out = append(out, entry)
	}
	return out, nil
}

func bindResource(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
	a, err := decode[struct {
		ConnectionID string `json:"connectionId"`
		ExternalID   string `json:"externalId"`
		WorkspaceID  string `json:"workspaceId"`
		Name         string `json:"name"`
	}](args)
	if err != nil {
		return nil, err
	}
	a.ExternalID = strings.TrimSpace(a.ExternalID)
	if err := errors.Join(required("connectionId", a.ConnectionID), required("externalId", a.ExternalID), required("workspaceId", a.WorkspaceID)); err != nil {
		return nil, err
	}
	// Posting a binding that exists would reset its settings.
	all, err := bindings(ctx, c)
	if err != nil {
		return nil, err
	}
	for _, b := range all {
		id, _ := b["externalId"].(string)
		if b["connectionId"] == a.ConnectionID && b["workspaceId"] == a.WorkspaceID && strings.EqualFold(id, a.ExternalID) {
			return map[string]any{"binding": b, "note": "it was already bound; nothing changed"}, nil
		}
	}
	v, err := call(ctx, c, http.MethodPost, "/api/v1/connections/"+url.PathEscape(a.ConnectionID)+"/bindings", nil,
		map[string]any{"externalId": a.ExternalID, "workspaceId": a.WorkspaceID, "name": a.Name})
	if err != nil {
		return nil, err
	}
	m, _ := v.(map[string]any)
	return map[string]any{"binding": pick(m["binding"], bindingFields...)}, nil
}

func unbindResource(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
	a, err := decode[struct {
		ID      string `json:"id"`
		Confirm bool   `json:"confirm"`
	}](args)
	if err != nil {
		return nil, err
	}
	if err := required("id", a.ID); err != nil {
		return nil, err
	}
	all, err := bindings(ctx, c)
	if err != nil {
		return nil, err
	}
	var binding map[string]any
	for _, b := range all {
		if b["id"] == a.ID {
			binding = b
		}
	}
	if binding == nil {
		return nil, errors.New("unknown binding " + a.ID + "; list_bindings shows the bound resources")
	}
	if a.Confirm {
		if _, err := call(ctx, c, http.MethodDelete, "/api/v1/bindings/"+url.PathEscape(a.ID), nil, nil); err != nil {
			return nil, err
		}
		return map[string]any{"unbound": binding}, nil
	}
	workspace, _ := binding["workspaceId"].(string)
	external, _ := binding["externalId"].(string)
	v, err := call(ctx, c, http.MethodGet, "/api/v1/automations", url.Values{"workspace": {workspace}}, nil)
	if err != nil {
		return nil, err
	}
	automations := []map[string]any{}
	for _, item := range items(v) {
		m, _ := item.(map[string]any)
		if instance, _ := m["instance"].(string); m["connectionId"] == binding["connectionId"] && strings.EqualFold(instance, external) {
			automations = append(automations, pick(item, "id", "name"))
		}
	}
	return map[string]any{
		"unbound":            false,
		"binding":            binding,
		"automationsDeleted": automations,
		"next":               "Nothing is removed yet. Unbinding also deletes its synced tasks that were never worked on. Tell the user, and call again with confirm once they agree.",
	}, nil
}
