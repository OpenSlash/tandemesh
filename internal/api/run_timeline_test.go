package api

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func timelineOf(t *testing.T, events ...domain.Event) []timelineRow {
	t.Helper()
	for i := range events {
		events[i].Seq = i + 1
		events[i].TS = time.UnixMilli(int64(i + 1))
	}
	return timelineRows(events)
}

func ev(typ string, payload map[string]any) domain.Event {
	return domain.Event{Type: typ, Payload: payload}
}

// describe writes each row on one line, for comparing.
func describe(rows []timelineRow) []string {
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		line := row.Kind
		switch row.Kind {
		case "say":
			line += ": " + row.Text
		case "told":
			line += ": " + row.Text + " (" + row.State + ")"
		case "steps":
			parts := make([]string, 0, len(row.Steps))
			for _, st := range row.Steps {
				part := st.Kind + " " + st.Text
				if st.Status != "" {
					part += " [" + st.Status + "]"
				}
				if st.Output != "" {
					part += " => " + st.Output
				}
				parts = append(parts, part)
			}
			line += ": " + strings.Join(parts, "; ")
		case "plan":
			parts := make([]string, 0, len(row.Plan))
			for _, st := range row.Plan {
				parts = append(parts, st.Status+" "+st.Text)
			}
			line += ": " + strings.Join(parts, "; ")
		case "event":
			line += ": " + row.Event.Type
			if row.Event.Bad {
				line += " (bad)"
			}
		}
		out = append(out, line)
	}
	return out
}

