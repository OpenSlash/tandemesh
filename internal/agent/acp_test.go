package agent

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/agent-bridge/acp"
	"github.com/OpenSlash/tandemesh/internal/domain"
)

// TestACPHelperProcess is not a real test: it acts as a minimal ACP server when
// re-executed by TestACPRunner with GO_WANT_ACP_HELPER=1.
func TestACPHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_ACP_HELPER") != "1" {
		return
	}
	enc := json.NewEncoder(os.Stdout)
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	notify := func(update map[string]any) {
		_ = enc.Encode(map[string]any{
			"jsonrpc": "2.0",
			"method":  "session/update",
			"params":  map[string]any{"sessionId": "sess_test", "update": update},
		})
	}

	mode, model := "auto", "small"
	var waiting any // the prompt that a message to the working agent ends
	steered := 0
	for sc.Scan() {
		var msg map[string]any
		if err := json.Unmarshal(sc.Bytes(), &msg); err != nil {
			continue
		}
		method, _ := msg["method"].(string)
		id := msg["id"]

		switch method {
		case "initialize":
			version := 1
			if os.Getenv("GO_WANT_ACP_V2") == "1" {
				version = 2
			}
			caps := map[string]any{}
			if os.Getenv("GO_WANT_ACP_LOAD") == "1" {
				caps["loadSession"] = true
			}
			result := map[string]any{"protocolVersion": version, "agentCapabilities": caps}
			if version == 2 {
				// v2 lists capabilities.session; session/resume comes with it.
				v2 := map[string]any{}
				if os.Getenv("GO_WANT_ACP_LOAD") == "1" {
					v2["session"] = map[string]any{}
				}
				result = map[string]any{"protocolVersion": version, "capabilities": v2}
			}
			_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
		case "session/new":
			if os.Getenv("GO_WANT_ACP_BROKEN") == "1" {
				_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{
					"code": -32603, "message": "Internal error",
					"data": map[string]any{"details": "failed to load configuration"},
				}})
				continue
			}
			result := map[string]any{"sessionId": "sess_test"}
			switch os.Getenv("GO_WANT_ACP_AUTO") {
			case "1": // Like Claude Code: a session starts in auto mode.
				result["modes"] = map[string]any{"currentModeId": mode, "availableModes": []any{
					map[string]any{"id": "default"}, map[string]any{"id": "auto"},
				}}
			case "config": // Some v2 adapters report the mode only as a config option.
				result["configOptions"] = []any{map[string]any{"id": "mode", "category": "mode", "currentValue": mode,
					"options": []any{map[string]any{"value": "default"}, map[string]any{"value": "auto"}}}}
			}
			for key, value := range offeredModels() {
				result[key] = value
			}
			_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
		case "session/set_model":
			params, _ := msg["params"].(map[string]any)
			model, _ = params["modelId"].(string)
			_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{}})
		case "session/set_mode":
			params, _ := msg["params"].(map[string]any)
			mode, _ = params["modeId"].(string)
			_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{}})
		case "session/set_config_option":
			params, _ := msg["params"].(map[string]any)
			// Like older Claude adapters: a select value must say type "id".
			if params["type"] != "id" {
				_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": -32602, "message": "Invalid params"}})
				continue
			}
			if params["configId"] == "model" {
				model, _ = params["value"].(string)
			} else {
				mode, _ = params["value"].(string)
			}
			_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{}})
		case "session/load", "session/resume":
			// Like codex-acp: v1 agents only know session/load, v2 only session/resume.
			if (method == "session/resume") != (os.Getenv("GO_WANT_ACP_V2") == "1") {
				_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{
					"code": -32601, "message": "Method not found",
				}})
				continue
			}
			// codex-acp reports the restored session idle before any prompt.
			notify(map[string]any{"sessionUpdate": "state_update", "state": "idle", "stopReason": "restored"})
			_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "result": offeredModels()})
		case "_session/steering":
			// The first message gets the answer of a turn that just started.
			if os.Getenv("GO_WANT_ACP_STEER") != "extension" {
				_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": -32601, "message": "Method not found"}})
				continue
			}
			if steered++; steered == 1 {
				_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{"outcome": "promptRequired"}})
				continue
			}
			_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{"outcome": "injected"}})
			notify(map[string]any{"sessionUpdate": "agent_message_chunk", "messageId": "msg_steered",
				"content": map[string]any{"type": "text", "text": "told=" + promptText(msg)}})
			_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": waiting, "result": map[string]any{"stopReason": "end_turn"}})
		case "session/prompt":
			switch steer := os.Getenv("GO_WANT_ACP_STEER"); {
			case steer == "":
			case waiting == nil:
				waiting = id
				if os.Getenv("GO_WANT_ACP_V2") == "1" {
					_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{"messageId": "msg_user_1"}})
					notify(map[string]any{"sessionUpdate": "state_update", "state": "running"})
				}
				if steer == "none" {
					go func() {
						time.Sleep(time.Second)
						_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": waiting, "result": map[string]any{"stopReason": "end_turn"}})
					}()
				}
				continue
			default:
				// It takes the message only after the turn, in another one.
				notify(map[string]any{"sessionUpdate": "state_update", "state": "idle", "stopReason": "end_turn"})
				_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{"messageId": "msg_user_2"}})
				notify(map[string]any{"sessionUpdate": "state_update", "state": "running"})
				time.Sleep(time.Second)
				notify(map[string]any{"sessionUpdate": "agent_message_chunk", "messageId": "msg_steered",
					"content": map[string]any{"type": "text", "text": "told=" + promptText(msg)}})
				notify(map[string]any{"sessionUpdate": "state_update", "state": "idle", "stopReason": "end_turn"})
				continue
			}
			if os.Getenv("GO_WANT_ACP_HANG") == "1" {
				// A model that never answers: no update, no reply.
				continue
			}
			if os.Getenv("GO_WANT_ACP_LOAD") != "" {
				params, _ := msg["params"].(map[string]any)
				blocks, _ := params["prompt"].([]any)
				text := ""
				if len(blocks) > 0 {
					block, _ := blocks[0].(map[string]any)
					text, _ = block["text"].(string)
				}
				notify(map[string]any{"sessionUpdate": "agent_message_chunk", "messageId": "msg_prompt",
					"content": map[string]any{"type": "text", "text": "prompt=" + text}})
			}
			if os.Getenv("GO_WANT_ACP_PID") != "" {
				notify(map[string]any{"sessionUpdate": "agent_message_chunk", "messageId": fmt.Sprint("msg_pid", id),
					"content": map[string]any{"type": "text", "text": fmt.Sprint("pid=", os.Getpid())}})
			}
			if os.Getenv("GO_WANT_ACP_MODELS") != "" {
				notify(map[string]any{"sessionUpdate": "agent_message_chunk", "messageId": "msg_model",
					"content": map[string]any{"type": "text", "text": "model=" + model}})
			}
			if os.Getenv("GO_WANT_ACP_AUTO") != "" {
				notify(map[string]any{"sessionUpdate": "agent_message_chunk", "messageId": "msg_mode",
					"content": map[string]any{"type": "text", "text": "mode=" + mode}})
			}
			notify(map[string]any{
				"sessionUpdate": "agent_message_chunk",
				"messageId":     "msg_agent",
				"content":       map[string]any{"type": "text", "text": "hello from helper"},
			})
			if said := os.Getenv("GO_WANT_ACP_LAST"); said != "" {
				notify(map[string]any{"sessionUpdate": "agent_message_chunk", "messageId": "msg_last",
					"content": map[string]any{"type": "text", "text": said}})
			}
			notify(map[string]any{
				"sessionUpdate": "tool_call",
				"toolCallId":    "tc_1",
				"toolName":      "bash",
			})
			stop := cmp.Or(os.Getenv("GO_WANT_ACP_STOP"), "end_turn")
			if os.Getenv("GO_WANT_ACP_V2") == "1" {
				notify(map[string]any{"sessionUpdate": "agent_message", "messageId": "msg_agent", "content": []any{map[string]any{"type": "text", "text": "hello from helper"}}})
				_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{
					"messageId": "msg_user_1",
				}})
				notify(map[string]any{"sessionUpdate": "state_update", "state": "idle", "stopReason": stop})
			} else {
				_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{
					"stopReason": stop,
					"usage":      map[string]any{"inputTokens": 1, "outputTokens": 2, "cachedReadTokens": 3, "cachedWriteTokens": 4},
				}})
			}
		}
	}
	os.Exit(0)
}

