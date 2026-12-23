package api

import (
	"context"
	"strings"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// transcriptBatch is how many stored messages one read takes. A streamed
// reply is stored as many chunks, so a page of blocks may need several reads.
const transcriptBatch = 2000

// transcriptPage is one page of a session transcript, newest last.
type transcriptPage struct {
	Messages []sessionMessage
	// Before pages further back: pass it as before. Empty at the start.
	Before string
	// Cursor is the newest stored message id, where a live stream resumes.
	// Set only for the newest page.
	Cursor string
}

// loadTranscript returns up to limit blocks older than before (the newest
// when before is empty). Streamed chunks of one reply merge into one block,
// so the page holds limit readable messages rather than limit fragments.
func (s *Server) loadTranscript(ctx context.Context, sessionID, before string, limit int) (transcriptPage, error) {
	var page transcriptPage
	var raw []*domain.SessionMessage
	cursor := before
	for {
		batch, err := s.store.ListSessionMessagesBefore(ctx, sessionID, cursor, transcriptBatch)
		if err != nil {
			return page, err
		}
		if before == "" && page.Cursor == "" && len(batch) > 0 {
			page.Cursor = batch[len(batch)-1].ID
		}
		raw = append(batch, raw...)
		more := len(batch) == transcriptBatch
		blocks := mergeTranscript(raw)
		// With more stored before this read, its oldest block may be cut
		// short, so it does not count toward the page.
		complete := len(blocks)
		if more {
			complete--
		}
		if !more || complete >= limit {
			start := 0
			if len(blocks) > limit {
				start = len(blocks) - limit
			}
			if start > 0 || more {
				page.Before = blocks[start].ID
			}
			page.Messages = blocks[start:]
			return page, nil
		}
		cursor = batch[0].ID
	}
}

// mergeTranscript joins consecutive chunks of one assistant reply (or
// thought) into one block. A block keeps its first message's id, so paging
// before it resumes exactly where the block starts.
func mergeTranscript(raw []*domain.SessionMessage) []sessionMessage {
	out := make([]sessionMessage, 0, len(raw))
	for _, msg := range raw {
		block := sessionMessage{
			ID: msg.ID, RunID: msg.RunID, Role: msg.Role, Kind: msg.Kind, Text: msg.Text, ToolCallID: msg.ToolCallID, TS: msg.CreatedAt.UnixMilli(),
		}
		if n := len(out); n > 0 && mergeable(out[n-1], block) {
			out[n-1].Text += block.Text
			out[n-1].TS = block.TS
			continue
		}
		out = append(out, block)
	}
	return out
}

func mergeable(prev, next sessionMessage) bool {
	return prev.RunID == next.RunID && prev.Role == "assistant" && next.Role == "assistant" &&
		prev.Kind == next.Kind && (prev.Kind == "message.chunk" || prev.Kind == "thought")
}

// recordSessionFailure puts a failed run's reason in its session's
// transcript, which otherwise ends without saying why.
func (s *Server) recordSessionFailure(ctx context.Context, runID, code, message string) {
	message = strings.TrimSpace(message)
	if message == "" {
		return
	}
	run, err := s.store.GetRun(ctx, runID)
	if err != nil || run == nil || run.SessionID == "" {
		return
	}
	text := message
	if code != "" {
		text = code + ": " + message
	}
	if _, err := s.store.AppendSessionMessage(ctx, &domain.SessionMessage{
		SessionID: run.SessionID, RunID: runID, Role: "system", Kind: "error", Text: text,
	}); err != nil {
		s.log.Warn("append session failure", "run", runID, "err", err)
	}
}
