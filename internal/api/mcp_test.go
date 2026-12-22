package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

type mcpClient struct {
	t     *testing.T
	url   string
	token string
	id    int
	// path is the MCP endpoint; empty is the plane's full one.
	path string
}

func (c *mcpClient) post(method string, params any) (int, map[string]any) {
	c.t.Helper()
	c.id++
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": c.id, "method": method, "params": params})
	path := c.path
	if path == "" {
		path = "/api/v1/mcp"
	}
	req, _ := http.NewRequest(http.MethodPost, c.url+path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out
}

// tool calls a tool and returns its decoded JSON result, or its error text.
func (c *mcpClient) tool(name string, args map[string]any) (any, string) {
	c.t.Helper()
	status, out := c.post("tools/call", map[string]any{"name": name, "arguments": args})
	if status != http.StatusOK || out["error"] != nil {
		c.t.Fatalf("%s = %d %v", name, status, out)
	}
	result := out["result"].(map[string]any)
	text := result["content"].([]any)[0].(map[string]any)["text"].(string)
	if result["isError"] == true {
		return nil, text
	}
	var v any
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		c.t.Fatalf("%s returned %q", name, text)
	}
	return v, ""
}

func TestMCPHandshakeAndToolList(t *testing.T) {
	ts := newTestServer(t)
	c := &mcpClient{t: t, url: ts.URL}
	status, out := c.post("initialize", map[string]any{"protocolVersion": "2025-03-26", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "test"}})
	result, _ := out["result"].(map[string]any)
	if status != http.StatusOK || result["protocolVersion"] != "2025-03-26" {
		t.Fatalf("initialize = %d %v", status, out)
	}
	_, out = c.post("tools/list", nil)
	names := []string{}
	for _, tool := range out["result"].(map[string]any)["tools"].([]any) {
		m := tool.(map[string]any)
		if m["description"] == "" || m["inputSchema"] == nil {
			t.Fatalf("tool without description or schema: %v", m)
		}
		names = append(names, m["name"].(string))
	}
	for _, want := range []string{"overview", "create_workspace", "create_agent", "create_task", "update_task", "start_run"} {
		if !strings.Contains(strings.Join(names, ","), want) {
			t.Fatalf("tools = %v, missing %s", names, want)
		}
	}
	// A notification has no answer.
	body := []byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	resp, err := http.Post(ts.URL+"/api/v1/mcp", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("notification = %d", resp.StatusCode)
	}
}

func TestMCPToolsSetUpAndAdvanceWorkThroughTheAPI(t *testing.T) {
	ts := newTestServer(t)
	c := &mcpClient{t: t, url: ts.URL}
	ws, errText := c.tool("create_workspace", map[string]any{"name": "Payments"})
	if errText != "" {
		t.Fatal(errText)
	}
	wsID := ws.(map[string]any)["id"].(string)
	agent, errText := c.tool("create_agent", map[string]any{"name": "Reviewer", "backend": "claude", "instructions": "Review carefully", "workspaceIds": []string{wsID}})
	if errText != "" {
		t.Fatal(errText)
	}
	agentID := agent.(map[string]any)["id"].(string)
	// Changing one field keeps the others.
	updated, errText := c.tool("update_agent", map[string]any{"id": agentID, "model": "opus"})
	if errText != "" || updated.(map[string]any)["instructions"] != "Review carefully" || updated.(map[string]any)["model"] != "opus" {
		t.Fatalf("update_agent = %v %s", updated, errText)
	}
	// The context setting is read and changed through the tools, not the database.
	if shared, errText := c.tool("update_agent", map[string]any{"id": agentID, "sessionMode": "agent"}); errText != "" || shared.(map[string]any)["sessionMode"] != "agent" {
		t.Fatalf("update_agent sessionMode = %v %s", shared, errText)
	}
	if listed, _ := c.tool("list_agents", map[string]any{"workspaceId": wsID}); !strings.Contains(fmt.Sprint(listed), "sessionMode:agent") {
		t.Fatalf("list_agents = %v", listed)
	}
	task, errText := c.tool("create_task", map[string]any{"title": "Fix refund rounding", "workspaceId": wsID})
	if errText != "" {
		t.Fatal(errText)
	}
	taskID := task.(map[string]any)["id"].(string)
	moved, errText := c.tool("update_task", map[string]any{"id": taskID, "status": "in_progress"})
	if errText != "" || moved.(map[string]any)["status"] != "in_progress" {
		t.Fatalf("update_task = %v %s", moved, errText)
	}
	if _, errText := c.tool("comment_task", map[string]any{"id": taskID, "body": "Looking into it"}); errText != "" {
		t.Fatal(errText)
	}
	got, _ := c.tool("get_task", map[string]any{"id": taskID})
	if comments, _ := got.(map[string]any)["comments"].([]any); len(comments) != 1 {
		t.Fatalf("get_task = %v", got)
	}
	overview, _ := c.tool("overview", map[string]any{})
	inProgress, _ := overview.(map[string]any)["tasksInProgress"].([]any)
	if len(inProgress) != 1 {
		t.Fatalf("overview = %v", overview)
	}
	// Failures come back as tool errors the model can read.
	if _, errText := c.tool("get_task", map[string]any{"id": "task_missing"}); !strings.Contains(errText, "404") {
		t.Fatalf("missing task = %q", errText)
	}
	if _, errText := c.tool("create_task", map[string]any{}); !strings.Contains(errText, "title is required") {
		t.Fatalf("no title = %q", errText)
	}
}

