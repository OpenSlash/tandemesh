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

func TestHTTPServersAreBridgedForAgentsWithoutHTTP(t *testing.T) {
	servers := []MCPServer{{Name: "plane", URL: "http://p/api/v1/mcp"}, {Name: "fs", Command: "npx"}}
	bridge := func(s MCPServer) (MCPServer, bool) { return MCPServer{Name: s.Name, Command: "bridge"}, true }
	a := NewACP(ACPConfig{Command: "x", MCPBridge: bridge})
	if got := a.mcpServersFor(acpCapabilities{MCPHTTP: true}, servers); got[0].URL == "" {
		t.Fatalf("an HTTP-capable agent got %+v", got)
	}
	if got := a.mcpServersFor(acpCapabilities{}, servers); got[0].Command != "bridge" || got[1].Command != "npx" {
		t.Fatalf("bridged = %+v", got)
	}
	if got := NewACP(ACPConfig{Command: "x"}).mcpServersFor(acpCapabilities{}, servers); len(got) != 1 || got[0].Name != "fs" {
		t.Fatalf("without a bridge = %+v", got)
	}
}

func TestStdioServersCarryEnvAsPairs(t *testing.T) {
	got := mcpServersPayload([]MCPServer{{Name: "fs", Command: "npx", Env: map[string]string{"B": "2", "A": "1"}}})[0].(map[string]any)
	env, _ := got["env"].([]map[string]string)
	args, _ := got["args"].([]string)
	if len(env) != 2 || env[0]["name"] != "A" || env[0]["value"] != "1" || args == nil {
		t.Fatalf("stdio server = %+v", got)
	}
}
