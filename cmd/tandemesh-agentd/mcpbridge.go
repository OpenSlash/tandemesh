package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/agent"
)

// mcpHeadersEnv carries an HTTP MCP server's headers to the bridge. They
// hold the plane token, so they stay out of the command line.
const mcpHeadersEnv = "TANDEMESH_MCP_HEADERS"

// stdioMCPBridge runs an HTTP MCP server through `tandemesh-agentd
// mcp-bridge`, for agents that only start MCP servers as processes.
func stdioMCPBridge(s agent.MCPServer) (agent.MCPServer, bool) {
	exe, err := os.Executable()
	if err != nil {
		return agent.MCPServer{}, false
	}
	headers, err := json.Marshal(s.Headers)
	if err != nil {
		return agent.MCPServer{}, false
	}
	return agent.MCPServer{
		Name:    s.Name,
		Command: exe,
		Args:    []string{"mcp-bridge", s.URL},
		Env:     map[string]string{mcpHeadersEnv: string(headers)},
	}, true
}

// runMCPBridge relays newline-delimited JSON-RPC from stdin to a Streamable
// HTTP MCP server and writes its answers to stdout, one per line.
func runMCPBridge(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, "usage: tandemesh-agentd mcp-bridge <url>")
		return 2
	}
	headers := map[string]string{}
	if raw := os.Getenv(mcpHeadersEnv); raw != "" {
		if err := json.Unmarshal([]byte(raw), &headers); err != nil {
			fmt.Fprintln(stderr, "mcp-bridge:", mcpHeadersEnv, "is not a JSON object")
			return 2
		}
	}
	client := &http.Client{Timeout: 2 * time.Minute}
	out := bufio.NewWriter(stdout)
	in := bufio.NewScanner(stdin)
	in.Buffer(make([]byte, 64<<10), 16<<20)
	for in.Scan() {
		line := bytes.TrimSpace(in.Bytes())
		if len(line) == 0 {
			continue
		}
		reply := relayMCP(client, args[0], headers, line)
		if len(reply) == 0 {
			continue
		}
		out.Write(reply)
		out.WriteByte('\n')
		out.Flush()
	}
	return 0
}

// relayMCP posts one message and returns the answer to write, if any.
// Failures become JSON-RPC errors for requests, so the agent is not left
// waiting; notifications have nobody to tell.
func relayMCP(c *http.Client, url string, headers map[string]string, msg []byte) []byte {
	var probe struct {
		ID json.RawMessage `json:"id"`
	}
	_ = json.Unmarshal(msg, &probe) // a batch or garbage has no single id
	fail := func(reason string) []byte {
		if len(probe.ID) == 0 {
			return nil
		}
		b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": probe.ID, "error": map[string]any{"code": -32603, "message": reason}})
		return b
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(msg))
	if err != nil {
		return fail(err.Error())
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.Do(req)
	if err != nil {
		return fail("plane unreachable: " + err.Error())
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	switch {
	case resp.StatusCode == http.StatusAccepted:
		return nil
	case resp.StatusCode != http.StatusOK:
		return fail(fmt.Sprintf("plane answered HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body))))
	}
	// One JSON value per line: compact what the server indented or ended with a newline.
	var compact bytes.Buffer
	if err := json.Compact(&compact, body); err != nil {
		return fail("plane answered with invalid JSON")
	}
	return compact.Bytes()
}

// approvalHook is how Codex asks agentd before it uses a tool. Without the
// path to this program, runs that need it fail.
func approvalHook() []string {
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	return []string{exe, "approve-tool"}
}

func runApproveTool(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, "usage: tandemesh-agentd approve-tool <address>")
		return 2 // which Codex takes as a no
	}
	if err := agent.AskFromHook(args[0], stdin, stdout); err != nil {
		fmt.Fprintln(stderr, "approve-tool:", err)
		return 2
	}
	return 0
}
