package store

import (
	"context"
	"fmt"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

type QueuePause struct {
	Seq   int64
	Since time.Time
}

// WorkConversations omits transcripts, provider session IDs and queued text.
// Guests' conversations wait on them, not on the owner.
// Do not page the active set: an older request can still need attention.
func (s *Store) WorkConversations(ctx context.Context, scope []string) ([]*domain.Conversation, map[string]QueuePause, error) {
	args := []any{}
	rows, err := s.db.QueryContext(ctx, `SELECT c.id,c.workspace_id,c.machine_id,c.host_id,c.title,c.cwd,c.transport,c.status,c.updated_at_ms,
 COALESCE(q.seq,0),COALESCE(q.state_at_ms,0)
 FROM agent_conversations c LEFT JOIN direct_queue q ON q.seq=(SELECT min(seq) FROM direct_queue WHERE conversation_id=c.id AND state IN ('uncertain','failed'))
 WHERE c.status!='closed' AND c.created_by NOT LIKE 'guest:%' AND `+inClause("c.workspace_id", scope, &args)+` ORDER BY c.updated_at_ms DESC,c.id`, args...)
	if err != nil {
		return nil, nil, fmt.Errorf("list work conversations: %w", err)
	}
	defer rows.Close()
	var items []*domain.Conversation
	paused := map[string]QueuePause{}
	for rows.Next() {
		var c domain.Conversation
		var stamp, seq, stateAt int64
		if err := rows.Scan(&c.ID, &c.WorkspaceID, &c.MachineID, &c.HostID, &c.Title, &c.CWD, &c.Transport, &c.Status, &stamp, &seq, &stateAt); err != nil {
			return nil, nil, fmt.Errorf("scan work conversation: %w", err)
		}
		c.UpdatedAt = fromMS(stamp)
		items = append(items, &c)
		if seq != 0 {
			// Pre-migration pauses have no recorded transition time. Leave
			// them unknown rather than borrowing a moving transcript date.
			pause := QueuePause{Seq: seq}
			if stateAt != 0 {
				pause.Since = fromMS(stateAt)
			}
			paused[c.ID] = pause
		}
	}
	return items, paused, rows.Err()
}

func (s *Store) WorkTerminals(ctx context.Context, scope []string) ([]*domain.TerminalSession, error) {
	args := []any{}
	rows, err := s.db.QueryContext(ctx, `SELECT `+terminalColumns+` FROM terminal_sessions WHERE status IN ('pending','running') AND `+inClause("workspace_id", scope, &args)+` ORDER BY created_at_ms DESC,id`, args...)
	if err != nil {
		return nil, fmt.Errorf("list work terminals: %w", err)
	}
	defer rows.Close()
	var items []*domain.TerminalSession
	for rows.Next() {
		t, err := scanTerminalSession(rows)
		if err != nil {
			return nil, fmt.Errorf("scan work terminal: %w", err)
		}
		items = append(items, t)
	}
	return items, rows.Err()
}