func TestTimelineJoinsStreamedReplyAndSkipsItsWholeCopy(t *testing.T) {
	rows := timelineOf(t,
		ev("agent.message", map[string]any{"text": "I'll", "chunk": true, "messageId": "m1"}),
		ev("agent.message", map[string]any{"text": " look", "chunk": true, "messageId": "m1"}),
		ev("tool.call", map[string]any{"name": "bash", "args": "ls", "toolCallId": "t1"}),
		ev("agent.message", map[string]any{"text": "Done", "chunk": true, "messageId": "m2"}),
		ev("agent.message.complete", map[string]any{"text": "I'll lookDone", "role": "assistant"}),
		ev("agent.message", map[string]any{"text": "prompt finished: end_turn"}),
	)
	want := []string{"say: I'll look", "steps: tool bash ls", "say: Done"}
	if got := describe(rows); !slices.Equal(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
}

func TestTimelineKeepsWholeReplyWhenNothingStreamed(t *testing.T) {
	rows := timelineOf(t, ev("agent.message.complete", map[string]any{"text": "All done", "role": "assistant"}))
	if got := describe(rows); !slices.Equal(got, []string{"say: All done"}) {
		t.Errorf("rows = %q", got)
	}
}

func TestTimelineGroupsToolsAndThoughtsWithTheirResults(t *testing.T) {
	rows := timelineOf(t,
		ev("agent.message", map[string]any{"text": "thinking", "role": "thought", "chunk": true}),
		ev("tool.call", map[string]any{"name": "read", "args": "a.go", "toolCallId": "t1"}),
		ev("tool.result", map[string]any{"toolCallId": "t1", "status": "in_progress"}),
		ev("tool.call", map[string]any{"name": "bash", "args": "go test", "toolCallId": "t2"}),
		ev("tool.result", map[string]any{"toolCallId": "t1", "status": "completed", "output": "package a"}),
		ev("tool.result", map[string]any{"toolCallId": "t2", "status": "failed", "output": `[{"type":"terminal","terminalId":"1"}]`}),
		ev("tool.result", map[string]any{"toolCallId": "unknown", "status": "completed"}),
	)
	want := []string{"steps: thought thinking; tool read a.go [completed] => package a; tool bash go test [failed]"}
	if got := describe(rows); !slices.Equal(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
}

func TestTimelineKeepsOnePlanUpdatedInPlace(t *testing.T) {
	rows := timelineOf(t,
		ev("agent.plan", map[string]any{"steps": []any{map[string]any{"text": "read", "status": "pending"}}}),
		ev("agent.message", map[string]any{"text": "ok"}),
		ev("agent.plan", map[string]any{"steps": []any{
			map[string]any{"text": "read", "status": "completed"},
			map[string]any{"text": "fix", "status": "in_progress"},
			map[string]any{"text": " ", "status": "pending"},
		}}),
	)
	want := []string{"plan: completed read; started fix", "say: ok"}
	if got := describe(rows); !slices.Equal(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
}

func TestTimelineToldMessageState(t *testing.T) {
	cases := []struct {
		name  string
		after []domain.Event
		want  string
	}{
		{"waiting", nil, "pending"},
		{"delivered", []domain.Event{ev(domain.EventRunMessageDelivered, map[string]any{"id": "msg1"})}, "delivered"},
		{"missed with a reason", []domain.Event{ev(domain.EventRunMessageMissed, map[string]any{"id": "msg1", "reason": "finished"})}, "missed.finished"},
		{"missed without a reason", []domain.Event{ev(domain.EventRunMessageMissed, map[string]any{"id": "msg1"})}, "missed.late"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			events := append([]domain.Event{ev(domain.EventRunMessage, map[string]any{"id": "msg1", "text": "use main"})}, c.after...)
			rows := timelineOf(t, events...)
			if got := describe(rows); !slices.Equal(got, []string{"told: use main (" + c.want + ")"}) {
				t.Errorf("rows = %q", got)
			}
		})
	}
}

func TestTimelineNotesRunEventsAndMarksFailures(t *testing.T) {
	rows := timelineOf(t,
		ev(domain.EventRunLeased, map[string]any{"machine": "mach_1"}),
		ev("workspace.diff", map[string]any{"diff": "big"}),
		ev("run.error", map[string]any{"code": "E_WORKSPACE"}),
		ev(domain.EventRunOutcome, map[string]any{"outcome": "skipped", "reason": "a repeated event"}),
		ev(domain.EventRunFinished, map[string]any{"status": "failed"}),
	)
	want := []string{"event: run.leased", "event: run.error (bad)", "event: run.outcome", "event: run.finished"}
	if got := describe(rows); !slices.Equal(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
	if rows[0].Event.Payload["machine"] != "mach_1" {
		t.Errorf("payload = %v", rows[0].Event.Payload)
	}
}

func TestRunTimelineEndpoint(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	agent := postJSON[domain.Agent](t, ts.URL+"/api/v1/agents", map[string]any{
		"workspaceId": "ws_default", "name": "fixer", "backend": "codex",
	})
	sess := postJSON[domain.AgentSession](t, ts.URL+"/api/v1/sessions", map[string]any{
		"workspaceId": "ws_default", "title": "chat", "agentId": agent.ID,
	})
	run := postJSON[domain.Run](t, ts.URL+"/api/v1/sessions/"+sess.ID+"/runs", map[string]any{"prompt": "fix it"})
	for _, text := range []string{"first", "second", "third"} {
		if _, err := st.AppendEvent(t.Context(), run.ID, "agent.message", map[string]any{"text": text}); err != nil {
			t.Fatal(err)
		}
		if _, err := st.AppendEvent(t.Context(), run.ID, "workspace.diff", map[string]any{"diff": "x"}); err != nil {
			t.Fatal(err)
		}
	}
	type answer struct {
		Rows    []json.RawMessage `json:"rows"`
		HasMore bool              `json:"hasMore"`
		Result  string            `json:"result"`
	}
	all := getJSON[answer](t, ts.URL+"/api/v1/runs/"+run.ID+"/timeline")
	if all.HasMore || all.Result != "third" {
		t.Errorf("all = %+v", all)
	}
	last := getJSON[answer](t, ts.URL+"/api/v1/runs/"+run.ID+"/timeline?limit=1")
	if !last.HasMore || len(last.Rows) != 1 || last.Result != "third" {
		t.Errorf("last = %+v", last)
	}
}

const serviceFailure = "event: response.failed\ndata: {\"response\":{\"error\":{\"code\":\"server_error\",\"message\":\"upstream closed the stream before response.completed\"}}}"

func TestTimelineLeavesOutTheReportOfAModelFailure(t *testing.T) {
	rows := timelineOf(t,
		ev("agent.message", map[string]any{"text": "I'll check the logs.", "chunk": true, "messageId": "m1"}),
		ev("agent.message", map[string]any{"text": serviceFailure, "chunk": true, "messageId": "m2"}),
		ev("agent.message.complete", map[string]any{"text": "I'll check the logs." + serviceFailure, "role": "assistant"}),
		ev("agent.message", map[string]any{"text": "prompt finished: error"}),
		ev(domain.EventRunRetryScheduled, map[string]any{"code": "E_MODEL_UNAVAILABLE", "retry": 1}),
	)
	want := []string{"say: I'll check the logs.", "event: run.retry_scheduled (bad)"}
	if got := describe(rows); !slices.Equal(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
}

func TestTimelineKeepsTheLastWordsOfAnUnknownError(t *testing.T) {
	rows := timelineOf(t,
		ev("agent.message", map[string]any{"text": "I could not finish: the repository is locked.", "chunk": true, "messageId": "m1"}),
		ev("agent.message", map[string]any{"text": "prompt finished: error"}),
	)
	if got := describe(rows); !slices.Equal(got, []string{"say: I could not finish: the repository is locked."}) {
		t.Errorf("rows = %q", got)
	}
}

func TestRunTranscriptCutsTheReportOfAModelFailure(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	agent := postJSON[domain.Agent](t, ts.URL+"/api/v1/agents", map[string]any{
		"workspaceId": "ws_default", "name": "fixer", "backend": "codex",
	})
	sess := postJSON[domain.AgentSession](t, ts.URL+"/api/v1/sessions", map[string]any{
		"workspaceId": "ws_default", "title": "chat", "agentId": agent.ID,
	})
	run := postJSON[domain.Run](t, ts.URL+"/api/v1/sessions/"+sess.ID+"/runs", map[string]any{"prompt": "fix it"})
	for _, e := range []struct {
		typ     string
		payload map[string]any
	}{
		// A later turn records its whole text too, which hides the pieces before it.
		{"agent.message", map[string]any{"text": "I'll check the logs.", "chunk": true, "messageId": "m1"}},
		{"agent.message", map[string]any{"text": serviceFailure, "chunk": true, "messageId": "m2"}},
		{"agent.message.complete", map[string]any{"text": "I'll check the logs." + serviceFailure + "\n\n", "role": "assistant"}},
		{"agent.message", map[string]any{"text": "prompt finished: error"}},
		{"agent.message", map[string]any{"text": "Retried: all clear.", "chunk": true, "messageId": "m3"}},
		{"agent.message.complete", map[string]any{"text": "Retried: all clear.", "role": "assistant"}},
		{"agent.message", map[string]any{"text": "prompt finished: end_turn"}},
	} {
		if _, err := st.AppendEvent(t.Context(), run.ID, e.typ, e.payload); err != nil {
			t.Fatal(err)
		}
	}
	var said []string
	for _, block := range getJSON[struct {
		Items []transcriptBlock `json:"items"`
	}](t, ts.URL+"/api/v1/runs/"+run.ID+"/transcript").Items {
		if strings.HasPrefix(block.Kind, "message") {
			said = append(said, block.Text)
		}
	}
	if !slices.Equal(said, []string{"I'll check the logs.Retried: all clear."}) {
		t.Errorf("said = %q", said)
	}
}