func TestMCPToolsActWithTheCallersCredentials(t *testing.T) {
	ts := newInstallServer(t, defaultAgentdReleaseURL)
	anonymous := &mcpClient{t: t, url: ts.URL}
	if status, _ := anonymous.post("tools/list", nil); status != http.StatusUnauthorized {
		t.Fatalf("MCP without a token = %d", status)
	}
	c := &mcpClient{t: t, url: ts.URL, token: "desk-token"}
	ws, errText := c.tool("list_workspaces", map[string]any{})
	if errText != "" || len(ws.([]any)) == 0 {
		t.Fatalf("list_workspaces with the token = %v %s", ws, errText)
	}
}

func TestMCPToolsManageAutomations(t *testing.T) {
	ts := newTestServer(t)
	c := &mcpClient{t: t, url: ts.URL}
	if _, errText := c.tool("create_automation", map[string]any{"name": "x", "agentId": "claude"}); !strings.Contains(errText, "schedule") {
		t.Fatalf("automation without a trigger = %q", errText)
	}
	auto, errText := c.tool("create_automation", map[string]any{"name": "Morning triage", "agentId": "claude", "schedule": "0 9 * * 1-5", "prompt": "Triage new issues"})
	if errText != "" || auto.(map[string]any)["kind"] != "schedule" {
		t.Fatalf("create_automation = %v %s", auto, errText)
	}
	id := auto.(map[string]any)["id"].(string)
	// Pausing keeps the prompt the REST update would otherwise clear.
	paused, errText := c.tool("update_automation", map[string]any{"id": id, "enabled": false})
	if errText != "" || paused.(map[string]any)["enabled"] != nil || paused.(map[string]any)["prompt"] != "Triage new issues" {
		t.Fatalf("update_automation = %v %s", paused, errText)
	}
	list, _ := c.tool("list_automations", map[string]any{})
	if len(list.([]any)) != 1 {
		t.Fatalf("list_automations = %v", list)
	}
}

func TestMCPToolsEditTheSkipCheck(t *testing.T) {
	ts := newTestServer(t)
	c := &mcpClient{t: t, url: ts.URL}
	auto, errText := c.tool("create_automation", map[string]any{"name": "New issues", "agentId": "claude", "provider": "github", "instance": "acme/api",
		"skip": map[string]any{"words": []string{"video editor"}}})
	if errText != "" {
		t.Fatalf("create_automation = %s", errText)
	}
	id := auto.(map[string]any)["id"].(string)
	updated, errText := c.tool("update_automation", map[string]any{"id": id, "skip": map[string]any{"labels": []string{"video"}}})
	skip, _ := updated.(map[string]any)["skip"].(map[string]any)
	if errText != "" || skip == nil || skip["words"] != nil || len(skip["labels"].([]any)) != 1 {
		t.Fatalf("update_automation skip = %v %s", updated, errText)
	}

	if _, errText := c.tool("create_assignment_rule", map[string]any{"name": "nobody"}); !strings.Contains(errText, "agentId or groupId") {
		t.Fatalf("rule without an assignee = %q", errText)
	}
	agent := postJSON[domain.Agent](t, ts.URL+"/api/v1/agents", map[string]any{"workspaceId": "ws_default", "name": "dev", "backend": "codex"})
	rule, errText := c.tool("create_assignment_rule", map[string]any{"name": "issues", "provider": "github", "agentId": agent.ID})
	if errText != "" {
		t.Fatalf("create_assignment_rule = %s", errText)
	}
	ruleID := rule.(map[string]any)["id"].(string)
	changed, errText := c.tool("update_assignment_rule", map[string]any{"id": ruleID, "skip": map[string]any{"words": []string{"video editor"}}})
	if errText != "" || changed.(map[string]any)["skip"] == nil || changed.(map[string]any)["agentId"] != agent.ID {
		t.Fatalf("update_assignment_rule = %v %s", changed, errText)
	}
	rules, _ := c.tool("list_assignment_rules", map[string]any{})
	if len(rules.([]any)) != 1 || rules.([]any)[0].(map[string]any)["skip"] == nil {
		t.Fatalf("list_assignment_rules = %v", rules)
	}
}

