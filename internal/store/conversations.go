package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

const conversationColumns = `id, workspace_id, agent_id, machine_id, runtime_id, title, provider, transport, backend_session_id, host_id, cwd, status, isolated, created_by, created_at_ms, updated_at_ms`

// scanConversation reads conversationColumns; no row gives nil.
func scanConversation(scan func(...any) error) (*domain.Conversation, error) {
	var c domain.Conversation
	var created, updated int64
	err := scan(&c.ID, &c.WorkspaceID, &c.AgentID, &c.MachineID, &c.RuntimeID, &c.Title, &c.Provider, &c.Transport,
		&c.BackendSessionID, &c.HostID, &c.CWD, &c.Status, &c.Isolated, &c.CreatedBy, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	c.CreatedAt, c.UpdatedAt = fromMS(created), fromMS(updated)
	return &c, nil
}

// CreateConversation inserts a persistent conversation.
func (s *Store) CreateConversation(ctx context.Context, conversation *domain.Conversation) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO agent_conversations
		(`+conversationColumns+`)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		conversation.ID,
		conversation.WorkspaceID,
		conversation.AgentID,
		conversation.MachineID,
		conversation.RuntimeID,
		conversation.Title,
		conversation.Provider,
		conversation.Transport,
		conversation.BackendSessionID,
		conversation.HostID,
		conversation.CWD,
		conversation.Status,
		boolInt(conversation.Isolated),
		conversation.CreatedBy,
		ms(conversation.CreatedAt),
		ms(conversation.UpdatedAt),
	)
	return err
}

// ListConversations returns conversations for an agent in a workspace.
// ListConversations returns one page of conversations, most recently
// active first. Workspaces, when not nil, keeps conversations in these
// workspaces only.
func (s *Store) ListConversations(ctx context.Context, workspaces []string, agentID string, p Page) ([]*domain.Conversation, string, error) {
	where := []string{"1 = 1"}
	args := []any{}
	if agentID != "" {
		where = append(where, "agent_id = ?")
		args = append(args, agentID)
	}
	if workspaces != nil {
		where = append(where, inClause("workspace_id", workspaces, &args))
	}
	order, limit, err := p.keyset("updated_at_ms", "id", 100, 200, &where, &args)
	if err != nil {
		return nil, "", err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+conversationColumns+`
		FROM agent_conversations WHERE `+strings.Join(where, " AND ")+order, args...)
	if err != nil {
		return nil, "", fmt.Errorf("list conversations: %w", err)
	}
	defer rows.Close()
	items := []*domain.Conversation{}
	for rows.Next() {
		item, err := scanConversation(rows.Scan)
		if err != nil {
			return nil, "", err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	items, next := paged(items, limit, func(c *domain.Conversation) (int64, string) { return ms(c.UpdatedAt), c.ID })
	return items, next, nil
}

// ConversationsBy returns the latest conversations someone opened.
func (s *Store) ConversationsBy(ctx context.Context, actor string) ([]*domain.Conversation, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+conversationColumns+`
		FROM agent_conversations WHERE created_by = ? ORDER BY updated_at_ms DESC, id DESC LIMIT 100`, actor)
	if err != nil {
		return nil, fmt.Errorf("list conversations by %s: %w", actor, err)
	}
	defer rows.Close()
	items := []*domain.Conversation{}
	for rows.Next() {
		item, err := scanConversation(rows.Scan)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// CountMessagesTo counts what was sent since a time to the conversations
// someone opened, messages still waiting included.
func (s *Store) CountMessagesTo(ctx context.Context, actor string, since time.Time) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM direct_queue q JOIN agent_conversations c ON c.id = q.conversation_id
		WHERE c.created_by = ? AND q.state_at_ms >= ?`, actor, ms(since)).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count messages: %w", err)
	}
	return n, nil
}

// GetConversation loads one conversation.
func (s *Store) GetConversation(ctx context.Context, id string) (*domain.Conversation, error) {
	return scanConversation(s.db.QueryRowContext(ctx, `SELECT `+conversationColumns+`
		FROM agent_conversations WHERE id = ?`, id).Scan)
}

// SetConversationBackendSession records the provider session id for resume.
func (s *Store) SetConversationBackendSession(ctx context.Context, id, backendSessionID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE agent_conversations
		SET backend_session_id = ?, updated_at_ms = ? WHERE id = ?`,
		backendSessionID, ms(time.Now().UTC()), id)
	return err
}

// SetConversationRuntimeSession records the runtime's own session id, such as
// a Codex thread id, which can differ from the bridge session id kept for
// resume. Native transcripts are stored under it.
func (s *Store) SetConversationRuntimeSession(ctx context.Context, id, runtimeSessionID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE agent_conversations
		SET runtime_session_id = ? WHERE id = ? AND runtime_session_id <> ?`,
		runtimeSessionID, id, runtimeSessionID)
	return err
}

// ConversationRuntimeSession returns the runtime session id, or "" if none
// was reported.
func (s *Store) ConversationRuntimeSession(ctx context.Context, id string) (string, error) {
	var runtimeSessionID string
	err := s.db.QueryRowContext(ctx, `SELECT runtime_session_id FROM agent_conversations WHERE id = ?`, id).Scan(&runtimeSessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("conversation runtime session: %w", err)
	}
	return runtimeSessionID, nil
}

// UpdateConversation updates the live host/session binding.
func (s *Store) UpdateConversation(ctx context.Context, conversation *domain.Conversation) error {
	_, err := s.db.ExecContext(ctx, `UPDATE agent_conversations
		SET backend_session_id = ?, host_id = ?, status = ?, updated_at_ms = ?
		WHERE id = ?`,
		conversation.BackendSessionID,
		conversation.HostID,
		conversation.Status,
		ms(time.Now().UTC()),
		conversation.ID,
	)
	return err
}

// SetConversationFolder records where a conversation works, once its machine
// has made the folder.
func (s *Store) SetConversationFolder(ctx context.Context, id, cwd string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE agent_conversations SET cwd = ? WHERE id = ?`, cwd, id)
	return err
}

