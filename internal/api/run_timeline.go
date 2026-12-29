package api

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/OpenSlash/tandemesh/internal/agent"
	"github.com/OpenSlash/tandemesh/internal/domain"
)

// timelineRow is one line of a run's timeline. The web and the phones draw
// the same rows, so how events become lines is decided once, here.
type timelineRow struct {
	Kind string    `json:"kind"` // say|steps|plan|told|event
	Seq  int       `json:"seq"`
	TS   time.Time `json:"ts"`
	// Text is what the agent said (say) or what a person told it (told).
	Text string `json:"text,omitempty"`
	// State says what became of a told message: pending, delivered or missed.<reason>.
	State string           `json:"state,omitempty"`
	Steps []timelineStep   `json:"steps,omitempty"`
	Plan  []timelinePlan   `json:"plan,omitempty"`
	Event *timelineEventIn `json:"event,omitempty"`
}

// timelineStep is a tool call or a thought, among the steps between replies.
type timelineStep struct {
	Seq    int    `json:"seq"`
	Kind   string `json:"kind"` // tool|thought
	Text   string `json:"text"`
	Status string `json:"status,omitempty"`
	Output string `json:"output,omitempty"`
}

type timelinePlan struct {
	Text   string `json:"text"`
	Status string `json:"status"` // pending|started|completed
}

// timelineEventIn is a run event worth a line; clients word it themselves.
type timelineEventIn struct {
	Type string `json:"type"`
	// Bad marks events that went wrong.
	Bad     bool           `json:"bad,omitempty"`
	Payload map[string]any `json:"payload,omitempty"`
}

// The events worth a line; the rest is the machinery's own bookkeeping.
var timelineNoted = map[string]bool{
	domain.EventRunCreated: true, domain.EventRunLeased: true, "workspace.ready": true, "run.error": true,
	"run.lease_expired": true, domain.EventRunInterrupted: true, domain.EventRunResumed: true,
	domain.EventRunRetryScheduled: true, domain.EventRunFinished: true, "run.cancelled": true,
	"approval.requested": true, "approval.expired": true, "writeback.done": true, "writeback.failed": true,
	"writeback.skipped": true, "doc.written": true, "doc.write_failed": true, domain.EventRunOutcome: true,
}

var timelineBad = map[string]bool{
	"run.error": true, "run.lease_expired": true, domain.EventRunInterrupted: true, domain.EventRunRetryScheduled: true,
	"approval.expired": true, "writeback.failed": true, "doc.write_failed": true,
}

// The agent's own JSON for a tool's terminal or file changes, which older
// daemons recorded as its output. It says nothing to a reader.
var rawToolOutput = regexp.MustCompile(`^\[\{"type":"(terminal|diff)"`)

const (
	timelineRowsDefault = 200
	timelineRowsMax     = 2000
)

// runTimeline answers with the newest rows of a run's timeline and the
// agent's last reply.
func (s *Server) runTimeline(w http.ResponseWriter, r *http.Request) {
	run, err := s.store.GetRun(r.Context(), chi.URLParam(r, "id"))
	if err != nil || run == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "run not found")
		return
	}
	if !s.requireWorkspace(w, r, run.WorkspaceID) {
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 {
		limit = timelineRowsDefault
	}
	limit = min(limit, timelineRowsMax)
	types := []string{"agent.message", "agent.message.complete", "tool.call", "tool.result", "agent.plan",
		domain.EventRunMessage, domain.EventRunMessageDelivered, domain.EventRunMessageMissed}
	for typ := range timelineNoted {
		types = append(types, typ)
	}
	events, err := s.store.ListEventsOfTypes(r.Context(), run.ID, types...)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", "could not read the run's events")
		return
	}
	rows := timelineRows(events)
	result := ""
	for i := len(rows) - 1; i >= 0; i-- {
		if rows[i].Kind == "say" {
			result = rows[i].Text
			break
		}
	}
	more := len(rows) > limit
	if more {
		rows = rows[len(rows)-limit:]
	}
	writeJSON(w, http.StatusOK, map[string]any{"runId": run.ID, "rows": rows, "hasMore": more, "result": result})
}

