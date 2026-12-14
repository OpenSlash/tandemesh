// Package mcp serves the Model Context Protocol over Streamable HTTP, so AI
// tools and the assistant agent can operate a plane. Tools reach the plane
// through its own REST routes (see Caller), never the store: validation,
// authorization, audit and side effects stay in one place, and a tool can do
// nothing the caller could not do over REST.
package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
)

// Caller performs a request against the plane's REST API as the user who
// called the tool.
type Caller interface {
	Call(ctx context.Context, method, path string, query url.Values, body any) (status int, data json.RawMessage, err error)
}

// Tool is one operation offered to models.
type Tool struct {
	Name        string
	Description string
	// Schema is the JSON Schema of the arguments object.
	Schema map[string]any
	Run    func(ctx context.Context, c Caller, args json.RawMessage) (any, error)
}

// Server answers MCP requests with a fixed set of tools.
type Server struct {
	Name, Version string
	Tools         []Tool
}

// protocolVersions are the MCP revisions this server speaks, newest first.
var protocolVersions = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

const (
	codeParse          = -32700
	codeInvalidRequest = -32600
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
)

// ServeHTTP handles one POST of a JSON-RPC message or batch. Notifications
// get 202 with no body; requests get their responses as JSON. The server
// never starts streams of its own, so GET is not allowed.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request, c Caller) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "this MCP server takes POSTed JSON-RPC messages", http.StatusMethodNotAllowed)
		return
	}
	var raw json.RawMessage
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&raw); err != nil {
		writeJSON(w, http.StatusBadRequest, response{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{codeParse, err.Error()}})
		return
	}
	var batch []json.RawMessage
	isBatch := len(raw) > 0 && raw[0] == '['
	if isBatch {
		if err := json.Unmarshal(raw, &batch); err != nil || len(batch) == 0 {
			writeJSON(w, http.StatusBadRequest, response{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{codeInvalidRequest, "empty or invalid batch"}})
			return
		}
	} else {
		batch = []json.RawMessage{raw}
	}
	var out []response
	for _, msg := range batch {
		if resp, ok := s.handle(r.Context(), c, msg); ok {
			out = append(out, resp)
		}
	}
	switch {
	case len(out) == 0:
		w.WriteHeader(http.StatusAccepted)
	case isBatch:
		writeJSON(w, http.StatusOK, out)
	default:
		writeJSON(w, http.StatusOK, out[0])
	}
}

// handle answers one message; ok is false for notifications and responses.
func (s *Server) handle(ctx context.Context, c Caller, msg json.RawMessage) (response, bool) {
	var req request
	if err := json.Unmarshal(msg, &req); err != nil || req.JSONRPC != "2.0" {
		return response{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{codeInvalidRequest, "not a JSON-RPC 2.0 message"}}, true
	}
	if len(req.ID) == 0 || req.Method == "" {
		return response{}, false
	}
	resp := response{JSONRPC: "2.0", ID: req.ID}
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p) // a missing version gets the newest
		version := protocolVersions[0]
		if slices.Contains(protocolVersions, p.ProtocolVersion) {
			version = p.ProtocolVersion
		}
		resp.Result = map[string]any{
			"protocolVersion": version,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": s.Name, "version": s.Version},
			"instructions": "You operate a Tandemesh plane for the user: workspaces, agents, machines, tasks, runs, " +
				"automations, skills, integrations, the repositories bound to workspaces, and approvals. Start with overview to see how the work is going. " +
				"Ids returned by one tool are what the others take. Before changing many things at once, or deciding " +
				"an approval, say what you will do and wait for the user. After a change, say briefly what changed, " +
				"with names and ids. Tools act with the user's own permissions; integrations are connected by the " +
				"user in the Tandemesh app. Read and change Tandemesh only through these tools, never through its " +
				"database, files or source code on this machine; when no tool does what the user asks, say so.",
		}
	case "ping":
		resp.Result = map[string]any{}
	case "tools/list":
		tools := make([]map[string]any, 0, len(s.Tools))
		for _, t := range s.Tools {
			tools = append(tools, map[string]any{"name": t.Name, "description": t.Description, "inputSchema": t.Schema})
		}
		resp.Result = map[string]any{"tools": tools}
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			resp.Error = &rpcError{codeInvalidParams, err.Error()}
			break
		}
		i := slices.IndexFunc(s.Tools, func(t Tool) bool { return t.Name == p.Name })
		if i < 0 {
			resp.Error = &rpcError{codeInvalidParams, fmt.Sprintf("unknown tool %q", p.Name)}
			break
		}
		if len(p.Arguments) == 0 || string(p.Arguments) == "null" {
			p.Arguments = json.RawMessage("{}")
		}
		resp.Result = toolResult(s.Tools[i].Run(ctx, c, p.Arguments))
	default:
		resp.Error = &rpcError{codeMethodNotFound, fmt.Sprintf("method %q is not supported", req.Method)}
	}
	return resp, true
}

// toolResult reports a tool's outcome. Failures are results with isError,
// not protocol errors, so the model sees why and can correct itself.
func toolResult(value any, err error) map[string]any {
	if err != nil {
		return map[string]any{"isError": true, "content": []map[string]any{{"type": "text", "text": err.Error()}}}
	}
	text, mErr := json.Marshal(value)
	if mErr != nil {
		return map[string]any{"isError": true, "content": []map[string]any{{"type": "text", "text": mErr.Error()}}}
	}
	return map[string]any{"content": []map[string]any{{"type": "text", "text": string(text)}}}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
