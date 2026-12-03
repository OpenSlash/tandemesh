package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type mcpClient struct {
	t     *testing.T
	url   string
	token string
	id    int
}

func (c *mcpClient) post(method string, params any) (int, map[string]any) {
	c.t.Helper()
	c.id++
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": c.id, "method": method, "params": params})
	req, _ := http.NewRequest(http.MethodPost, c.url+"/api/v1/mcp", bytes.NewReader(body))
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