func TestMCPToolsForIntegrationsAndApprovals(t *testing.T) {
	ts := newTestServer(t)
	c := &mcpClient{t: t, url: ts.URL}
	integrations, errText := c.tool("list_integrations", map[string]any{})
	if errText != "" {
		t.Fatal(errText)
	}
	available := integrations.(map[string]any)["available"].([]any)
	if len(available) == 0 {
		t.Fatalf("list_integrations = %v", integrations)
	}
	provider := available[0].(map[string]any)["id"].(string)
	next, errText := c.tool("connect_integration", map[string]any{"provider": provider})
	if errText != "" || !strings.Contains(next.(map[string]any)["next"].(string), "/providers") {
		t.Fatalf("connect_integration = %v %s", next, errText)
	}
	if _, errText := c.tool("connect_integration", map[string]any{"provider": "nope"}); !strings.Contains(errText, "unknown provider") {
		t.Fatalf("unknown provider = %q", errText)
	}
	pending, errText := c.tool("list_approvals", map[string]any{})
	if errText != "" || len(pending.([]any)) != 0 {
		t.Fatalf("list_approvals = %v %s", pending, errText)
	}
	if _, errText := c.tool("decide_approval", map[string]any{"id": "apr_missing", "decision": "approved"}); errText == "" {
		t.Fatal("deciding a missing approval succeeded")
	}
}

func TestMCPToolsBindResourcesToWorkspaces(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx := t.Context()
	if err := st.CreateWorkspace(ctx, &domain.Workspace{ID: "ws_other", Name: "Other", Slug: "other"}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertConnection(ctx, &domain.Connection{ID: "conn_a", Provider: "plane", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	c := &mcpClient{t: t, url: ts.URL}
	bind := func(resource, workspace string) (map[string]any, string) {
		v, errText := c.tool("bind_resource", map[string]any{"connectionId": "conn_a", "externalId": resource, "workspaceId": workspace})
		m, _ := v.(map[string]any)
		return m, errText
	}
	first, errText := bind("acme/p1", "ws_default")
	if errText != "" {
		t.Fatal(errText)
	}
	id := first["binding"].(map[string]any)["id"].(string)
	// A workspace takes several resources.
	if _, errText := bind("acme/p2", "ws_default"); errText != "" {
		t.Fatal(errText)
	}
	// Binding again changes nothing, the settings made since included.
	kept, _ := st.GetBinding(ctx, id)
	kept.Settings = map[string]string{"backlink": "true"}
	if err := st.UpsertBinding(ctx, kept); err != nil {
		t.Fatal(err)
	}
	if again, errText := bind("acme/p1", "ws_default"); errText != "" || again["note"] == nil {
		t.Fatalf("binding twice = %v %s", again, errText)
	}
	if kept, _ = st.GetBinding(ctx, id); kept.Settings["backlink"] != "true" {
		t.Fatalf("binding twice reset the settings: %+v", kept)
	}
	if _, errText := bind("acme/p1", "ws_other"); !strings.Contains(errText, "already bound") {
		t.Fatalf("binding into a second workspace = %q", errText)
	}
	if list, errText := c.tool("list_bindings", map[string]any{"workspaceId": "ws_default"}); errText != "" || len(list.([]any)) != 2 {
		t.Fatalf("list_bindings = %v %s", list, errText)
	}
	if list, _ := c.tool("list_bindings", map[string]any{"workspaceId": "ws_other"}); len(list.([]any)) != 0 {
		t.Fatalf("bindings of another workspace = %v", list)
	}

	// Unbinding says what goes, and goes ahead only once confirmed.
	if err := st.UpsertAutomation(ctx, &domain.Automation{ID: "auto_1", WorkspaceID: "ws_default", Name: "Fix it", Provider: "plane",
		Instance: "acme/p1", ConnectionID: "conn_a", AgentID: "codex", TriggerKind: domain.TriggerCreated, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	preview, errText := c.tool("unbind_resource", map[string]any{"id": id})
	if errText != "" || len(preview.(map[string]any)["automationsDeleted"].([]any)) != 1 {
		t.Fatalf("unbind preview = %v %s", preview, errText)
	}
	if b, _ := st.GetBinding(ctx, id); b == nil {
		t.Fatal("unbound without confirmation")
	}
	if _, errText := c.tool("unbind_resource", map[string]any{"id": id, "confirm": true}); errText != "" {
		t.Fatal(errText)
	}
	if b, _ := st.GetBinding(ctx, id); b != nil {
		t.Fatalf("still bound: %+v", b)
	}
	if _, errText := c.tool("list_bindable_resources", map[string]any{"connectionId": "conn_missing"}); !strings.Contains(errText, "unknown connection") {
		t.Fatalf("missing connection = %q", errText)
	}
}
