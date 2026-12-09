package api

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/assistant"
	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/store"
)

// newAssistantPlane is a desktop-like plane (local token required) with a
// signing key for assistant tokens.
func newAssistantPlane(t *testing.T) (*httptest.Server, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "plane.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{User: "me", LocalToken: "desk-token", SessionKey: "plane-session-key"}
	ts := httptest.NewServer(New(cfg, st, nil, hub.New(), testRegistry(), nil, slog.New(slog.NewTextHandler(io.Discard, nil))).Router())
	t.Cleanup(ts.Close)
	return ts, st
}

func call(t *testing.T, method, url, bearer string, body any) (int, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	}
	req, _ := http.NewRequest(method, url, reader)
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func TestAssistantRunsGetThePlaneToolsOverTheHTTPLease(t *testing.T) {
	ts, st := newAssistantPlane(t)
	ctx := t.Context()
	mtk := testMachineToken(t, st, "mch_desk")
	status, out := call(t, http.MethodPut, ts.URL+"/api/v1/assistant", "desk-token", map[string]any{"backend": "claude"})
	if status != http.StatusCreated {
		t.Fatalf("create assistant = %d %v", status, out)
	}
	created := out["agent"].(map[string]any)
	stored, _ := st.GetAgent(ctx, created["id"].(string))
	stored.Tools = map[string]any{"approval": map[string]any{"ask": []string{"Bash"}}}
	if err := st.UpsertAgent(ctx, stored); err != nil {
		t.Fatal(err)
	}
	status, sess := call(t, http.MethodPost, ts.URL+"/api/v1/sessions", "desk-token", map[string]any{"workspaceId": "ws_default", "mode": "chat", "agentId": created["id"]})
	if status/100 != 2 {
		t.Fatalf("session = %d %v", status, sess)
	}
	status, run := call(t, http.MethodPost, ts.URL+"/api/v1/sessions/"+sess["id"].(string)+"/runs", "desk-token", map[string]any{"prompt": "How is the work going?"})
	if status/100 != 2 {
		t.Fatalf("session run = %d %v", status, run)
	}
	if _, ok, err := st.AssignRun(ctx, run["id"].(string), "mch_desk", time.Now().Add(time.Minute)); err != nil || !ok {
		t.Fatalf("assign = %v %v", ok, err)
	}

	leased := machineDo[struct {
		ID         string   `json:"id"`
		AskTools   []string `json:"askTools"`
		MCPServers []struct {
			Name    string            `json:"name"`
			URL     string            `json:"url"`
			Headers map[string]string `json:"headers"`
		} `json:"mcpServers"`
	}](t, http.MethodGet, ts.URL+"/api/v1/agentd/lease?machineId=mch_desk&wait=1s", mtk, nil)
	// The agent's own settings now reach agentd over HTTP too.
	if leased.ID != run["id"] || len(leased.AskTools) != 1 || leased.AskTools[0] != "Bash" {
		t.Fatalf("lease = %+v", leased)
	}
	if len(leased.MCPServers) != 1 || leased.MCPServers[0].URL != "/api/v1/mcp" {
		t.Fatalf("assistant MCP servers = %+v", leased.MCPServers)
	}
	token := leased.MCPServers[0].Headers["Authorization"][len("Bearer "):]

	// The token works on the plane's MCP server and REST API, as the user...
	c := &mcpClient{t: t, url: ts.URL, token: token}
	overview, errText := c.tool("overview", map[string]any{})
	if errText != "" || overview.(map[string]any)["workspaces"] == nil {
		t.Fatalf("overview with the assistant token = %v %s", overview, errText)
	}
	if status, _ := call(t, http.MethodGet, ts.URL+"/api/v1/tasks", token, nil); status != http.StatusOK {
		t.Fatalf("REST with the assistant token = %d", status)
	}
	// ...but not as a machine, and a forged one gets nowhere.
	if status, _ := call(t, http.MethodGet, ts.URL+"/api/v1/agentd/lease?machineId=mch_desk&wait=1s", token, nil); status != http.StatusUnauthorized {
		t.Fatalf("agentd route with the assistant token = %d", status)
	}
	if status, _ := call(t, http.MethodGet, ts.URL+"/api/v1/tasks", token+"x", nil); status != http.StatusUnauthorized {
		t.Fatalf("forged assistant token = %d", status)
	}
}

