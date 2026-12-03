package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"testing"
)

func TestMCPServersPayload(t *testing.T) {
	servers := []MCPServer{
		{Name: "fs", Command: "npx", Args: []string{"-y", "server-fs"}, Env: map[string]string{"ROOT": "/tmp"}},
		{Name: "web", URL: "https://mcp.example.com/sse"},
		{Name: ""},
	}
	out := mcpServersPayload(servers, 1)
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
	out := mcpServersPayload([]MCPServer{{Name: "plane", URL: "http://127.0.0.1:8080/api/v1/mcp", Headers: map[string]string{"Authorization": "Bearer x"}}}, 2)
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
	got := mcpServersPayload([]MCPServer{{Name: "fs", Command: "npx", Env: map[string]string{"B": "2", "A": "1"}}}, 1)[0].(map[string]any)
	env, _ := got["env"].([]map[string]string)
	args, _ := got["args"].([]string)
	if len(env) != 2 || env[0]["name"] != "A" || env[0]["value"] != "1" || args == nil {
		t.Fatalf("stdio server = %+v", got)
	}
}

func TestStdioServersAreTypedOnlyInProtocolTwo(t *testing.T) {
	servers := []MCPServer{{Name: "fs", Command: "npx"}}
	if _, typed := mcpServersPayload(servers, 1)[0].(map[string]any)["type"]; typed {
		t.Fatal("v1 stdio server carries a type")
	}
	if got := mcpServersPayload(servers, 2)[0].(map[string]any)["type"]; got != "stdio" {
		t.Fatalf("v2 stdio type = %v", got)
	}
}

// fakeInitialize answers initialize with result and returns what the client read.
func fakeInitialize(t *testing.T, result string) acpCapabilities {
	t.Helper()
	toAgent, fromClient := io.Pipe()
	toClient, fromAgent := io.Pipe()
	go func() {
		dec := json.NewDecoder(toAgent)
		for {
			var req struct {
				ID int `json:"id"`
			}
			if dec.Decode(&req) != nil {
				return
			}
			fmt.Fprintf(fromAgent, `{"jsonrpc":"2.0","id":%d,"result":%s}`+"\n", req.ID, result)
		}
	}()
	t.Cleanup(func() { fromClient.Close(); fromAgent.Close() })
	_, caps, err := initializeACPCaps(context.Background(), newRPCClient(fromClient, toClient), "auto")
	if err != nil {
		t.Fatal(err)
	}
	return caps
}

func TestMCPOverHTTPIsReadFromBothProtocols(t *testing.T) {
	if !fakeInitialize(t, `{"protocolVersion":2,"capabilities":{"session":{"mcp":{"stdio":{},"http":{}}}}}`).MCPHTTP {
		t.Fatal("v2 http capability missed")
	}
	if !fakeInitialize(t, `{"protocolVersion":1,"agentCapabilities":{"mcpCapabilities":{"http":true}}}`).MCPHTTP {
		t.Fatal("v1 http capability missed")
	}
	if fakeInitialize(t, `{"protocolVersion":2,"capabilities":{"session":{"mcp":{"stdio":{}}}}}`).MCPHTTP {
		t.Fatal("stdio-only agent read as http")
	}
}

func TestAutoModeIsFoundInEveryShape(t *testing.T) {
	tests := map[string]struct {
		created, method string
	}{
		"modes":             {`{"modes":{"currentModeId":"auto","availableModes":[{"id":"default"},{"id":"auto"}]}}`, "session/set_mode"},
		"config option":     {`{"configOptions":[{"id":"mode","category":"mode","currentValue":"auto","options":[{"value":"default"}]}]}`, "session/set_config_option"},
		"mixed options":     {`{"configOptions":[{"id":"thinking","type":"boolean","currentValue":true},{"id":"mode","category":"mode","currentValue":"auto","options":[{"value":"default"}]}]}`, "session/set_config_option"},
		"configId (0.106)":  {`{"configOptions":[{"configId":"mode","category":"mode","type":"select","currentValue":"auto","options":[{"value":"default"}]}]}`, "session/set_config_option"},
		"grouped options":   {`{"configOptions":[{"id":"mode","currentValue":"auto","options":[{"group":"Ask","options":[{"value":"default"}]}]}]}`, "session/set_config_option"},
		"chosen on purpose": {`{"modes":{"currentModeId":"acceptEdits","availableModes":[{"id":"default"}]}}`, ""},
	}
	for name, tc := range tests {
		if method, _, _ := autoModeSwitch("s", json.RawMessage(tc.created)); method != tc.method {
			t.Errorf("%s: method = %q, want %q", name, method, tc.method)
		}
	}
}

func TestModeOptionNamedByConfigIDIsSetByThatID(t *testing.T) {
	_, params, _ := autoModeSwitch("s", json.RawMessage(`{"configOptions":[{"configId":"mode","category":"mode","currentValue":"auto","options":[{"value":"default"}]}]}`))
	if params["configId"] != "mode" || params["type"] != "id" || params["value"] != "default" {
		t.Fatalf("params = %v", params)
	}
}