func TestACPRunner(t *testing.T) {
	var events []Event
	runner := NewACP(ACPConfig{
		Command: os.Args[0],
		Args:    []string{"-test.run=TestACPHelperProcess"},
		Env:     []string{"GO_WANT_ACP_HELPER=1"},
		Timeout: 10 * time.Second,
	})

	res, err := runner.Run(context.Background(), Spec{
		RunID:   "run_test",
		Prompt:  "say hello",
		Workdir: t.TempDir(),
	}, func(ev Event) { events = append(events, ev) })
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Status != "succeeded" {
		t.Fatalf("status = %q, message = %q", res.Status, res.Message)
	}
	if want := (Usage{InputTokens: 1, OutputTokens: 2, CacheReadTokens: 3, CacheWriteTokens: 4}); res.Usage == nil || *res.Usage != want {
		t.Fatalf("usage = %+v", res.Usage)
	}

	var sawMessage, sawTool bool
	for _, ev := range events {
		if ev.Type == "agent.message" && ev.Payload["text"] == "hello from helper" {
			sawMessage = true
		}
		if ev.Type == "tool.call" && ev.Payload["name"] == "bash" {
			sawTool = true
		}
	}
	if !sawMessage {
		t.Fatalf("missing agent message event: %+v", events)
	}
	if !sawTool {
		t.Fatalf("missing tool call event: %+v", events)
	}
}

