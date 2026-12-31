package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"

	"github.com/OpenSlash/tandemesh/internal/assistant"
	"github.com/OpenSlash/tandemesh/internal/brand"
	"github.com/OpenSlash/tandemesh/internal/mcp"
)

// mcpServer is the plane's tool set; tools run as the caller (see mcpCaller).
var mcpServer = &mcp.Server{Name: brand.Name, Tools: mcp.Tools()}

// docsMCPServer is the document tools alone, for task runs.
var docsMCPServer = &mcp.Server{Name: brand.Name + " docs", Tools: mcp.DocTools()}

func (s *Server) serveDocsMCP(w http.ResponseWriter, r *http.Request) {
	srv := *docsMCPServer
	srv.Version = Version
	srv.ServeHTTP(w, r, &mcpCaller{root: s.root, outer: r})
}

// serveRunMCP serves a run its own tools: report_outcome for a task run, and
// the document tools when its token reads documents. A group's member has no
// outcome of its own: the group decides what comes of the task.
func (s *Server) serveRunMCP(w http.ResponseWriter, r *http.Request) {
	claims, ok := assistantClaims(r.Context())
	if !ok || claims.Scope != assistant.ScopeRun || claims.RunID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	run, err := s.store.GetRun(r.Context(), claims.RunID)
	if err != nil {
		http.Error(w, "read run: "+err.Error(), http.StatusInternalServerError)
		return
	}
	var tools []mcp.Tool
	if run != nil && run.WorksOnTask() && !s.groupMemberRun(r.Context(), run) {
		tools = mcp.RunTools(claims.RunID)
	}
	if claims.Docs {
		tools = append(tools, mcp.DocTools()...)
	}
	srv := mcp.Server{Name: brand.Name, Version: Version, Tools: tools}
	srv.ServeHTTP(w, r, &mcpCaller{root: s.root, outer: r})
}

func (s *Server) serveMCP(w http.ResponseWriter, r *http.Request) {
	srv := *mcpServer
	srv.Version = Version
	srv.ServeHTTP(w, r, &mcpCaller{root: s.root, outer: r})
}

// mcpCaller sends a tool's REST call through the whole router with the
// MCP request's credentials, so it is authorized, audited and handled
// exactly like the same call from the web UI.
type mcpCaller struct {
	root  http.Handler
	outer *http.Request
}

func (c *mcpCaller) Call(ctx context.Context, method, path string, query url.Values, body any) (int, json.RawMessage, error) {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return 0, nil, err
		}
	}
	// A fresh context: chi treats a request already carrying a route
	// context as one for a sub-router. Cancellation still follows the call.
	inner, cancel := context.WithCancel(context.Background())
	defer cancel()
	stop := context.AfterFunc(ctx, cancel)
	defer stop()
	u := url.URL{Path: path, RawQuery: query.Encode()}
	req, err := http.NewRequestWithContext(inner, method, u.String(), bytes.NewReader(payload))
	if err != nil {
		return 0, nil, err
	}
	req.Header = c.outer.Header.Clone()
	req.Header.Del("Content-Length")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Tandemesh-Via", "mcp")
	req.RemoteAddr = c.outer.RemoteAddr
	req.Host = c.outer.Host
	rec := httptest.NewRecorder()
	c.root.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes(), nil
}
