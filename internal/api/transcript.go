package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/OpenSlash/tandemesh/internal/agent"
	"github.com/OpenSlash/tandemesh/internal/domain"
)

type transcriptBlock struct {
	Kind string `json:"kind"` // message|message.chunk|thought|tool|result|plan|status
	Text string `json:"text"`
	// ToolCallID pairs a tool with its result.
	ToolCallID string `json:"toolCallId,omitempty"`
	TS         int64  `json:"tsMs"`
	Seq        int    `json:"seq"`
}

// runTranscript aggregates streamed ACP chunks into readable blocks.
func (s *Server) runTranscript(w http.ResponseWriter, r *http.Request) {
	run, err := s.store.GetRun(r.Context(), chi.URLParam(r, "id"))
	if err != nil || run == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "run not found")
		return
	}
	if !s.requireWorkspace(w, r, run.WorkspaceID) {
		return
	}
	s.writeRunTranscript(w, r, run)
}

// writeRunTranscript answers for a run the caller has checked access to.
func (s *Server) writeRunTranscript(w http.ResponseWriter, r *http.Request, run *domain.Run) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 500 {
		limit = 120
	}
	before, _ := strconv.Atoi(r.URL.Query().Get("before"))
	events, err := s.store.ListTranscriptEvents(r.Context(), run.ID, before, limit)
	if err != nil {
		// Guests read this too, so the database's own words go to the log.
		s.log.Warn("read run transcript", "run", run.ID, "error", err)
		writeErr(w, http.StatusInternalServerError, "E_DB", "could not read the run's transcript")
		return
	}
	blocks := make([]transcriptBlock, 0, len(events))
	plan := -1
	for _, ev := range events {
		// As on the timeline: a model failure's raw report is not a reply. The
		// turn's whole text holds it at the end, after what the agent said.
		if text, _ := ev.Payload["text"].(string); ev.Type == "agent.message" && text == "prompt finished: error" {
			if n := len(blocks); n > 0 && strings.HasPrefix(blocks[n-1].Kind, "message") {
				blocks[n-1].Text = s.withoutModelFailure(r.Context(), run.ID, ev.Seq, blocks[n-1].Text)
				if strings.TrimSpace(blocks[n-1].Text) == "" {
					blocks = blocks[:n-1]
				}
			}
			continue
		}
		block := aggregateEvent(ev)
		if block == nil {
			continue
		}
		if block.Kind == "plan" {
			if plan >= 0 {
				blocks[plan].Text = block.Text
				continue
			}
			plan = len(blocks)
		}
		if len(blocks) > 0 {
			last := &blocks[len(blocks)-1]
			if block.Kind == last.Kind && (block.Kind == "message" || block.Kind == "message.chunk" || block.Kind == "thought") {
				last.Text += block.Text
				continue
			}
		}
		blocks = append(blocks, *block)
	}
	nextBefore := 0
	if len(events) > 0 {
		nextBefore = events[0].Seq
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": blocks, "runId": run.ID, "total": len(blocks),
		"hasMore": len(events) == limit, "nextBefore": nextBefore,
	})
}

// withoutModelFailure cuts the agent's report of a model failure, its last
// streamed message before seq, from the end of what it said.
func (s *Server) withoutModelFailure(ctx context.Context, runID string, seq int, said string) string {
	report, err := s.store.StreamedMessageBefore(ctx, runID, seq)
	if err != nil {
		s.log.Warn("read model failure report", "run", runID, "error", err)
		return said
	}
	report = strings.TrimSpace(report)
	if report == "" || !agent.IsModelFailure(report) {
		return said
	}
	if trimmed := strings.TrimSpace(said); strings.HasSuffix(trimmed, report) {
		return strings.TrimSuffix(trimmed, report)
	}
	return said
}

func aggregateEvent(ev domain.Event) *transcriptBlock {
	p := ev.Payload
	switch ev.Type {
	case "agent.message", "agent.message.complete":
		text, _ := p["text"].(string)
		if text == "" || strings.HasPrefix(text, "prompt finished:") {
			return nil
		}
		kind := "message"
		if role, _ := p["role"].(string); role == "thought" {
			kind = "thought"
		}
		if chunk, _ := p["chunk"].(bool); chunk && kind == "message" {
			kind = "message.chunk"
		}
		return &transcriptBlock{Kind: kind, Text: text, TS: ev.TS.UnixMilli(), Seq: ev.Seq}
	case "tool.call":
		name, _ := p["name"].(string)
		args, _ := p["args"].(string)
		id, _ := p["toolCallId"].(string)
		return &transcriptBlock{Kind: "tool", Text: joinNonEmpty(name, args), ToolCallID: id, TS: ev.TS.UnixMilli(), Seq: ev.Seq}
	case "tool.result":
		status, _ := p["status"].(string)
		// A tool reports that it started before it reports how it ended;
		// only the end is worth a line, beside the call it answers.
		if status == "pending" || status == "in_progress" {
			return nil
		}
		output, _ := p["output"].(string)
		// Older daemons recorded a tool's terminal or file changes as the
		// agent's own JSON, cut short. It says nothing to a reader.
		if strings.HasPrefix(output, `[{"type":"diff"`) || strings.HasPrefix(output, `[{"type":"terminal"`) {
			output = ""
		}
		id, _ := p["toolCallId"].(string)
		text := status
		if output != "" {
			text = strings.TrimSpace(status + ": " + output)
		}
		return &transcriptBlock{Kind: "result", Text: text, ToolCallID: id, TS: ev.TS.UnixMilli(), Seq: ev.Seq}
	case "agent.plan":
		text := planText(p["steps"])
		if text == "" {
			return nil
		}
		return &transcriptBlock{Kind: "plan", Text: text, TS: ev.TS.UnixMilli(), Seq: ev.Seq}
	case "run.finished":
		status, _ := p["status"].(string)
		return &transcriptBlock{Kind: "status", Text: status, TS: ev.TS.UnixMilli(), Seq: ev.Seq}
	}
	return nil
}

// planText writes an agent's plan as a Markdown checklist, which reads well
// even where nothing draws it as a plan. "[-]" marks a step under way. Each
// plan is whole: a later one of the same run replaces it.
func planText(raw any) string {
	steps, _ := raw.([]any)
	lines := make([]string, 0, len(steps))
	for _, item := range steps {
		step, _ := item.(map[string]any)
		text, _ := step["text"].(string)
		// One line a step, or the checklist would fall apart.
		if text = strings.Join(strings.Fields(text), " "); text == "" {
			continue
		}
		mark := " "
		switch step["status"] {
		case "completed":
			mark = "x"
		case "in_progress":
			mark = "-"
		}
		lines = append(lines, "- ["+mark+"] "+text)
	}
	return strings.Join(lines, "\n")
}

func joinNonEmpty(parts ...string) string {
	out := ""
	for _, part := range parts {
		if part == "" {
			continue
		}
		if out != "" {
			out += " "
		}
		out += part
	}
	return out
}