// timelineRows turns a run's events, oldest first, into its timeline.
func timelineRows(events []domain.Event) []timelineRow {
	rows := []timelineRow{}
	tools := map[string][2]int{} // tool call id → row, step
	told := map[string]int{}     // message id → row
	plan := -1
	streamed := false
	for _, ev := range events {
		if ev.Type == "agent.message" && flag(ev.Payload, "chunk") && str(ev.Payload, "role") != "thought" {
			streamed = true
			break
		}
	}
	step := func(ev domain.Event, st timelineStep) [2]int {
		if n := len(rows); n > 0 && rows[n-1].Kind == "steps" {
			rows[n-1].Steps = append(rows[n-1].Steps, st)
			return [2]int{n - 1, len(rows[n-1].Steps) - 1}
		}
		rows = append(rows, timelineRow{Kind: "steps", Seq: ev.Seq, TS: ev.TS, Steps: []timelineStep{st}})
		return [2]int{len(rows) - 1, 0}
	}
	for _, ev := range mergeChunks(events) {
		p := ev.Payload
		text := strings.TrimSpace(str(p, "text"))
		switch ev.Type {
		case "agent.message", "agent.message.complete":
			// A turn that ended in a model failure leaves the agent's report of it
			// as its last words: raw service output, which the retry or failure
			// line after it says in words.
			if text == "prompt finished: error" {
				if n := len(rows); n > 0 && rows[n-1].Kind == "say" && agent.IsModelFailure(rows[n-1].Text) {
					rows = rows[:n-1]
				}
				continue
			}
			// A streamed reply is recorded once more as a whole.
			if text == "" || strings.HasPrefix(text, "prompt finished:") || (ev.Type == "agent.message.complete" && streamed) {
				continue
			}
			if str(p, "role") == "thought" {
				step(ev, timelineStep{Seq: ev.Seq, Kind: "thought", Text: text})
			} else {
				rows = append(rows, timelineRow{Kind: "say", Seq: ev.Seq, TS: ev.TS, Text: text})
			}
		case "tool.call":
			at := step(ev, timelineStep{Seq: ev.Seq, Kind: "tool", Text: joinNonEmpty(str(p, "name"), str(p, "args"))})
			if id := str(p, "toolCallId"); id != "" {
				tools[id] = at
			}
		case "tool.result":
			at, ok := tools[str(p, "toolCallId")]
			if !ok {
				continue
			}
			st := &rows[at[0]].Steps[at[1]]
			st.Status = str(p, "status")
			if out := strings.TrimSpace(str(p, "output")); out != "" && !rawToolOutput.MatchString(out) {
				st.Output = out
			}
		case domain.EventRunMessage:
			told[str(p, "id")] = len(rows)
			rows = append(rows, timelineRow{Kind: "told", Seq: ev.Seq, TS: ev.TS, Text: text, State: "pending"})
		case domain.EventRunMessageDelivered, domain.EventRunMessageMissed:
			at, ok := told[str(p, "id")]
			if !ok {
				continue
			}
			rows[at].State = "delivered"
			if ev.Type == domain.EventRunMessageMissed {
				reason := str(p, "reason")
				if reason == "" {
					reason = "late"
				}
				rows[at].State = "missed." + reason
			}
		case "agent.plan":
			steps := planOf(p["steps"])
			if len(steps) == 0 {
				continue
			}
			// Each plan is whole and replaces the one before.
			if plan >= 0 {
				rows[plan].Plan = steps
				continue
			}
			plan = len(rows)
			rows = append(rows, timelineRow{Kind: "plan", Seq: ev.Seq, TS: ev.TS, Plan: steps})
		default:
			if timelineNoted[ev.Type] {
				rows = append(rows, timelineRow{Kind: "event", Seq: ev.Seq, TS: ev.TS,
					Event: &timelineEventIn{Type: ev.Type, Bad: timelineBad[ev.Type], Payload: p}})
			}
		}
	}
	return rows
}

// mergeChunks joins the streamed pieces of one message. A long reply comes in
// thousands of pieces, so each message is built once rather than piece by piece.
func mergeChunks(events []domain.Event) []domain.Event {
	out := make([]domain.Event, 0, len(events))
	for i := 0; i < len(events); {
		ev := events[i]
		j := i + 1
		if ev.Type == "agent.message" && flag(ev.Payload, "chunk") {
			for j < len(events) && sameMessage(ev, events[j]) {
				j++
			}
		}
		if j > i+1 {
			var text strings.Builder
			for _, piece := range events[i:j] {
				text.WriteString(str(piece.Payload, "text"))
			}
			payload := make(map[string]any, len(ev.Payload))
			for k, v := range ev.Payload {
				payload[k] = v
			}
			payload["text"] = text.String()
			ev.Payload = payload
		}
		out = append(out, ev)
		i = j
	}
	return out
}

// sameMessage tells whether next is a further piece of the message first began.
func sameMessage(first, next domain.Event) bool {
	return next.Type == "agent.message" && flag(next.Payload, "chunk") &&
		str(first.Payload, "messageId") == str(next.Payload, "messageId") && str(first.Payload, "role") == str(next.Payload, "role")
}

func planOf(raw any) []timelinePlan {
	items, _ := raw.([]any)
	out := make([]timelinePlan, 0, len(items))
	for _, item := range items {
		step, _ := item.(map[string]any)
		text := str(step, "text")
		if strings.TrimSpace(text) == "" {
			continue
		}
		status := "pending"
		switch str(step, "status") {
		case "completed":
			status = "completed"
		case "in_progress":
			status = "started"
		}
		out = append(out, timelinePlan{Text: text, Status: status})
	}
	return out
}

func str(p map[string]any, key string) string {
	switch v := p[key].(type) {
	case string:
		return v
	case nil:
		return ""
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	}
	return ""
}

func flag(p map[string]any, key string) bool {
	v, _ := p[key].(bool)
	return v
}
