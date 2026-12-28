// Package scriptmodel is a model for tests: a server on this computer that
// answers in the model APIs agents speak. It has a real agent run one command
// and then say it is done, which costs nothing and is the same every time.
package scriptmodel

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
)

const (
	// Key is the only one the server takes.
	Key = "test-key"
	// Reply is the model's closing message.
	Reply = "all done"
	// Name is what the server calls its model where an agent asks.
	Name = "test-model"
)

// Server is the scripted model.
type Server struct {
	*httptest.Server
	t       *testing.T
	command string

	mu   sync.Mutex
	last string
}

// New starts a model that has the agent run command.
func New(t *testing.T, command string) *Server {
	s := &Server{t: t, command: command}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	return s
}

// LastRequest is the body of the last request that offered tools: a turn of
// the agent's, not a question on the side.
func (s *Server) LastRequest() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	answer := map[string]func(http.ResponseWriter, request, turn){
		"/responses": responses, "/messages": messages, "/chat/completions": completions,
	}
	path := r.URL.Path
	i := strings.LastIndex(path, "/v1")
	if i >= 0 && answer[path[i+3:]] != nil {
		path = path[i+3:]
	}
	reply := answer[path]
	if strings.HasSuffix(path, ":streamGenerateContent") || strings.HasSuffix(path, ":generateContent") {
		reply = gemini
	}
	if reply == nil || r.Method != http.MethodPost {
		s.models(w, r)
		return
	}
	if !signedIn(r) {
		s.t.Errorf("%s: the agent did not sign in as it should", r.URL.Path)
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		s.t.Logf("%s: the agent left mid-request: %v", r.URL.Path, err)
		return
	}
	var req request
	if err := json.Unmarshal(raw, &req); err != nil {
		s.t.Errorf("%s: %v", r.URL.Path, err)
	}
	req.Stream = req.Stream || strings.HasSuffix(path, ":streamGenerateContent")
	tools := req.tools()
	if len(tools) > 0 {
		s.mu.Lock()
		s.last = string(raw)
		s.mu.Unlock()
	}
	t := turn{say: Reply}
	switch {
	case strings.Contains(string(raw), approve):
		// Where Codex has no sandbox, as on Windows, it has the model review
		// each command and tells it to answer like this.
		t.say = `{"outcome":"allow"}`
	case !req.answered():
		t = work(tools, s.command)
		t.say = Reply
		// Agents also ask on the side, offering no tools.
		if t.tool == "" && len(tools) > 0 {
			var names []string
			for _, tool := range tools {
				names = append(names, tool.Name)
			}
			s.t.Logf("no tool runs commands: %v", names)
		}
	}
	s.t.Logf("%s: %d tools, called %q", r.URL.Path, len(tools), t.tool)
	reply(w, req, t)
}

// signedIn accepts the key where each API has it, and no other one besides.
func signedIn(r *http.Request) bool {
	var keys []string
	for _, key := range []string{strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), r.Header.Get("X-Api-Key"), r.Header.Get("X-Goog-Api-Key"), r.URL.Query().Get("key")} {
		if key != "" {
			keys = append(keys, key)
		}
	}
	return slices.Equal(slices.Compact(keys), []string{Key})
}

// models answers the questions an agent asks before its first turn.
func (s *Server) models(w http.ResponseWriter, r *http.Request) {
	s.t.Logf("%s %s", r.Method, r.URL.Path)
	if !strings.HasSuffix(r.URL.Path, "/models") {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, map[string]any{"object": "list", "data": []any{map[string]any{"id": Name, "object": "model", "context_length": 200000}}})
}

// approve is Codex's example of a passed review, as it stands in a request.
const approve = `{\"outcome\":\"allow\"}`

// goAhead is how agentd tells Codex that a command it asked about may run now.
const goAhead = "The user approved this."

// turn is what the model does: call a tool, or, with none, say something.
type turn struct {
	say  string
	tool string
	args map[string]any
}

func (t turn) arguments() string {
	text, _ := json.Marshal(t.args)
	return string(text)
}

type schema struct {
	Type       any               `json:"type"`
	Properties map[string]schema `json:"properties"`
	Required   []string          `json:"required"`
}

func (s schema) is(kind string) bool {
	if text, ok := s.Type.(string); ok {
		return strings.EqualFold(text, kind)
	}
	kinds, _ := s.Type.([]any)
	return slices.Contains(kinds, any(kind))
}

