package main

import (
	"testing"

	"github.com/OpenSlash/tandemesh/internal/agent"
)

func TestPlaneRelativeMCPServersUseThePlaneAddress(t *testing.T) {
	got := resolveMCPServers("http://100.64.0.1:8080/", []agent.MCPServer{
		{Name: "tandemesh", URL: "/api/v1/mcp"},
		{Name: "web", URL: "https://mcp.example.com/mcp"},
		{Name: "fs", Command: "npx"},
	})
	if got[0].URL != "http://100.64.0.1:8080/api/v1/mcp" || got[1].URL != "https://mcp.example.com/mcp" || got[2].Command != "npx" {
		t.Fatalf("resolved = %+v", got)
	}
}
