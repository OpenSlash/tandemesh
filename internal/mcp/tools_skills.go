package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"unicode/utf8"
)

// maxSkillText is how much of a skill's file a tool returns.
const maxSkillText = 64 << 10

func skillTools() []Tool {
	return []Tool{
		{
			Name:        "list_skills",
			Description: "List a workspace's skills: playbooks every agent there can read when one fits its task.",
			Schema:      schema(map[string]any{"workspaceId": str("workspace; default ws_default")}),
			Run: func(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
				a, err := decode[struct {
					WorkspaceID string `json:"workspaceId"`
				}](args)
				if err != nil {
					return nil, err
				}
				v, err := call(ctx, c, http.MethodGet, "/api/v1/skills", url.Values{"workspace": {a.WorkspaceID}}, nil)
				return pickAll(items(v), "id", "name", "description", "enabled", "source", "sourceUrl"), err
			},
		},
		{
			Name:        "get_skill",
			Description: "One skill with the text of its SKILL.md and files.",
			Schema:      schema(map[string]any{"id": str("skill id")}, "id"),
			Run:         getSkill,
		},
		{
			Name: "save_skill",
			Description: "Create a skill, or replace the one of the same name with all its files. A skill is a folder: instructions in SKILL.md (body) plus optional scripts/, references/ and assets/. " +
				"Ask the user first what it is for and when it should be used, unless they said. " +
				"Write the description so that an agent can tell from it alone when to use the skill. " +
				"Keep body short and concrete, put long detail in references/ and repeatable steps in scripts/, and name those files in body with paths relative to the skill. " +
				"To change a skill, read it with get_skill first and send everything again. " +
				"It is saved turned off: tell the user to read it on the Skills page and turn it on.",
			Schema: schema(map[string]any{
				"workspaceId": str("workspace; default ws_default"),
				"name":        str("lowercase letters, digits and hyphens, up to 64, e.g. release-notes"),
				"description": str("what it does and when to use it, up to 1024 characters"),
				"body":        str("the instructions, in Markdown, without frontmatter"),
				"files": map[string]any{"type": "array", "description": "files beside SKILL.md", "items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"path":       str("relative to the skill, e.g. scripts/check.py"),
						"text":       str("content"),
						"executable": map[string]any{"type": "boolean"},
					},
					"required":             []string{"path", "text"},
					"additionalProperties": false,
				}},
			}, "name", "description", "body"),
			Run: func(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
				a, err := decode[struct {
					WorkspaceID string           `json:"workspaceId"`
					Name        string           `json:"name"`
					Description string           `json:"description"`
					Body        string           `json:"body"`
					Files       []map[string]any `json:"files"`
				}](args)
				if err != nil {
					return nil, err
				}
				if err := errors.Join(required("name", a.Name), required("description", a.Description), required("body", a.Body)); err != nil {
					return nil, err
				}
				if utf8.RuneCountInString(a.Description) > 1024 {
					return nil, errors.New("description is over 1024 characters")
				}
				v, err := call(ctx, c, http.MethodPost, "/api/v1/skills", nil, a)
				if err != nil {
					return nil, err
				}
				out := pick(v, "id", "name", "workspaceId")
				out["enabled"] = false
				out["next"] = "The user reads it on the Skills page and turns it on."
				return out, nil
			},
		},
	}
}

func getSkill(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
	id, err := idArg(args)
	if err != nil {
		return nil, err
	}
	path := "/api/v1/skills/" + url.PathEscape(id)
	v, err := call(ctx, c, http.MethodGet, path, nil, nil)
	if err != nil {
		return nil, err
	}
	out := pick(v, "id", "workspaceId", "name", "description", "body", "enabled", "source", "sourceUrl")
	status, raw, err := c.Call(ctx, http.MethodGet, path+"/files", nil, nil)
	if err != nil {
		return nil, err
	}
	if status >= 300 {
		return nil, apiError(status, raw)
	}
	var list struct {
		Items []struct {
			Path       string `json:"path"`
			Size       int64  `json:"size"`
			Executable bool   `json:"executable"`
			Content    []byte `json:"content"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, err
	}
	files := make([]map[string]any, 0, len(list.Items))
	for _, f := range list.Items {
		m := map[string]any{"path": f.Path, "size": f.Size, "executable": f.Executable}
		if len(f.Content) <= maxSkillText && utf8.Valid(f.Content) {
			m["text"] = string(f.Content)
		}
		files = append(files, m)
	}
	out["files"] = files
	return out, nil
}