// The assistant stays out of agent lists and of every workspace's work: it
// is reached only from its own conversations.
func TestAssistantIsHiddenAndBelongsToNoWorkspace(t *testing.T) {
	ts, _ := newAssistantPlane(t)
	// Only its own endpoint makes an agent the assistant.
	if status, out := call(t, http.MethodPost, ts.URL+"/api/v1/agents", "desk-token", map[string]any{
		"name": "Assistant", "backend": "claude", "role": assistant.Role,
	}); status != http.StatusBadRequest {
		t.Fatalf("agent with a role = %d %v", status, out)
	}
	status, out := call(t, http.MethodPut, ts.URL+"/api/v1/assistant", "desk-token", map[string]any{"backend": "claude"})
	if status != http.StatusCreated {
		t.Fatalf("create assistant = %d %v", status, out)
	}
	id := out["agent"].(map[string]any)["id"].(string)
	if status, out := call(t, http.MethodPut, ts.URL+"/api/v1/assistant", "desk-token", map[string]any{"backend": "codex"}); status != http.StatusOK || out["agent"].(map[string]any)["id"] != id {
		t.Fatalf("move assistant = %d %v", status, out)
	}
	if status, out := call(t, http.MethodPut, ts.URL+"/api/v1/agents/"+id, "desk-token", map[string]any{"name": "x", "backend": "claude"}); status != http.StatusBadRequest {
		t.Fatalf("generic update of the assistant = %d %v", status, out)
	}
	listed := func(query string) bool {
		_, out := call(t, http.MethodGet, ts.URL+"/api/v1/agents?"+query, "desk-token", nil)
		items, _ := out["items"].([]any)
		for _, item := range items {
			if item.(map[string]any)["id"] == id {
				return true
			}
		}
		return false
	}
	if listed("workspace=ws_default") || listed("workspace=all") {
		t.Fatal("assistant listed among agents")
	}
	if !listed("workspace=all&role=assistant") {
		t.Fatal("assistant not found by its role")
	}
	if _, out := call(t, http.MethodGet, ts.URL+"/api/v1/assistant", "desk-token", nil); out["agent"].(map[string]any)["id"] != id {
		t.Fatalf("assistant = %v", out)
	}
	if status, out := call(t, http.MethodPost, ts.URL+"/api/v1/automations", "desk-token", map[string]any{
		"workspaceId": "ws_default", "kind": "schedule", "name": "triage", "schedule": "0 9 * * 1-5", "agentId": id, "prompt": "triage",
	}); status != http.StatusBadRequest || out["error"].(map[string]any)["code"] != "E_AGENT" {
		t.Fatalf("automation on the assistant = %d %v", status, out)
	}
	if status, out := call(t, http.MethodPost, ts.URL+"/api/v1/sessions", "desk-token", map[string]any{"workspaceId": "ws_default", "mode": "chat", "agentId": id}); status/100 != 2 {
		t.Fatalf("assistant conversation = %d %v", status, out)
	}
}

