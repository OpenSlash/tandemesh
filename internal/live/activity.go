package live

import (
	"encoding/json"
	"regexp"
	"strings"
	"sync"

	"github.com/OpenSlash/agent-bridge/protocol"
	remote "github.com/OpenSlash/agent-bridge/runtime"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/oklog/ulid/v2"
)

// Older bridge releases expose native tool blocks but flatten ACP titles and
// plans. Never attempt to reverse that translation from human-readable text.
type activitySource interface {
	SetActivityHandler(func(string, json.RawMessage) bool)
}

func (b *Bridge) observeActivity(session remote.Session) {
	if source, ok := session.(activitySource); ok {
		source.SetActivityHandler(b.activityUpdate)
	}
}

type activityTracker struct {
	mu    sync.Mutex
	calls map[string]domain.DirectActivity
	plan  domain.DirectActivity
}

func (b *Bridge) activityUpdate(method string, raw json.RawMessage) bool {
	t := &b.activity
	t.mu.Lock()
	defer t.mu.Unlock()
	var a domain.DirectActivity
	switch method {
	case "tool_call", "tool_call_update":
		var u struct {
			ID                            string `json:"toolCallId"`
			Title, ToolName, Kind, Status string
		}
		if json.Unmarshal(raw, &u) != nil {
			return false
		}
		title := u.ToolName
		if title == "" {
			title = u.Kind
		}
		if title == "" {
			title = u.Title
		}
		a = t.tool("acp", u.ID, title, u.Status, nil)
	case "item/started", "item/completed":
		var params struct {
			Item struct {
				ID, Type, Tool, Status, Command string
				ExitCode                        *int
			}
		}
		if json.Unmarshal(raw, &params) != nil {
			return false
		}
		i := params.Item
		var title string
		switch i.Type {
		case "commandExecution":
			title = "Bash"
		case "fileChange":
			title = "Edit"
		case "mcpToolCall", "dynamicToolCall", "collabAgentToolCall":
			title = i.Tool
			if title == "" {
				title = i.Type
			}
		default:
			return false
		}
		status := i.Status
		if method == "item/started" {
			status = "started"
			i.ExitCode = nil
		} else if status == "" {
			status = "returned"
		}
		if i.ExitCode != nil && *i.ExitCode != 0 {
			status = "failed"
		}
		if i.Type == "commandExecution" {
			runner := testRunner(i.Command)
			if prior := t.calls[i.ID]; runner == "" && prior.Kind == "test" && i.Command == "" {
				runner = prior.Title
			}
			if runner != "" {
				title = runner
				if status == "completed" && i.ExitCode == nil {
					status = "returned"
				}
			}
		}
		a = t.tool("codex", i.ID, title, status, i.ExitCode)
		if i.Type == "commandExecution" && a.ID != "" && title != "Bash" {
			a.Kind = "test"
			t.calls[i.ID] = a
		}
	case "plan", "turn/plan/updated":
		var p struct {
			Entries []struct{ Content, Status string }
			Plan    []struct{ Step, Status string }
		}
		if json.Unmarshal(raw, &p) != nil {
			return false
		}
		a = t.plan
		if a.ID == "" {
			a.ID = ulid.Make().String()
		}
		a.Kind = "plan"
		a.Revision++
		a.Steps = nil
		if method == "plan" {
			if p.Entries == nil || len(p.Entries) > 64 {
				return false
			}
			a.Source = "acp"
			for _, e := range p.Entries {
				a.Steps = append(a.Steps, domain.ActivityStep{Text: e.Content, Status: stepStatus(e.Status)})
			}
		} else {
			if p.Plan == nil || len(p.Plan) > 64 {
				return false
			}
			a.Source = "codex"
			for _, e := range p.Plan {
				a.Steps = append(a.Steps, domain.ActivityStep{Text: e.Step, Status: stepStatus(e.Status)})
			}
		}
		if !a.Valid() {
			return false
		}
		t.plan = a
	default:
		return false
	}
	return b.emitActivity(a)
}

func stepStatus(s string) string {
	switch s {
	case "inProgress", "in_progress", "started":
		return "started"
	case "pending", "completed", "failed", "returned":
		return s
	default:
		return "unknown"
	}
}

// Match only a single, simple invocation from the structured command field.
// No shell parsing, chained commands, result text or test counts.
var testInvocation = regexp.MustCompile(`^(go test|npm test|pnpm test|cargo test|pytest)( [a-zA-Z0-9_./=,:+-]+)*$`)

func testRunner(command string) string {
	if m := testInvocation.FindStringSubmatch(command); m != nil {
		return m[1]
	}
	return ""
}

func (t *activityTracker) tool(source, id, title, status string, code *int) domain.DirectActivity {
	if id == "" || len(id) > 512 {
		return domain.DirectActivity{}
	}
	if t.calls == nil {
		t.calls = make(map[string]domain.DirectActivity)
	}
	a, found := t.calls[id]
	if !found {
		if len(t.calls) >= 512 {
			return domain.DirectActivity{}
		}
		a = domain.DirectActivity{ID: ulid.Make().String(), Source: source, Kind: "tool"}
	} else if source != a.Source || a.Status == "completed" || a.Status == "failed" || a.Status == "returned" {
		return domain.DirectActivity{}
	}
	if title != "" {
		a.Title = title
	}
	if status != "" || !found {
		a.Status = stepStatus(status)
	}
	a.ExitCode = code
	a.Revision++
	if !a.Valid() {
		return domain.DirectActivity{}
	}
	t.calls[id] = a
	return a
}

func (b *Bridge) emitActivity(a domain.DirectActivity) bool {
	if !a.Valid() {
		return false
	}
	if err := b.relay(protocol.Message{Type: "activity", Payload: a}); err != nil {
		b.log.Warn("relay activity", "error", err)
		return false
	}
	return true
}

// The legacy native adapter emits tool_use starts and tool_result blocks. A
// result with no explicit is_error flag says nothing about success.
func (b *Bridge) nativeActivity(msg protocol.Message) {
	t := &b.activity
	if msg.Type == "turn-start" || msg.Type == "turn-end" {
		t.mu.Lock()
		t.plan = domain.DirectActivity{}
		t.calls = nil
		t.mu.Unlock()
		return
	}
	if msg.Type != "text" || strings.EqualFold(b.cfg.Transport, "acp") || strings.EqualFold(b.cfg.Transport, "pty") {
		return
	}
	p, ok := msg.Payload.(protocol.TextPayload)
	if !ok {
		return
	}
	type block struct {
		Type, ID, Name string
		ToolID         string `json:"tool_use_id"`
		IsError        *bool  `json:"is_error"`
	}
	var event struct {
		Type    string
		Block   block `json:"content_block"`
		Message struct{ Content []block }
	}
	if json.Unmarshal([]byte(p.Data), &event) != nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	blocks := event.Message.Content
	if event.Type == "content_block_start" {
		blocks = []block{event.Block}
	} else if event.Type != "assistant" && event.Type != "user" {
		return
	}
	for _, v := range blocks {
		if v.Type == "tool_use" && event.Type != "user" {
			if _, seen := t.calls[v.ID]; !seen {
				b.emitActivity(t.tool("native", v.ID, v.Name, "started", nil))
			}
		} else if v.Type == "tool_result" && event.Type == "user" {
			status := "returned"
			if v.IsError != nil {
				if *v.IsError {
					status = "failed"
				} else {
					status = "completed"
				}
			}
			b.emitActivity(t.tool("native", v.ToolID, "", status, nil))
		}
	}
}