type tool struct {
	Name       string `json:"name"`
	Parameters schema `json:"parameters"`
	// Anthropic and newer Gemini clients name the parameters differently.
	InputSchema schema `json:"input_schema"`
	JSONSchema  schema `json:"parametersJsonSchema"`
	Function    *tool  `json:"function"`
	Declared    []tool `json:"functionDeclarations"`
}

func (t tool) schema() schema {
	for _, s := range []schema{t.InputSchema, t.JSONSchema} {
		if len(s.Properties) > 0 {
			return s
		}
	}
	return t.Parameters
}

// work picks the tool that runs commands and fills in what it asks for.
func work(tools []tool, command string) turn {
	for _, name := range []string{"exec_command", "shell_command", "run_shell_command", "execute_command", "run_commands", "bash", "shell", "execute", "terminal", "run_terminal_command", "developer__shell"} {
		for _, offered := range tools {
			if !strings.EqualFold(offered.Name, name) {
				continue
			}
			s, args := offered.schema(), map[string]any{}
			for _, key := range s.Required {
				switch p := s.Properties[key]; {
				case p.is("boolean"):
					args[key] = false
				case p.is("integer"), p.is("number"):
					args[key] = 30000
				case p.is("array"):
					args[key] = []string{}
				default:
					args[key] = "Work"
				}
			}
			for _, key := range []string{"command", "cmd", "commands"} {
				p, ok := s.Properties[key]
				switch {
				case !ok:
				case p.is("array") && key == "commands":
					args[key] = []string{command}
				case p.is("array"):
					args[key] = []string{"/bin/sh", "-c", command}
				default:
					args[key] = command
				}
			}
			return turn{tool: offered.Name, args: args}
		}
	}
	return turn{}
}

type request struct {
	Model    string          `json:"model"`
	Stream   bool            `json:"stream"`
	Tools    []tool          `json:"tools"`
	Input    json.RawMessage `json:"input"`
	Messages []struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	} `json:"messages"`
	Contents []struct {
		Parts []struct {
			FunctionResponse json.RawMessage `json:"functionResponse"`
		} `json:"parts"`
	} `json:"contents"`
}

func (r request) tools() []tool {
	var out []tool
	for _, t := range r.Tools {
		switch {
		case t.Function != nil:
			out = append(out, *t.Function)
		case t.Declared != nil:
			out = append(out, t.Declared...)
		default:
			out = append(out, t)
		}
	}
	return out
}

