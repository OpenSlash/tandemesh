package store

import (
	"context"
	"fmt"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// WorkConversations omits transcripts, provider session IDs and queued text.
// Do not page the active set: an older request can still need attention.
func (s *Store) WorkConversations(ctx context.Context, scope []string) ([]*domain.Conversation, map[string]int64, error) {
	args := []any{}
	rows, err := s.db.QueryContext(ctx, `SELECT c.id,c.workspace_id,c.machine_id,c.host_id,c.title,c.cwd,c.transport,c.status,c.updated_at_ms,
 COALESCE((SELECT min(seq) FROM direct_queue WHERE conversation_id=c.id AND state IN ('uncertain','failed')),0)
 FROM agent_conversations c WHERE c.status!='closed' AND `+inClause("c.workspace_id", scope, &args)+` ORDER BY c.updated_at_ms DESC,c.id`, args...)
	if err != nil {
		return nil, nil, fmt.Errorf("list work conversations: %w", err)
	}
	defer rows.Close()
	var items []*domain.Conversation
	paused := map[string]int64{}
	for rows.Next() {
		var c domain.Conversation
		var stamp, seq int64
		if err := rows.Scan(&c.ID, &c.WorkspaceID, &c.MachineID, &c.HostID, &c.Title, &c.CWD, &c.Transport, &c.Status, &stamp, &seq); err != nil {
			return nil, nil, fmt.Errorf("scan work conversation: %w", err)
		}
		c.UpdatedAt = fromMS(stamp)
		items = append(items, &c)
		if seq != 0 {
			paused[c.ID] = seq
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