func TestACPEndsAQuietTurn(t *testing.T) {
	runner := NewACP(ACPConfig{
		Command:     os.Args[0],
		Args:        []string{"-test.run=TestACPHelperProcess"},
		Env:         []string{"GO_WANT_ACP_HELPER=1", "GO_WANT_ACP_HANG=1"},
		Timeout:     time.Minute,
		IdleTimeout: 2 * time.Second,
	})
	start := time.Now()
	res, err := runner.Run(context.Background(), Spec{RunID: "run_quiet", Prompt: "hello", Workdir: t.TempDir()}, func(Event) {})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Code != CodeIdle || time.Since(start) > 30*time.Second {
		t.Fatalf("result = %+v after %s", res, time.Since(start))
	}
}

// Codex ends a turn this way when its model provider fails.
func TestACPFailsATurnThatEndsInError(t *testing.T) {
	for _, version := range []string{"1", "2"} {
		t.Run("v"+version, func(t *testing.T) {
			env := []string{"GO_WANT_ACP_HELPER=1", "GO_WANT_ACP_STOP=error"}
			if version == "2" {
				env = append(env, "GO_WANT_ACP_V2=1")
			}
			runner := NewACP(ACPConfig{
				Command: os.Args[0],
				Args:    []string{"-test.run=TestACPHelperProcess"},
				Env:     env,
				Timeout: 10 * time.Second,
			})
			said := false
			res, err := runner.Run(context.Background(), Spec{RunID: "run_error", Prompt: "hello", Workdir: t.TempDir()}, func(ev Event) {
				said = said || ev.Type == "agent.message.complete" && ev.Payload["text"] == "hello from helper"
			})
			if err != nil {
				t.Fatal(err)
			}
			if res.Status != "failed" || res.Code != "E_AGENT_ERROR" {
				t.Fatalf("result = %+v", res)
			}
			if !said {
				t.Fatal("what the agent said about the error is missing")
			}
		})
	}
}

