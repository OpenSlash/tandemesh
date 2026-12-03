package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

type noCaller struct{}

func (noCaller) Call(context.Context, string, string, url.Values, any) (int, json.RawMessage, error) {
	return 0, nil, errors.New("no plane in this test")
}

func serve(t *testing.T, method, body string) *httptest.ResponseRecorder {
	t.Helper()
	s := &Server{Name: "test", Version: "1", Tools: []Tool{{
		Name: "fails", Description: "always fails", Schema: schema(map[string]any{}),
		Run: func(context.Context, Caller, json.RawMessage) (any, error) { return nil, errors.New("plane said no") },
	}}}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(method, "/mcp", strings.NewReader(body)), noCaller{})
	return rec
}

func TestBatchesAnswerEveryRequestButNotNotifications(t *testing.T) {
	rec := serve(t, http.MethodPost, `[{"jsonrpc":"2.0","id":1,"method":"ping"},{"jsonrpc":"2.0","method":"notifications/initialized"},{"jsonrpc":"2.0","id":2,"method":"nope"}]`)
	var out []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || len(out) != 2 {
		t.Fatalf("batch = %d %s", rec.Code, rec.Body)
	}
	if out[1]["error"].(map[string]any)["code"].(float64) != codeMethodNotFound {
		t.Fatalf("unknown method = %v", out[1])
	}
}

func TestToolFailuresAreResultsTheModelCanRead(t *testing.T) {
	rec := serve(t, http.MethodPost, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"fails"}}`)
	if !strings.Contains(rec.Body.String(), `"isError":true`) || !strings.Contains(rec.Body.String(), "plane said no") {
		t.Fatalf("tool failure = %s", rec.Body)
	}
	rec = serve(t, http.MethodPost, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"missing"}}`)
	if !strings.Contains(rec.Body.String(), `"code":-32602`) {
		t.Fatalf("unknown tool = %s", rec.Body)
	}
}

func TestOnlyPostIsServed(t *testing.T) {
	if rec := serve(t, http.MethodGet, ""); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET = %d", rec.Code)
	}
	if rec := serve(t, http.MethodPost, "{not json"); rec.Code != http.StatusBadRequest {
		t.Fatalf("garbage = %d", rec.Code)
	}
}

func TestEveryToolDescribesItself(t *testing.T) {
	seen := map[string]bool{}
	for _, tool := range Tools() {
		if tool.Description == "" || tool.Schema["type"] != "object" || tool.Run == nil || seen[tool.Name] {
			t.Errorf("tool %q is incomplete or duplicated", tool.Name)
		}
		seen[tool.Name] = true
	}
}

func TestLayoutFollowsDependenciesAndKeepsGivenPositions(t *testing.T) {
	nodes := []map[string]any{
		{"id": "a"},
		{"id": "b", "needs": []any{"a"}},
		{"id": "c", "needs": []any{"a"}},
		{"id": "d", "needs": []any{"b", "c"}, "position": map[string]any{"x": 1, "y": 2}},
	}
	layoutWorkflow(nodes)
	pos := func(i int) map[string]any { return nodes[i]["position"].(map[string]any) }
	if pos(0)["x"] != 60 || pos(1)["x"] != 320 || pos(2)["x"] != 320 || pos(1)["y"] == pos(2)["y"] {
		t.Fatalf("layout = %v %v %v", pos(0), pos(1), pos(2))
	}
	if pos(3)["x"] != 1 {
		t.Fatal("a given position was moved")
	}
}