func TestOtherAgentsGetNoPlaneTools(t *testing.T) {
	ts, st := newAssistantPlane(t)
	mtk := testMachineToken(t, st, "mch_desk")
	if err := st.CreateRun(t.Context(), &domain.Run{ID: "run_plain", AgentID: "claude", Work: domain.WorkRef{Provider: "local", Type: "task", ID: "1"}}); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := st.AssignRun(t.Context(), "run_plain", "mch_desk", time.Now().Add(time.Minute)); err != nil || !ok {
		t.Fatalf("assign = %v %v", ok, err)
	}
	leased := machineDo[struct {
		MCPServers []any `json:"mcpServers"`
	}](t, http.MethodGet, ts.URL+"/api/v1/agentd/lease?machineId=mch_desk&wait=1s", mtk, nil)
	if len(leased.MCPServers) != 0 {
		t.Fatalf("a plain agent got %v", leased.MCPServers)
	}
}

func TestASessionShowsWhyItsRunFailed(t *testing.T) {
	ts, st := newAssistantPlane(t)
	ctx := t.Context()
	mtk := testMachineToken(t, st, "mch_desk")
	_, sess := call(t, http.MethodPost, ts.URL+"/api/v1/sessions", "desk-token", map[string]any{"workspaceId": "ws_default", "mode": "chat", "agentId": "claude"})
	sid := sess["id"].(string)
	_, run := call(t, http.MethodPost, ts.URL+"/api/v1/sessions/"+sid+"/runs", "desk-token", map[string]any{"prompt": "hello"})
	id := run["id"].(string)
	fence, ok, err := st.AssignRun(ctx, id, "mch_desk", time.Now().Add(time.Minute))
	if err != nil || !ok {
		t.Fatalf("assign = %v %v", ok, err)
	}
	if _, err := st.UpdateStatus(ctx, id, domain.RunLeased, domain.RunRunning, "", ""); err != nil {
		t.Fatal(err)
	}
	machineDo[map[string]string](t, http.MethodPost, ts.URL+"/api/v1/agentd/runs/"+id+"/finish", mtk, map[string]any{
		"status": "failed", "code": "E_AGENT_RPC", "message": "Gemini API key is missing", "fence": fence,
	})
	_, out := call(t, http.MethodGet, ts.URL+"/api/v1/sessions/"+sid+"/messages", "desk-token", nil)
	found := false
	for _, m := range out["messages"].([]any) {
		msg := m.(map[string]any)
		if msg["kind"] == "error" && msg["text"] == "E_AGENT_RPC: Gemini API key is missing" {
			found = true
		}
	}
	if !found {
		t.Fatalf("messages = %v", out["messages"])
	}
}

func TestStreamedNewlinesStayInTheTranscript(t *testing.T) {
	ts, st := newAssistantPlane(t)
	mtk := testMachineToken(t, st, "mch_desk")
	_, sess := call(t, http.MethodPost, ts.URL+"/api/v1/sessions", "desk-token", map[string]any{"workspaceId": "ws_default", "mode": "chat", "agentId": "claude"})
	sid := sess["id"].(string)
	_, run := call(t, http.MethodPost, ts.URL+"/api/v1/sessions/"+sid+"/runs", "desk-token", map[string]any{"prompt": "list"})
	id := run["id"].(string)
	if _, ok, err := st.AssignRun(t.Context(), id, "mch_desk", time.Now().Add(time.Minute)); err != nil || !ok {
		t.Fatalf("assign = %v %v", ok, err)
	}
	// A list streamed in pieces: the newline between items is a chunk of its own.
	for _, piece := range []string{"- a", "\n", "- b"} {
		machineDo[map[string]any](t, http.MethodPost, ts.URL+"/api/v1/agentd/runs/"+id+"/events", mtk, map[string]any{
			"type": "agent.message", "payload": map[string]any{"text": piece, "chunk": true},
		})
	}
	_, out := call(t, http.MethodGet, ts.URL+"/api/v1/sessions/"+sid+"/messages", "desk-token", nil)
	for _, m := range out["messages"].([]any) {
		if msg := m.(map[string]any); msg["kind"] == "message.chunk" {
			if msg["text"] != "- a\n- b" {
				t.Fatalf("reply = %q", msg["text"])
			}
			return
		}
	}
	t.Fatalf("messages = %v", out["messages"])
}