// What the agent said earlier about its work is not its error.
func TestACPReadsTheErrorFromTheLastMessage(t *testing.T) {
	for last, want := range map[string]string{"429 Too Many Requests": domain.CodeModelRateLimit, "Authentication required": domain.CodeModelAuth} {
		runner := NewACP(ACPConfig{
			Command: os.Args[0],
			Args:    []string{"-test.run=TestACPHelperProcess"},
			Env:     []string{"GO_WANT_ACP_HELPER=1", "GO_WANT_ACP_STOP=error", "GO_WANT_ACP_LOAD=0", "GO_WANT_ACP_LAST=" + last},
			Timeout: 10 * time.Second,
		})
		// The helper repeats the prompt in a message of its own.
		res, err := runner.Run(context.Background(), Spec{RunID: "run_last", Prompt: "I added the usage limit check.", Workdir: t.TempDir()}, func(Event) {})
		if err != nil || res.Code != want {
			t.Errorf("%q: result = %+v, %v; want %s", last, res, err, want)
		}
	}
}

func TestTurnErrorCode(t *testing.T) {
	for said, want := range map[string]string{
		"exceeded retry limit, last status: 429 Too Many Requests":                                   domain.CodeModelRateLimit,
		`event: response.failed data: {"error":{"code":"server_error"}}`:                             domain.CodeModelUnavailable,
		"stream disconnected before completion: error sending request":                               domain.CodeModelUnavailable,
		`API Error: 529 {"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`: domain.CodeModelUnavailable,
		"":                          domain.CodeAgentError,
		"something nobody has seen": domain.CodeAgentError,
		`429 {"error":{"code":"insufficient_quota","message":"You exceeded your current quota"}}`: domain.CodeModelQuota,
		"Your input exceeds the context window of this model. Please adjust your input":           domain.CodeModelContext,
		"API Error: 400 prompt is too long: 214001 tokens > 200000 maximum":                       domain.CodeModelContext,
		"There's an issue with the selected model (x). It may not exist":                          domain.CodeModelNotFound,
		"404 model_not_found: the model does not exist or you do not have access to it":           domain.CodeModelNotFound,
		"turn failed: Authentication Fails, Your api key: ****abcd is invalid":                    domain.CodeModelAuth,
		"Gemini API key is missing or not configured.":                                            domain.CodeModelAuth,
		"unexpected status 402 Payment Required: Budget exceeded: 200.1 >= 200.0 dollars":         domain.CodeModelQuota,
		"Authentication required":            domain.CodeModelAuth,
		"unexpected status 401 Unauthorized": domain.CodeModelAuth,
		"I made it answer 401 Unauthorized." + strings.Repeat(" Then more work.", 100) + "x": domain.CodeAgentError,
	} {
		if got := turnErrorCode(said); got != want {
			t.Errorf("%.60q = %s, want %s", said, got, want)
		}
	}
}

func TestACPMissingCommand(t *testing.T) {
	runner := NewACP(ACPConfig{Command: "tandemesh-definitely-not-a-real-binary"})
	res, err := runner.Run(context.Background(), Spec{Prompt: "x"}, func(Event) {})
	if err != nil {
		t.Fatalf("run should return a result, got error: %v", err)
	}
	if res.Status != "failed" || res.Code != "E_AGENT_START" {
		t.Fatalf("result = %+v", res)
	}
}

func TestACPResolveConfinesPaths(t *testing.T) {
	a := NewACP(ACPConfig{})
	root := t.TempDir()
	if _, err := a.resolve(Spec{Workdir: root}, root+"/inside.txt"); err != nil {
		t.Fatalf("inside path rejected: %v", err)
	}
	if _, err := a.resolve(Spec{Workdir: root}, root+"/../escape.txt"); err == nil {
		t.Fatal("path traversal accepted")
	}
}

