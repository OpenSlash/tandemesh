package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// scriptedClaude answers like the Messages API: first with a command to run,
// then, once it sees the command's result, with a closing message.
func scriptedClaude(t *testing.T, command string) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("X-Api-Key") != "test-key" || r.Header.Get("Authorization") != "" {
			t.Error("the relay did not sign in")
		}
		var req struct {
			Model    string `json:"model"`
			Stream   bool   `json:"stream"`
			Messages []struct {
				Content json.RawMessage `json:"content"`
			} `json:"messages"`
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("request: %v", err)
		}
		answered, shell := false, false
		for _, message := range req.Messages {
			var blocks []struct {
				Type    string          `json:"type"`
				Content json.RawMessage `json:"content"`
			}
			_ = json.Unmarshal(message.Content, &blocks) // a plain string has none
			for _, block := range blocks {
				if block.Type == "tool_result" {
					answered = true
					t.Logf("command result: %s", block.Content)
				}
			}
		}
		for _, tool := range req.Tools {
			shell = shell || tool.Name == "Bash"
		}
		if !answered && len(req.Tools) > 0 && !shell {
			t.Errorf("no tool runs commands: %v", req.Tools)
		}
		block := map[string]any{"type": "text", "text": "all done"}
		empty, delta, reason := map[string]any{"type": "text", "text": ""}, map[string]any{"type": "text_delta", "text": "all done"}, "end_turn"
		// Claude Code also asks on the side, offering no tools.
		if shell && !answered {
			input := map[string]any{"command": command, "description": "Work"}
			text, _ := json.Marshal(input)
			block = map[string]any{"type": "tool_use", "id": "toolu_1", "name": "Bash", "input": input}
			empty = map[string]any{"type": "tool_use", "id": "toolu_1", "name": "Bash", "input": map[string]any{}}
			delta, reason = map[string]any{"type": "input_json_delta", "partial_json": string(text)}, "tool_use"
		}
		message := map[string]any{"id": "msg_1", "type": "message", "role": "assistant", "model": req.Model, "content": []any{block},
			"stop_reason": reason, "stop_sequence": nil, "usage": map[string]any{"input_tokens": 1, "output_tokens": 1}}
		if !req.Stream {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(message)
			return
		}
		message["content"], message["stop_reason"] = []any{}, nil
		w.Header().Set("Content-Type", "text/event-stream")
		for _, event := range []map[string]any{
			{"type": "message_start", "message": message},
			{"type": "content_block_start", "index": 0, "content_block": empty},
			{"type": "content_block_delta", "index": 0, "delta": delta},
			{"type": "content_block_stop", "index": 0},
			{"type": "message_delta", "delta": map[string]any{"stop_reason": reason, "stop_sequence": nil}, "usage": map[string]any{"output_tokens": 1}},
			{"type": "message_stop"},
		} {
			line, _ := json.Marshal(event)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event["type"], line)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// The real Claude Code works inside the real sandbox, with a model that costs
// nothing and is on this computer.
func TestIsolatedClaudeWorks(t *testing.T) {
	adapter := os.Getenv("TANDEMESH_TEST_CLAUDE")
	if adapter == "" {
		t.Skip("set TANDEMESH_TEST_CLAUDE to the claude-agent-acp command")
	}
	// Claude Code runs commands in Git's shell on Windows.
	srv := scriptedClaude(t, posixWork(filepath.ToSlash(secretOutside(t))))
	dir := t.TempDir()
	settings, _ := json.Marshal(map[string]any{"env": map[string]string{"ANTHROPIC_BASE_URL": srv.URL, "ANTHROPIC_API_KEY": "test-key"}})
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), settings, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "")
	worksIsolated(t, "claude", adapter)
}