// answered is whether the agent has sent the command's result.
func (r request) answered() bool {
	kinds := func(raw json.RawMessage) (out []string) {
		var items []struct {
			Type string `json:"type"`
		}
		_ = json.Unmarshal(raw, &items) // a plain string has none
		for _, item := range items {
			out = append(out, item.Type)
		}
		return out
	}
	var items []json.RawMessage
	_ = json.Unmarshal(r.Input, &items) // a plain string has none
	answered := false
	for _, item := range items {
		switch text := string(item); {
		case strings.Contains(text, `"function_call_output"`):
			answered = true
		case strings.Contains(text, goAhead):
			answered = false
		}
	}
	if answered {
		return true
	}
	for _, m := range r.Messages {
		if m.Role == "tool" || slices.Contains(kinds(m.Content), "tool_result") {
			return true
		}
	}
	for _, c := range r.Contents {
		for _, p := range c.Parts {
			if p.FunctionResponse != nil {
				return true
			}
		}
	}
	return false
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// stream writes server-sent events, naming those that have a type.
func stream(w http.ResponseWriter, events ...map[string]any) {
	w.Header().Set("Content-Type", "text/event-stream")
	for _, event := range events {
		line, _ := json.Marshal(event)
		if kind, ok := event["type"]; ok {
			fmt.Fprintf(w, "event: %s\n", kind)
		}
		fmt.Fprintf(w, "data: %s\n\n", line)
	}
}

// responses is OpenAI's Responses API.
func responses(w http.ResponseWriter, req request, t turn) {
	item := map[string]any{"type": "message", "id": "msg_1", "role": "assistant", "status": "completed",
		"content": []any{map[string]any{"type": "output_text", "text": t.say, "annotations": []any{}}}}
	if t.tool != "" {
		item = map[string]any{"type": "function_call", "id": "fc_1", "call_id": "call_1", "name": t.tool, "arguments": t.arguments(), "status": "completed"}
	}
	done := map[string]any{"id": "resp_1", "object": "response", "status": "completed", "model": req.Model, "output": []any{item},
		"usage": map[string]any{"input_tokens": 1, "output_tokens": 1, "total_tokens": 2}}
	if !req.Stream {
		writeJSON(w, done)
		return
	}
	stream(w,
		map[string]any{"type": "response.created", "response": map[string]any{"id": "resp_1", "object": "response", "status": "in_progress", "output": []any{}}},
		map[string]any{"type": "response.output_item.added", "output_index": 0, "item": item},
		map[string]any{"type": "response.output_item.done", "output_index": 0, "item": item},
		map[string]any{"type": "response.completed", "response": done})
}

// messages is Anthropic's Messages API.
func messages(w http.ResponseWriter, req request, t turn) {
	block := map[string]any{"type": "text", "text": t.say}
	empty, delta, reason := map[string]any{"type": "text", "text": ""}, map[string]any{"type": "text_delta", "text": t.say}, "end_turn"
	if t.tool != "" {
		block = map[string]any{"type": "tool_use", "id": "toolu_1", "name": t.tool, "input": t.args}
		empty = map[string]any{"type": "tool_use", "id": "toolu_1", "name": t.tool, "input": map[string]any{}}
		delta, reason = map[string]any{"type": "input_json_delta", "partial_json": t.arguments()}, "tool_use"
	}
	message := map[string]any{"id": "msg_1", "type": "message", "role": "assistant", "model": req.Model, "content": []any{block},
		"stop_reason": reason, "stop_sequence": nil, "usage": map[string]any{"input_tokens": 1, "output_tokens": 1}}
	if !req.Stream {
		writeJSON(w, message)
		return
	}
	message["content"], message["stop_reason"] = []any{}, nil
	stream(w,
		map[string]any{"type": "message_start", "message": message},
		map[string]any{"type": "content_block_start", "index": 0, "content_block": empty},
		map[string]any{"type": "content_block_delta", "index": 0, "delta": delta},
		map[string]any{"type": "content_block_stop", "index": 0},
		map[string]any{"type": "message_delta", "delta": map[string]any{"stop_reason": reason, "stop_sequence": nil}, "usage": map[string]any{"output_tokens": 1}},
		map[string]any{"type": "message_stop"})
}

// completions is the Chat Completions API many providers copy.
func completions(w http.ResponseWriter, req request, t turn) {
	message, reason := map[string]any{"role": "assistant", "content": t.say}, "stop"
	if t.tool != "" {
		message = map[string]any{"role": "assistant", "content": nil, "tool_calls": []any{map[string]any{
			"index": 0, "id": "call_1", "type": "function", "function": map[string]any{"name": t.tool, "arguments": t.arguments()}}}}
		reason = "tool_calls"
	}
	usage := map[string]any{"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2}
	body := func(kind, field string, value map[string]any, reason any) map[string]any {
		return map[string]any{"id": "chat_1", "object": kind, "created": 1, "model": req.Model,
			"choices": []any{map[string]any{"index": 0, field: value, "finish_reason": reason}}}
	}
	if !req.Stream {
		out := body("chat.completion", "message", message, reason)
		out["usage"] = usage
		writeJSON(w, out)
		return
	}
	end := body("chat.completion.chunk", "delta", map[string]any{}, reason)
	end["usage"] = usage
	stream(w, body("chat.completion.chunk", "delta", message, nil), end)
	fmt.Fprint(w, "data: [DONE]\n\n")
}

// gemini is Google's generateContent.
func gemini(w http.ResponseWriter, req request, t turn) {
	part := map[string]any{"text": t.say}
	if t.tool != "" {
		part = map[string]any{"functionCall": map[string]any{"id": "call_1", "name": t.tool, "args": t.args}}
	}
	out := map[string]any{"candidates": []any{map[string]any{"index": 0, "finishReason": "STOP", "content": map[string]any{"role": "model", "parts": []any{part}}}},
		"usageMetadata": map[string]any{"promptTokenCount": 1, "candidatesTokenCount": 1, "totalTokenCount": 2}, "modelVersion": req.Model}
	if req.Stream {
		stream(w, out)
		return
	}
	writeJSON(w, out)
}