func TestACPResumesSession(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  []string
	}{
		{"v1 session/load", []string{"GO_WANT_ACP_HELPER=1"}},
		{"v2 session/resume", []string{"GO_WANT_ACP_HELPER=1", "GO_WANT_ACP_V2=1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var events []Event
			runner := NewACP(ACPConfig{
				Command:  os.Args[0],
				Args:     []string{"-test.run=TestACPHelperProcess"},
				Env:      tc.env,
				Protocol: "auto",
				Timeout:  10 * time.Second,
			})
			res, err := runner.Run(context.Background(), Spec{
				RunID:     "run_resume",
				SessionID: "sess_existing",
				Prompt:    "continue",
				Workdir:   t.TempDir(),
			}, func(ev Event) { events = append(events, ev) })
			if err != nil || res.Status != "succeeded" {
				t.Fatalf("run: %v status=%q", err, res.Status)
			}
			resumed := false
			for _, ev := range events {
				if ev.Type == "agent.session.started" && ev.Payload["resumed"] == true && ev.Payload["sessionId"] == "sess_existing" {
					resumed = true
				}
			}
			if !resumed {
				t.Fatalf("session was not resumed: %+v", events)
			}
			for _, ev := range events {
				if text, _ := ev.Payload["text"].(string); strings.Contains(text, "restored") {
					t.Fatalf("turn ended on the idle reported by resume: %+v", ev)
				}
			}
		})
	}
}

// An interrupted attempt continues only with an agent that declares
// loadSession; one that does not starts fresh with the full prompt.
func TestACPResumeNeedsLoadSession(t *testing.T) {
	for _, tc := range []struct {
		name, v2, load, want, prompt string
	}{
		{"declared", "", "1", "run.resumed", "prompt=continue where you left off"},
		{"not declared", "", "0", "run.resume_skipped", "prompt=fix the bug"},
		{"v2 session capabilities", "1", "1", "run.resumed", "prompt=continue where you left off"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var events []Event
			runner := NewACP(ACPConfig{
				Command: os.Args[0],
				Args:    []string{"-test.run=TestACPHelperProcess"},
				Env:     []string{"GO_WANT_ACP_HELPER=1", "GO_WANT_ACP_V2=" + tc.v2, "GO_WANT_ACP_LOAD=" + tc.load},
				Timeout: 10 * time.Second,
			})
			res, err := runner.Run(context.Background(), Spec{
				RunID: "run_resume", SessionID: "sess_existing", Resume: true,
				Prompt: "fix the bug", ResumePrompt: "continue where you left off", Workdir: t.TempDir(),
			}, func(ev Event) { events = append(events, ev) })
			if err != nil || res.Status != "succeeded" {
				t.Fatalf("run: %v status=%q", err, res.Status)
			}
			var types []string
			sawPrompt := false
			for _, ev := range events {
				types = append(types, ev.Type)
				if text, _ := ev.Payload["text"].(string); strings.Contains(text, tc.prompt) {
					sawPrompt = true
				}
			}
			if !slices.Contains(types, tc.want) || !sawPrompt {
				t.Fatalf("want %s and %q, got %v", tc.want, tc.prompt, events)
			}
		})
	}
}

