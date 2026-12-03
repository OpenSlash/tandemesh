package main

import (
	"strings"

	"github.com/OpenSlash/tandemesh/internal/agent"
)

// resolveMCPServers turns plane-relative MCP addresses into absolute ones.
// The plane cannot know which of its addresses this machine reaches (a LAN
// IP, a Tailscale name, loopback for the desktop's own agentd), so it sends
// a path and agentd prefixes the address it uses itself.
func resolveMCPServers(plane string, servers []agent.MCPServer) []agent.MCPServer {
	out := make([]agent.MCPServer, 0, len(servers))
	for _, s := range servers {
		if strings.HasPrefix(s.URL, "/") {
			s.URL = strings.TrimRight(plane, "/") + s.URL
		}
		out = append(out, s)
	}
	return out
}