// SetConversationStatusByHost updates conversations bound to a live host.
func (s *Store) SetConversationStatusByHost(ctx context.Context, hostID, status string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE agent_conversations
		SET status = ?, updated_at_ms = ? WHERE host_id = ? AND status != 'closed'`,
		status, ms(time.Now().UTC()), hostID)
	return err
}

// DisconnectConversation keeps the transcript and backend session for resume.
func (s *Store) DisconnectConversation(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE agent_conversations
		SET status = 'disconnected', host_id = '', updated_at_ms = ? WHERE id = ?`,
		ms(time.Now().UTC()), id)
	return err
}

// DeleteConversation removes a conversation and its transcript.
func (s *Store) DeleteConversation(ctx context.Context, id string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM conversation_messages WHERE conversation_id = ?`, id); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM agent_conversations WHERE id = ?`, id)
	return err
}

// GetConversationByHostID finds a conversation bound to a live host.
func (s *Store) GetConversationByHostID(ctx context.Context, hostID string) (*domain.Conversation, error) {
	return scanConversation(s.db.QueryRowContext(ctx, `SELECT `+conversationColumns+`
		FROM agent_conversations WHERE host_id = ? ORDER BY updated_at_ms DESC LIMIT 1`, hostID).Scan)
}

// GetConversationByBackendSession finds a conversation by provider session id.
func (s *Store) GetConversationByBackendSession(ctx context.Context, sessionID string) (*domain.Conversation, error) {
	if sessionID == "" {
		return nil, nil
	}
	return scanConversation(s.db.QueryRowContext(ctx, `SELECT `+conversationColumns+`
		FROM agent_conversations WHERE backend_session_id = ? ORDER BY updated_at_ms DESC LIMIT 1`, sessionID).Scan)
}

// GetConversationByTitle finds a conversation by title and provider.
func (s *Store) GetConversationByTitle(ctx context.Context, title, provider string) (*domain.Conversation, error) {
	if title == "" {
		return nil, nil
	}
	return scanConversation(s.db.QueryRowContext(ctx, `SELECT `+conversationColumns+`
		FROM agent_conversations WHERE title = ? AND provider = ? ORDER BY updated_at_ms DESC LIMIT 1`, title, provider).Scan)
}

// CloseConversation marks a conversation closed and clears its live host.
func (s *Store) CloseConversation(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE agent_conversations
		SET status = 'closed', host_id = '', updated_at_ms = ? WHERE id = ?`,
		ms(time.Now().UTC()), id)
	return err
}

// RenameConversation changes a conversation's title. Its activity time stays,
// so the list keeps its order.
func (s *Store) RenameConversation(ctx context.Context, id, title string) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE agent_conversations SET title = ? WHERE id = ?`, title, id); err != nil {
		return fmt.Errorf("rename conversation: %w", err)
	}
	return nil
}