func TestReasoningEnv(t *testing.T) {
	env := reasoningEnv("claude", "high")
	if !contains(env, "MAX_THINKING_TOKENS=8192") || !contains(env, "TANDEMESH_REASONING=high") {
		t.Fatalf("claude env = %v", env)
	}
	env = reasoningEnv("codex", "low")
	if !contains(env, "CODEX_REASONING_EFFORT=low") {
		t.Fatalf("codex env = %v", env)
	}
	if env := reasoningEnv("claude", ""); env != nil {
		t.Fatalf("empty env = %v", env)
	}
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func TestACPRunnerNegotiatesV2(t *testing.T) {
	var events []Event
	runner := NewACP(ACPConfig{
		Command:  os.Args[0],
		Args:     []string{"-test.run=TestACPHelperProcess"},
		Env:      []string{"GO_WANT_ACP_HELPER=1", "GO_WANT_ACP_V2=1"},
		Protocol: "auto",
		Timeout:  10 * time.Second,
	})
	res, err := runner.Run(context.Background(), Spec{RunID: "run_v2", Prompt: "hello", Workdir: t.TempDir()}, func(ev Event) { events = append(events, ev) })
	if err != nil || res.Status != "succeeded" {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

func TestACPv2DeduplicatesFullMessage(t *testing.T) {
	var events []Event
	runner := NewACP(ACPConfig{
		Command: os.Args[0], Args: []string{"-test.run=TestACPHelperProcess"},
		Env: []string{"GO_WANT_ACP_HELPER=1", "GO_WANT_ACP_V2=1"}, Protocol: "auto", Timeout: 10 * time.Second,
	})
	if _, err := runner.Run(context.Background(), Spec{RunID: "run_v2_dedupe", Prompt: "hello", Workdir: t.TempDir()}, func(ev Event) { events = append(events, ev) }); err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, ev := range events {
		if ev.Type == "agent.message" && ev.Payload["text"] == "hello from helper" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("duplicate agent text: %d", count)
	}
}

func TestACPLeavesAutoPermissionMode(t *testing.T) {
	for _, shape := range []string{"1", "config"} {
		t.Run(shape, func(t *testing.T) {
			var events []Event
			runner := NewACP(ACPConfig{
				Command: os.Args[0],
				Args:    []string{"-test.run=TestACPHelperProcess"},
				Env:     []string{"GO_WANT_ACP_HELPER=1", "GO_WANT_ACP_AUTO=" + shape},
				Timeout: 10 * time.Second,
			})
			res, err := runner.Run(context.Background(), Spec{RunID: "run_mode", Prompt: "hi", Workdir: t.TempDir()}, func(ev Event) { events = append(events, ev) })
			if err != nil || res.Status != "succeeded" {
				t.Fatalf("run = %+v, %v", res, err)
			}
			for _, ev := range events {
				if ev.Type == "agent.message" && ev.Payload["text"] == "mode=default" {
					return
				}
			}
			t.Fatalf("session stayed in auto mode: %+v", events)
		})
	}
}

// The runtime check reports whether an agent can resume a session: v1
// declares loadSession, v2 gets session/resume with capabilities.session.
func TestProbeReportsLoadSession(t *testing.T) {
	for _, v2 := range []string{"", "1"} {
		for _, load := range []string{"1", ""} {
			res, err := ProbeACP(context.Background(), ACPBackendSpec{
				Command: os.Args[0],
				Args:    []string{"-test.run=TestACPHelperProcess"},
				Env:     []string{"GO_WANT_ACP_HELPER=1", "GO_WANT_ACP_V2=" + v2, "GO_WANT_ACP_LOAD=" + load},
			}, 10*time.Second)
			if err != nil || res.LoadSession == nil || *res.LoadSession != (load == "1") {
				t.Fatalf("v2=%q load=%q: result %+v, %v", v2, load, res, err)
			}
		}
	}
}

// A chat's turns share one agent process; a run outside a chat does not
// leave its process behind.
func TestACPKeepsChatProcessWarm(t *testing.T) {
	t.Cleanup(CloseWarm)
	runner := NewACP(ACPConfig{
		Command: os.Args[0],
		Args:    []string{"-test.run=TestACPHelperProcess"},
		Env:     []string{"GO_WANT_ACP_HELPER=1", "GO_WANT_ACP_PID=1"},
		Timeout: 10 * time.Second,
	})
	dir := t.TempDir()
	turn := func(chat, session string) (pid string, sessionID string) {
		t.Helper()
		res, err := runner.Run(context.Background(), Spec{RunID: "run", ChatID: chat, SessionID: session, Prompt: "hi", Workdir: dir}, func(ev Event) {
			if text, _ := ev.Payload["text"].(string); strings.HasPrefix(text, "pid=") && ev.Type == "agent.message" {
				pid = text
			}
			if ev.Type == "agent.session.started" {
				sessionID, _ = ev.Payload["sessionId"].(string)
			}
		})
		if err != nil || res.Status != "succeeded" {
			t.Fatalf("run: %v %+v", err, res)
		}
		return pid, sessionID
	}
	first, session := turn("ses_chat", "")
	if second, _ := turn("ses_chat", session); second != first {
		t.Fatalf("second turn ran in %s, first in %s", second, first)
	}
	if other, _ := turn("", ""); other == first {
		t.Fatal("a run outside the chat reused its process")
	}
	warm.mu.Lock()
	kept := len(warm.conns)
	warm.mu.Unlock()
	if kept != 1 {
		t.Fatalf("kept %d processes, want 1", kept)
	}
}

func TestACPToolKeepsWhatItPrintedWhileRunning(t *testing.T) {
	cases := []struct {
		name, running, final, want string
	}{
		{"final output wins", "partial", "whole", "whole"},
		{"final without output", "partial", "", "partial"},
		{"terminal reference is not output", `[{"type":"terminal","terminalId":"1"}]`, "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var last Event
			state := &acpEventState{chunks: map[string]bool{}, tools: map[string]bool{}, outputs: map[string]string{}}
			emit := func(ev Event) { last = ev }
			handleUpdate(acp.Update{Type: acp.UpdateToolCall, ToolCallID: "c1", ToolName: "go test"}, emit, state)
			handleUpdate(acp.Update{Type: acp.UpdateToolCallUpdate, ToolCallID: "c1", Status: "in_progress", ToolOutput: c.running}, emit, state)
			handleUpdate(acp.Update{Type: acp.UpdateToolCallUpdate, ToolCallID: "c1", Status: "completed", ToolOutput: c.final}, emit, state)
			if last.Payload["output"] != c.want || last.Payload["status"] != "completed" {
				t.Fatalf("result = %+v, want output %q", last.Payload, c.want)
			}
		})
	}
}

func TestACPEditNamesTheFiles(t *testing.T) {
	dir := t.TempDir()
	path := func(p string) string {
		raw, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	inside, outside := path(filepath.Join(dir, "src", "a.js")), path(filepath.Join(filepath.Dir(dir), "b.js"))
	cases := []struct {
		name, content, want string
	}{
		{"changes with a patch", `[{"type":"diff","changes":[{"operation":"modify","path":` + inside + `},{"operation":"create","path":"new.js"}],"patch":{"format":"git_patch","text":"diff"}}]`,
			"src/a.js\nnew.js (create)"},
		{"old and new text", `[{"type":"diff","path":` + inside + `,"oldText":"a","newText":"b"},{"type":"diff","path":` + inside + `,"oldText":"c","newText":"d"}]`, "src/a.js"},
		{"outside the workspace", `[{"type":"diff","path":` + outside + `,"newText":"b"}]`, filepath.Join(filepath.Dir(dir), "b.js")},
		{"text beside the diff", `[{"type":"content","content":{"type":"text","text":"Updated"}},{"type":"diff","path":"a.js"}]`, "Updated"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			update, ok := acp.DecodeUpdate(json.RawMessage(`{"update":{"sessionUpdate":"tool_call_update","toolCallId":"c1","status":"completed","content":` + c.content + `}}`))
			if !ok {
				t.Fatal("update not read")
			}
			var last Event
			state := &acpEventState{chunks: map[string]bool{}, tools: map[string]bool{}, outputs: map[string]string{}, workdir: dir}
			handleUpdate(update, func(ev Event) { last = ev }, state)
			if last.Payload["output"] != c.want {
				t.Fatalf("output = %q, want %q", last.Payload["output"], c.want)
			}
		})
	}
}

func TestACPPlanSteps(t *testing.T) {
	cases := []struct {
		name, raw string
		want      []map[string]any
	}{
		{"v1", `{"entries":[{"content":"Read","status":"completed"},{"content":" "},{"content":"Fix","status":"in_progress"}]}`,
			[]map[string]any{{"text": "Read", "status": "completed"}, {"text": "Fix", "status": "in_progress"}}},
		{"nested", `{"plan":{"entries":[{"content":"Read","status":"pending"}]}}`, []map[string]any{{"text": "Read", "status": "pending"}}},
		{"empty", `{"entries":[]}`, []map[string]any{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := planSteps(json.RawMessage(c.raw)); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("steps = %v, want %v", got, c.want)
			}
		})
	}
}
