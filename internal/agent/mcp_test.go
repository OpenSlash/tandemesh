package agent

import (
	"testing"

	"github.com/OpenSlash/agent-bridge/acp"
)

func TestHTTPServersAreBridgedForAgentsWithoutHTTP(t *testing.T) {
	servers := []MCPServer{{Name: "plane", URL: "http://p/api/v1/mcp"}, {Name: "fs", Command: "npx"}}
	bridge := func(s MCPServer) (MCPServer, bool) { return MCPServer{Name: s.Name, Command: "bridge"}, true }
	a := NewACP(ACPConfig{Command: "x", MCPBridge: bridge})
	if got := a.mcpServersFor(acp.Capabilities{MCPHTTP: true}, servers); got[0].URL == "" {
		t.Fatalf("an HTTP-capable agent got %+v", got)
	}
	if got := a.mcpServersFor(acp.Capabilities{}, servers); got[0].Command != "bridge" || got[1].Command != "npx" {
		t.Fatalf("bridged = %+v", got)
	}
	if got := NewACP(ACPConfig{Command: "x"}).mcpServersFor(acp.Capabilities{}, servers); len(got) != 1 || got[0].Name != "fs" {
		t.Fatalf("without a bridge = %+v", got)
	}
}