// AppendConversationMessage persists one transcript entry.
// AssignTurnToLatestUserMessage tags the prompt that opened the current turn.
func (s *Store) AssignTurnToLatestUserMessage(ctx context.Context, conversationID, turnID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE conversation_messages SET turn_id = ?
		WHERE id = (SELECT id FROM conversation_messages WHERE conversation_id = ? AND role = 'user'
		ORDER BY created_at_ms DESC, id DESC LIMIT 1)`, turnID, conversationID)
	return err
}

func (s *Store) AppendConversationMessage(ctx context.Context, message *domain.ConversationMessage) error {
	if message.Role == "assistant" && (message.Kind == "text" || message.Kind == "thinking") {
		var lastID, lastRole, lastKind, lastTurn string
		var lastCreated int64
		err := s.db.QueryRowContext(ctx, `SELECT id, role, kind, turn_id, created_at_ms
			FROM conversation_messages WHERE conversation_id = ? ORDER BY created_at_ms DESC, id DESC LIMIT 1`,
			message.ConversationID).Scan(&lastID, &lastRole, &lastKind, &lastTurn, &lastCreated)
		if err == nil && lastRole == message.Role && lastKind == message.Kind && lastTurn == message.TurnID && ms(message.CreatedAt)-lastCreated < 2000 {
			_, updateErr := s.db.ExecContext(ctx, `UPDATE conversation_messages SET text = text || ? WHERE id = ?`, message.Text, lastID)
			return updateErr
		}
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO conversation_messages
		(id, conversation_id, role, kind, turn_id, text, created_at_ms) VALUES (?,?,?,?,?,?,?)`,
		message.ID,
		message.ConversationID,
		message.Role,
		message.Kind,
		message.TurnID,
		message.Text,
		ms(message.CreatedAt),
	)
	if err != nil {
		return err
	}
	_, _ = s.db.ExecContext(ctx, `UPDATE agent_conversations SET updated_at_ms = ? WHERE id = ?`,
		ms(time.Now().UTC()), message.ConversationID)
	return nil
}

// ListConversationMessages returns the latest transcript entries, oldest first.
func (s *Store) ListConversationMessages(ctx context.Context, conversationID string, limit int) ([]*domain.ConversationMessage, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, conversation_id, role, kind, turn_id, text, created_at_ms FROM (
		SELECT * FROM conversation_messages WHERE conversation_id = ? ORDER BY created_at_ms DESC, id DESC LIMIT ?) AS latest
		ORDER BY created_at_ms ASC, id ASC`,
		conversationID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []*domain.ConversationMessage{}
	for rows.Next() {
		var (
			item    domain.ConversationMessage
			created int64
		)
		if err := rows.Scan(&item.ID, &item.ConversationID, &item.Role, &item.Kind, &item.TurnID, &item.Text, &created); err != nil {
			return nil, err
		}
		item.CreatedAt = fromMS(created)
		items = append(items, &item)
	}
	return items, rows.Err()
}

// SaveDirectActivity keeps a single entry at its original position. A relay
// replay can repeat older revisions after a newer snapshot has been stored.
func (s *Store) SaveDirectActivity(ctx context.Context, conversation, turn string, activity domain.DirectActivity) error {
	if !activity.Valid() {
		return fmt.Errorf("invalid Direct activity")
	}
	text, err := json.Marshal(activity)
	if err != nil {
		return fmt.Errorf("encode activity: %w", err)
	}
	id := "activity-" + conversation + "-" + activity.ID
	// Each database reads the stored revision its own way; both keep the
	// newer-revision guard in the same statement.
	revision := `json_extract(conversation_messages.text,'$.revision')`
	if s.postgres {
		revision = `(conversation_messages.text::jsonb->>'revision')::bigint`
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO conversation_messages
 (id,conversation_id,role,kind,turn_id,text,created_at_ms) VALUES(?,?,'assistant','activity',?,?,?)
 ON CONFLICT(id) DO UPDATE SET text=excluded.text
 WHERE conversation_messages.conversation_id=excluded.conversation_id AND conversation_messages.kind='activity'
 AND `+revision+` < ?`, id, conversation, turn, string(text), ms(time.Now().UTC()), activity.Revision)
	if err != nil {
		return fmt.Errorf("save Direct activity: %w", err)
	}
	return nil
}
