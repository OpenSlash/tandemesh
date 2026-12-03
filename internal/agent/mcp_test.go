package agent

import "testing"

func TestMCPServersPayload(t *testing.T) {
	servers := []MCPServer{
		{Name: "fs", Command: "npx", Args: []string{"-y", "server-fs"}, Env: map[string]string{"ROOT": "/tmp"}},
		{Name: "web", URL: "https://mcp.example.com/sse"},
		{Name: ""},
	}
	out := mcpServersPayload(servers)
	if len(out) != 2 {
		t.Fatalf("payload = %+v", out)
	}
	first, ok := out[0].(map[string]any)
	if !ok || first["name"] != "fs" || first["command"] != "npx" {
		t.Fatalf("first = %+v", out[0])
	}
	if _, ok := first["env"]; !ok {
		t.Fatalf("env missing: %+v", first)
	}
	second := out[1].(map[string]any)
	if second["url"] != "https://mcp.example.com/sse" {
		t.Fatalf("second = %+v", second)
	}
	if _, ok := second["command"]; ok {
		t.Fatalf("url server should not carry command: %+v", second)
	}
	if second["type"] != "sse" {
		t.Fatalf("an /sse server = %+v", second)
	}
}

func TestHTTPMCPServerCarriesHeaders(t *testing.T) {
	out := mcpServersPayload([]MCPServer{{Name: "plane", URL: "http://127.0.0.1:8080/api/v1/mcp", Headers: map[string]string{"Authorization": "Bearer x"}}})
	got := out[0].(map[string]any)
	headers, _ := got["headers"].([]map[string]string)
	if got["type"] != "http" || len(headers) != 1 || headers[0]["name"] != "Authorization" || headers[0]["value"] != "Bearer x" {
		t.Fatalf("http server = %+v", got)
	}
}
