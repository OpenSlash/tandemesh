// Package store persists execution facts.
//
// SQLite is the default; a postgres:// DSN switches to Postgres while keeping
// the same SQL (see internal/store/pgdriver for placeholder rebinding).
package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/OpenSlash/tandemesh/internal/domain"
	_ "github.com/OpenSlash/tandemesh/internal/store/pgdriver"
)

//go:embed schema.sql direct_queue.sql direct_queue_time.sql
var schemaFS embed.FS

// Store is a SQL-backed repository.
type Store struct {
	db       *sql.DB
	postgres bool
}

// Open opens (and creates if needed) the database. A postgres:// or
// postgresql:// DSN selects Postgres; anything else is a SQLite file.
func Open(path string) (*Store, error) {
	if isPostgres(path) {
		db, err := sql.Open("tandemesh-postgres", path)
		if err != nil {
			return nil, fmt.Errorf("open postgres: %w", err)
		}
		db.SetMaxOpenConns(10)
		if err := db.Ping(); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("ping postgres: %w", err)
		}
		return &Store{db: db, postgres: true}, nil
	}

	dsn := path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1) // SQLite: single writer keeps things simple.
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}
	return &Store{db: db}, nil
}

func isPostgres(dsn string) bool {
	return strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://")
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// Migrate applies the embedded schema. It is idempotent and runs statements
// one by one so both SQLite and Postgres accept the script. Databases created
// by the earlier multi-tenant schema are first converted to the local-only
// workspace schema.
func (s *Store) Migrate(ctx context.Context) error {
	if err := s.RebuildLocalOnly(ctx); err != nil {
		return fmt.Errorf("migrate local schema: %w", err)
	}
	raw, err := schemaFS.ReadFile("schema.sql")
	if err != nil {
		return err
	}
	queue, err := schemaFS.ReadFile("direct_queue.sql")
	if err != nil {
		return fmt.Errorf("read Direct queue migration: %w", err)
	}
	schema := string(raw) + "\n" + string(queue)
	if s.postgres {
		schema = strings.ReplaceAll(schema, "INTEGER PRIMARY KEY AUTOINCREMENT", "BIGSERIAL PRIMARY KEY")
	}
	for _, stmt := range splitStatements(schema) {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	transition, err := schemaFS.ReadFile("direct_queue_time.sql")
	if err != nil {
		return fmt.Errorf("read queue time migration: %w", err)
	}
	// Additive migrations for databases created before a column existed.
	for _, stmt := range []string{
		string(transition),
		`ALTER TABLE machines ADD COLUMN token_hash TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE connections ADD COLUMN settings TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE binding_sync_cursors ADD COLUMN comment_automation_since_ms INTEGER NOT NULL DEFAULT 0`,
		// Connections stopped belonging to a workspace.
		`DROP INDEX IF EXISTS connections_scope_idx`,
		`DROP INDEX IF EXISTS connections_workspace_idx`,
		`ALTER TABLE runs ADD COLUMN variant_of TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE runs ADD COLUMN variant_label TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE runs ADD COLUMN task_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE runs ADD COLUMN role TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE tasks ADD COLUMN workspace_id TEXT NOT NULL DEFAULT 'ws_default'`,
		`ALTER TABLE automations ADD COLUMN connection_inferred INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE tasks ADD COLUMN inbox_state TEXT NOT NULL DEFAULT 'inbox'`,
		`ALTER TABLE tasks ADD COLUMN inbox_read_at_ms INTEGER`,
		`ALTER TABLE tasks ADD COLUMN iteration_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE tasks ADD COLUMN done_at_ms INTEGER`,
		`ALTER TABLE tasks ADD COLUMN parent_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE agents ADD COLUMN workspace_id TEXT NOT NULL DEFAULT 'ws_default'`,
		`ALTER TABLE automations ADD COLUMN workspace_id TEXT NOT NULL DEFAULT 'ws_default'`,
		`ALTER TABLE runs ADD COLUMN workspace_id TEXT NOT NULL DEFAULT 'ws_default'`,
		`ALTER TABLE approvals ADD COLUMN message_ref TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE machines ADD COLUMN runtimes_json TEXT NOT NULL DEFAULT '{}'`,
		`ALTER TABLE machines ADD COLUMN runtime_details_json TEXT NOT NULL DEFAULT '[]'`,
		`ALTER TABLE machines ADD COLUMN metrics_json TEXT NOT NULL DEFAULT '{}'`,
		`ALTER TABLE agents ADD COLUMN machine_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE agent_conversations ADD COLUMN transport TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE agent_conversations ADD COLUMN runtime_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE agent_conversations ADD COLUMN machine_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE agent_conversations ADD COLUMN runtime_session_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE conversation_messages ADD COLUMN turn_id TEXT NOT NULL DEFAULT ''`,
		`UPDATE agent_conversations SET machine_id = COALESCE((SELECT machine_id FROM agents WHERE agents.id = agent_conversations.agent_id), ''), runtime_id = COALESCE((SELECT backend FROM agents WHERE agents.id = agent_conversations.agent_id), runtime_id) WHERE machine_id = ''`,
		`UPDATE agent_conversations SET runtime_id = COALESCE(NULLIF((SELECT machine_id FROM agents WHERE agents.id = agent_conversations.agent_id), ''), 'local') WHERE runtime_id = ''`,
		`ALTER TABLE agent_sessions ADD COLUMN repo TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE agent_sessions ADD COLUMN base TEXT NOT NULL DEFAULT 'main'`,
		`ALTER TABLE agent_sessions ADD COLUMN worktree_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE agent_sessions ADD COLUMN model TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE agent_sessions ADD COLUMN reasoning TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE agent_sessions ADD COLUMN seed_context TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE agent_sessions ADD COLUMN group_run_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE agent_sessions ADD COLUMN group_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE agent_sessions ADD COLUMN created_by TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE agent_questions ADD COLUMN expires_at_ms INTEGER`,
		`ALTER TABLE runs ADD COLUMN input_tokens INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE runs ADD COLUMN output_tokens INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE runs ADD COLUMN cache_read_tokens INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE runs ADD COLUMN cache_write_tokens INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE runs ADD COLUMN cost_usd REAL NOT NULL DEFAULT 0`,
		`ALTER TABLE runs ADD COLUMN usage_estimated INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE runs ADD COLUMN model TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE outbox ADD COLUMN connection_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE outbox ADD COLUMN account_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE tasks ADD COLUMN assignee_agent_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE tasks ADD COLUMN author TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE tasks ADD COLUMN auto_dispatched_at_ms INTEGER`,
		`ALTER TABLE agents ADD COLUMN role TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE group_members ADD COLUMN duty TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE agents ADD COLUMN capabilities_json TEXT NOT NULL DEFAULT '[]'`,
		`ALTER TABLE tasks ADD COLUMN assignee_group_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE assignment_rules ADD COLUMN group_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE assignment_rules ADD COLUMN policy TEXT NOT NULL DEFAULT 'manual'`,
		`UPDATE assignment_rules SET policy = 'conditional' WHERE auto_dispatch = 1`,
		`UPDATE tasks SET workspace_id = 'ws_default' WHERE workspace_id = ''`,
		`ALTER TABLE webhook_deliveries ADD COLUMN attempts INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE webhook_deliveries ADD COLUMN retry_after_ms INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE tasks ADD COLUMN execution_state TEXT NOT NULL DEFAULT 'ready'`,
		`ALTER TABLE tasks ADD COLUMN assignee_member_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE tasks ADD COLUMN origin TEXT NOT NULL DEFAULT 'external'`,
		`ALTER TABLE runs ADD COLUMN session_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE automations ADD COLUMN precheck TEXT NOT NULL DEFAULT ''''`,
		`ALTER TABLE automations ADD COLUMN missed_grace_secs INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE automations ADD COLUMN session_id TEXT NOT NULL DEFAULT ''''`,
		`ALTER TABLE automations ADD COLUMN reuse_session INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE automations ADD COLUMN last_status TEXT NOT NULL DEFAULT ''''`,
		`ALTER TABLE automations ADD COLUMN last_error TEXT NOT NULL DEFAULT ''''`,
		`ALTER TABLE automations ADD COLUMN provider TEXT NOT NULL DEFAULT ''''`,
		`ALTER TABLE automations ADD COLUMN instance TEXT NOT NULL DEFAULT ''''`,
		`ALTER TABLE automations ADD COLUMN trigger_kind TEXT NOT NULL DEFAULT ''''`,
		`ALTER TABLE automations ADD COLUMN trigger_value TEXT NOT NULL DEFAULT ''''`,
		`ALTER TABLE automations ADD COLUMN writeback_json TEXT NOT NULL DEFAULT '{}'`,
		`ALTER TABLE automations ADD COLUMN state_map TEXT NOT NULL DEFAULT '{}'`,
		`ALTER TABLE automations ADD COLUMN connection_id TEXT NOT NULL DEFAULT ''''`,
		`ALTER TABLE connections ADD COLUMN sync_direction TEXT NOT NULL DEFAULT 'read_write'`,
		`ALTER TABLE agents ADD COLUMN session_mode TEXT NOT NULL DEFAULT 'off'`,
		`ALTER TABLE connections ADD COLUMN automation_id TEXT NOT NULL DEFAULT ''''`,
		`ALTER TABLE resource_bindings ADD COLUMN account_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE connection_accounts ADD COLUMN member_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE resource_bindings ADD COLUMN last_synced_at_ms INTEGER`,
		`ALTER TABLE resource_bindings ADD COLUMN last_error TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE automations ADD COLUMN priority INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE skills ADD COLUMN version TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE skills ADD COLUMN source TEXT NOT NULL DEFAULT 'manual'`,
		`ALTER TABLE skills ADD COLUMN source_url TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE skills ADD COLUMN tags_json TEXT NOT NULL DEFAULT '[]'`,
		`ALTER TABLE skills ADD COLUMN enabled INTEGER NOT NULL DEFAULT 1`,
		`ALTER TABLE skills ADD COLUMN checksum TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE import_batches ADD COLUMN next_start_at INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE import_batches ADD COLUMN limit_count INTEGER NOT NULL DEFAULT 100`,
		`ALTER TABLE task_attachments ADD COLUMN source TEXT NOT NULL DEFAULT 'issue'`,
		`ALTER TABLE workspaces ADD COLUMN workdir TEXT NOT NULL DEFAULT ''`,
		// Personal accounts were kept once per workspace; they are kept once
		// per platform server now. Keep the newest copy of each account and
		// drop the tokens of the others.
		`ALTER TABLE member_identities ADD COLUMN base_url TEXT NOT NULL DEFAULT ''`,
		`DROP INDEX IF EXISTS member_identities_key_idx`,
		`DELETE FROM member_identities WHERE id NOT IN (SELECT id FROM (SELECT id, ROW_NUMBER() OVER (PARTITION BY provider, base_url, external_id ORDER BY updated_at_ms DESC, id DESC) AS rn FROM member_identities) ranked WHERE rn = 1)`,
		`DELETE FROM credentials WHERE subject LIKE 'mid:%' AND subject NOT IN (SELECT credential_subject FROM member_identities)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS member_identities_account_idx ON member_identities(provider, base_url, external_id)`,
		// Session runs were recorded under the project's former name.
		`UPDATE runs SET provider = 'tandemesh' WHERE provider = 'orca'`,
		// Platform-cancelled tasks used to map to open; they are cancelled now.
		`UPDATE tasks SET status = 'cancelled' WHERE status = 'open' AND platform_state_group IN ('cancelled', 'canceled')`,
		// Attention: who is asked, and one notification per repeated event.
		`ALTER TABLE runs ADD COLUMN created_by TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE automations ADD COLUMN created_by TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE notifications ADD COLUMN user_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE notifications ADD COLUMN dedupe_key TEXT NOT NULL DEFAULT ''`,
		`CREATE UNIQUE INDEX IF NOT EXISTS notifications_dedupe_idx ON notifications(dedupe_key) WHERE dedupe_key != ''`,
		`CREATE INDEX IF NOT EXISTS notifications_open_link_idx ON notifications(link) WHERE dedupe_key != '' AND read_at_ms = 0`,
		`CREATE INDEX IF NOT EXISTS agent_questions_run_idx ON agent_questions(run_id, status)`,
		`CREATE INDEX IF NOT EXISTS approvals_run_idx ON approvals(run_id, status)`,
		`CREATE INDEX IF NOT EXISTS runs_session_idx ON runs(session_id, created_at_ms)`,
		`CREATE INDEX IF NOT EXISTS runs_task_idx ON runs(task_id, created_at_ms)`,
		// Resume: the agent session to continue, and the machine that has it.
		`ALTER TABLE runs ADD COLUMN backend_session_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE runs ADD COLUMN affinity_machine_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE runs ADD COLUMN affinity_until_ms INTEGER NOT NULL DEFAULT 0`,
		// Runs tried again after their agent's model failed.
		`ALTER TABLE runs ADD COLUMN retries INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE runs ADD COLUMN retry_at_ms INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE groups ADD COLUMN flow_json TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE groups ADD COLUMN own_flow_json TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE automations ADD COLUMN group_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE workspaces ADD COLUMN instructions TEXT NOT NULL DEFAULT ''`,
		// A stopped workspace is kept, out of sight, until it is restored or
		// deleted for good.
		`ALTER TABLE workspaces ADD COLUMN disabled_at_ms INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE tasks ADD COLUMN head_branch TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE tasks ADD COLUMN head_repo TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE tasks ADD COLUMN base_branch TEXT NOT NULL DEFAULT ''`,
		// The basic check a work item must pass before an agent starts on it.
		`ALTER TABLE automations ADD COLUMN skip_json TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE workspaces ADD COLUMN isolation_json TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE assignment_rules ADD COLUMN skip_json TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE git_jobs ADD COLUMN branch TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE session_messages ADD COLUMN tool_call_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE terminal_sessions ADD COLUMN name TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE agent_conversations ADD COLUMN isolated INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE agent_conversations ADD COLUMN created_by TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE guests ADD COLUMN unisolated INTEGER NOT NULL DEFAULT 0`,
		// Reopening a terminal: the agent CLI to continue, and how often it was.
		`ALTER TABLE terminal_sessions ADD COLUMN cli_json TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE terminal_sessions ADD COLUMN starts INTEGER NOT NULL DEFAULT 0`,
		// What the agent said came of a task run, and why.
		`ALTER TABLE runs ADD COLUMN outcome TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE runs ADD COLUMN outcome_reason TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE runs ADD COLUMN fragments_merged_at_ms INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE runs ADD COLUMN details_cleared_at_ms INTEGER NOT NULL DEFAULT 0`,
		// It counted jobs without a session as one session's.
		`DROP INDEX IF EXISTS git_jobs_session_pending_idx`,
		`UPDATE tasks SET execution_state = 'pending' WHERE status NOT IN ('done', 'cancelled') AND EXISTS (SELECT 1 FROM task_dependencies d JOIN tasks dep ON dep.id = d.depends_on WHERE d.task_id = tasks.id AND dep.status NOT IN ('done', 'cancelled'))`,
	} {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil && !isDuplicateColumn(err) {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	if err := s.migrateBindings(ctx); err != nil {
		return fmt.Errorf("migrate bindings: %w", err)
	}
	if err := s.moveRoutingAutomations(ctx); err != nil {
		return fmt.Errorf("move routing automations: %w", err)
	}
	if err := s.retitleAssistantChats(ctx); err != nil {
		return fmt.Errorf("retitle assistant chats: %w", err)
	}
	if err := s.retitleNotices(ctx); err != nil {
		return fmt.Errorf("retitle notices: %w", err)
	}
	if err := s.markHardRules(ctx); err != nil {
		return fmt.Errorf("mark hard rules: %w", err)
	}
	return s.pruneOrphanedConnectionRows(ctx)
}

// retitleAssistantChats names the assistant's chats that carry its own name,
// as every chat did before chats were named after their first message, so
// its history tells them apart. Chats without a message keep their title.
func (s *Store) retitleAssistantChats(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT s.id,
		COALESCE((SELECT r.prompt FROM runs r WHERE r.session_id = s.id ORDER BY r.created_at_ms LIMIT 1), '')
		FROM agent_sessions s
		WHERE s.title IN ('', 'Assistant', '助理', 'Agent session') AND s.agent_id IN (SELECT id FROM agents WHERE role = 'assistant')`)
	if err != nil {
		return err
	}
	titles := map[string]string{}
	for rows.Next() {
		var id, prompt string
		if err := rows.Scan(&id, &prompt); err != nil {
			_ = rows.Close()
			return err
		}
		if title := domain.TitleFromPrompt(prompt); title != "" {
			titles[id] = title
		}
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for id, title := range titles {
		// updated_at stays: renaming is not activity, and the history is ordered by it.
		if _, err := s.db.ExecContext(ctx, `UPDATE agent_sessions SET title = ? WHERE id = ?`, title, id); err != nil {
			return err
		}
	}
	return nil
}

// migrateBindings folds the legacy bindings table into automations. New
// databases never create the table, so this is a no-op there.
func (s *Store) migrateBindings(ctx context.Context) error {
	var probe int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM bindings LIMIT 1`).Scan(&probe)
	if err != nil && err != sql.ErrNoRows {
		return nil
	}
	_, copyErr := s.db.ExecContext(ctx, `INSERT INTO automations
		(id, workspace_id, name, schedule, provider, instance, trigger_kind, trigger_value,
		 writeback_json, state_map, connection_id, priority, agent_id, repo, base, prompt, enabled,
		 precheck, missed_grace_secs, session_id, reuse_session, last_status, last_error, created_at_ms)
		SELECT id, workspace_id, name, '', provider, instance, trigger_kind, trigger_value,
		 writeback_json, state_map, connection_id, priority, agent_id, '', 'main', '', enabled,
		 '', 0, '', 0, '', '', created_at_ms
		FROM bindings
		WHERE 1 = 1
		ON CONFLICT(id) DO NOTHING`)
	if copyErr != nil {
		return copyErr
	}
	for _, stmt := range []string{
		`ALTER TABLE runs RENAME COLUMN binding_id TO automation_id`,
		`ALTER TABLE webhook_deliveries RENAME COLUMN binding_id TO automation_id`,
		`DROP TABLE bindings`,
	} {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			msg := strings.ToLower(err.Error())
			if strings.Contains(msg, "no such column") || strings.Contains(msg, "does not exist") || strings.Contains(msg, "already exists") {
				continue
			}
			return err
		}
	}
	return nil
}

func isDuplicateColumn(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "duplicate column") || strings.Contains(msg, "already exists")
}

// splitStatements splits a SQL script on semicolons while ignoring line
// comments and quoted strings, so comments may contain punctuation.
func splitStatements(schema string) []string {
	var (
		out     []string
		current strings.Builder
		quoted  bool
	)
	flush := func() {
		stmt := strings.TrimSpace(current.String())
		for strings.HasPrefix(stmt, "--") {
			if idx := strings.IndexByte(stmt, '\n'); idx >= 0 {
				stmt = strings.TrimSpace(stmt[idx+1:])
			} else {
				stmt = ""
			}
		}
		if stmt != "" {
			out = append(out, stmt)
		}
		current.Reset()
	}
	for i := 0; i < len(schema); i++ {
		ch := schema[i]
		if quoted {
			current.WriteByte(ch)
			if ch == '\'' {
				quoted = false
			}
			continue
		}
		if ch == '\'' {
			quoted = true
			current.WriteByte(ch)
			continue
		}
		if ch == '-' && i+1 < len(schema) && schema[i+1] == '-' {
			for i < len(schema) && schema[i] != '\n' {
				current.WriteByte(schema[i])
				i++
			}
			if i < len(schema) {
				current.WriteByte('\n')
			}
			continue
		}
		if ch == ';' {
			flush()
			continue
		}
		current.WriteByte(ch)
	}
	flush()
	return out
}

// DB exposes the underlying handle for tests and advanced queries.
func (s *Store) DB() *sql.DB { return s.db }

func ms(t time.Time) int64 { return t.UTC().UnixMilli() }

func fromMS(v int64) time.Time { return time.UnixMilli(v).UTC() }

func fromNull(v sql.NullInt64) *time.Time {
	if !v.Valid {
		return nil
	}
	t := fromMS(v.Int64)
	return &t
}

// CreateRun inserts a new run in queued state.
func (s *Store) CreateRun(ctx context.Context, r *domain.Run) error {
	if r.AutomationID == "" {
		return insertRun(ctx, s.db, r)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	// Best-effort rollback after a failed insert or commit.
	defer func() { _ = tx.Rollback() }()
	if err := lockAutomationForRun(ctx, tx, r.AutomationID); err != nil {
		return err
	}
	if err := insertRun(ctx, tx, r); err != nil {
		return err
	}
	return tx.Commit()
}

// CreateRunForAutomationConnection inserts a run only if the automation still
// belongs to the connection that selected the event.
func (s *Store) CreateRunForAutomationConnection(ctx context.Context, r *domain.Run, expectedConnectionID string, checkConnection bool, claimKey, claimToken string) error {
	if !checkConnection && claimKey == "" {
		return s.CreateRun(ctx, r)
	}
	if checkConnection && r.AutomationID == "" {
		return fmt.Errorf("%w: run has no automation", ErrAutomationConnectionChanged)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	// Best-effort rollback after a failed insert or commit.
	defer func() { _ = tx.Rollback() }()
	if r.AutomationID != "" {
		if err := lockAutomationForRun(ctx, tx, r.AutomationID); err != nil {
			return err
		}
	}
	if err := verifyAutomationConnection(ctx, tx, r.AutomationID, expectedConnectionID, checkConnection); err != nil {
		return err
	}
	if err := acceptAutomationClaim(ctx, tx, claimKey, claimToken, r.ID); err != nil {
		return err
	}
	if err := insertRun(ctx, tx, r); err != nil {
		return err
	}
	return tx.Commit()
}

// lockAutomationForRun takes the automation row lock in a run-creation
// transaction so binding takeover can exclude concurrent run insertion.
func lockAutomationForRun(ctx context.Context, tx *sql.Tx, automationID string) error {
	if automationID == "" {
		return nil
	}
	_, err := tx.ExecContext(ctx, `UPDATE automations SET connection_inferred = connection_inferred WHERE id = ?`, automationID)
	return err
}

// lockWorkspaceScope serializes binding changes with inferred automation
// saves in one workspace, including first-time binding creation where no
// binding row exists yet to lock.
func lockWorkspaceScope(ctx context.Context, tx *sql.Tx, workspaceID string) error {
	if workspaceID == "" {
		workspaceID = "ws_default"
	}
	_, err := tx.ExecContext(ctx, `UPDATE workspaces SET name = name WHERE id = ?`, workspaceID)
	return err
}

// ErrAutomationConnectionChanged rejects admission of an event selected for an
// automation that a binding takeover has since moved to another connection.
var ErrAutomationConnectionChanged = errors.New("automation connection changed before run admission")

// ErrAutomationClaimLost rejects admission when another claimant replaced the
// revision claim (for example after this claimant's lease expired).
var ErrAutomationClaimLost = errors.New("automation claim was replaced before admission")

func acceptAutomationClaim(ctx context.Context, tx *sql.Tx, key, token, runID string) error {
	if key == "" {
		return nil
	}
	res, err := tx.ExecContext(ctx, `UPDATE idempotency SET run_id = ? WHERE key = ? AND run_id = ?`, runID, key, token)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return fmt.Errorf("%w: %s", ErrAutomationClaimLost, key)
	}
	return nil
}

func verifyAutomationConnection(ctx context.Context, tx *sql.Tx, automationID, expectedConnectionID string, checkConnection bool) error {
	if !checkConnection {
		return nil
	}
	var current string
	err := tx.QueryRowContext(ctx, `SELECT connection_id FROM automations WHERE id = ?`, automationID).Scan(&current)
	if err == sql.ErrNoRows {
		return fmt.Errorf("%w: %s", ErrAutomationConnectionChanged, automationID)
	}
	if err != nil {
		return err
	}
	if current != expectedConnectionID {
		return fmt.Errorf("%w: %s", ErrAutomationConnectionChanged, automationID)
	}
	return nil
}

type sqlExecer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

type sqlQueryExecer interface {
	sqlExecer
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func insertRun(ctx context.Context, exec sqlExecer, r *domain.Run) error {
	if r.Status == "" {
		r.Status = domain.RunQueued
	}
	if r.WorkspaceID == "" {
		r.WorkspaceID = "ws_default"
	}
	snap, err := json.Marshal(r.Snapshot)
	if err != nil {
		return err
	}
	_, err = exec.ExecContext(ctx, `
INSERT INTO runs (id, workspace_id, provider, instance, work_type, work_id, work_url, work_revision,
snapshot_json, automation_id, agent_id, status, priority, attempt, fence, repo, base, branch, prompt, created_at_ms,
variant_of, variant_label, task_id, role, session_id, created_by)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		r.ID, r.WorkspaceID, r.Work.Provider, r.Work.Instance, r.Work.Type, r.Work.ID, r.Work.URL, r.Work.Revision,
		string(snap), r.AutomationID, r.AgentID, string(r.Status), r.Priority, r.Attempt, r.Fence,
		r.Repo, r.Base, r.Branch, r.Prompt, ms(r.CreatedAt), r.VariantOf, r.VariantLabel, r.TaskID, r.Role, r.SessionID, r.CreatedBy)
	if err != nil {
		return fmt.Errorf("insert run: %w", err)
	}
	return nil
}

const runColumns = `id, workspace_id, provider, instance, work_type, work_id, work_url, work_revision, snapshot_json,
	automation_id, agent_id, machine_id, status, priority, attempt, fence, repo, base, branch, prompt,
	error_code, error_message, created_at_ms, started_at_ms, ended_at_ms, lease_expires_ms,
	variant_of, variant_label, task_id, role, session_id,
	input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, cost_usd, usage_estimated, model,
	created_by, backend_session_id, affinity_machine_id, affinity_until_ms, retries, retry_at_ms, outcome, outcome_reason, details_cleared_at_ms, ` + runAttention

func scanRun(sc interface{ Scan(...any) error }) (*domain.Run, error) {
	var (
		r       domain.Run
		snap    string
		status  string
		created int64
		started sql.NullInt64
		ended   sql.NullInt64
		lease   sql.NullInt64
		// attention is "reason|ref|since_ms", or "" when nothing waits.
		attention string
		affinity  int64
		retryAt   int64
		cleared   int64
	)
	err := sc.Scan(&r.ID, &r.WorkspaceID, &r.Work.Provider, &r.Work.Instance, &r.Work.Type, &r.Work.ID,
		&r.Work.URL, &r.Work.Revision, &snap, &r.AutomationID, &r.AgentID, &r.MachineID, &status,
		&r.Priority, &r.Attempt, &r.Fence, &r.Repo, &r.Base, &r.Branch, &r.Prompt,
		&r.ErrorCode, &r.ErrorMessage, &created, &started, &ended, &lease,
		&r.VariantOf, &r.VariantLabel, &r.TaskID, &r.Role, &r.SessionID,
		&r.InputTokens, &r.OutputTokens, &r.CacheReadTokens, &r.CacheWriteTokens, &r.CostUSD, &r.UsageEstimated, &r.Model,
		&r.CreatedBy, &r.BackendSessionID, &r.AffinityMachineID, &affinity, &r.Retries, &retryAt, &r.Outcome, &r.OutcomeReason, &cleared, &attention)
	if err != nil {
		return nil, err
	}
	r.Attention = parseAttention(attention)
	_ = json.Unmarshal([]byte(snap), &r.Snapshot)
	r.Status = domain.RunStatus(status)
	r.CreatedAt = fromMS(created)
	r.StartedAt = fromNull(started)
	r.EndedAt = fromNull(ended)
	r.LeaseExpiresAt = fromNull(lease)
	if affinity > 0 {
		t := fromMS(affinity)
		r.AffinityUntil = &t
	}
	if retryAt > 0 && r.Status == domain.RunQueued {
		t := fromMS(retryAt)
		r.RetryAt = &t
	}
	if cleared > 0 {
		t := fromMS(cleared)
		r.DetailsClearedAt = &t
	}
	return &r, nil
}

// TaskID derives a stable id for an external work item.
func TaskID(work domain.WorkRef) string {
	sum := sha256.Sum256([]byte(work.Provider + "|" + work.Instance + "|" + work.Type + "|" + work.ID))
	return "task_" + hex.EncodeToString(sum[:])[:24]
}

// EnsureTask upserts the projection of an external work item.
func (s *Store) EnsureTask(ctx context.Context, work domain.WorkRef, snap domain.Snapshot) (*domain.Task, error) {
	return s.EnsureTaskIn(ctx, "ws_default", work, snap)
}

// EnsureTaskIn upserts a task projection inside a workspace.
func (s *Store) EnsureTaskIn(ctx context.Context, workspaceID string, work domain.WorkRef, snap domain.Snapshot) (*domain.Task, error) {
	task, _, err := s.EnsureTaskInWithMarker(ctx, workspaceID, work, snap, "")
	return task, err
}

// EnsureTaskInWithMarker creates or updates a synced task. When this call
// creates the task, markerKey (if set) is claimed in the same transaction, so
// a failed marker write cannot leave a task that a later poll misclassifies as
// previously seen. It reports whether this call created the task.
func (s *Store) EnsureTaskInWithMarker(ctx context.Context, workspaceID string, work domain.WorkRef, snap domain.Snapshot, markerKey string) (*domain.Task, bool, error) {
	if workspaceID == "" {
		workspaceID = "ws_default"
	}
	id := TaskID(work)
	labels, _ := json.Marshal(snap.Labels)
	now := time.Now().UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, false, err
	}
	// Best-effort rollback after a failed statement or commit.
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `INSERT INTO tasks
(id, workspace_id, provider, instance, work_type, work_id, url, revision, title, body, labels, author, assignee, status, platform_state, platform_state_group,
created_at_ms, updated_at_ms, synced_at_ms)
VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(provider, instance, work_type, work_id) DO NOTHING`,
		id, workspaceID, work.Provider, work.Instance, work.Type, work.ID, work.URL, work.Revision,
		snap.Title, snap.Body, string(labels), snap.Author, snap.Assignee, domain.TaskOpen, snap.Status, snap.StatusGroup,
		ms(now), ms(now), ms(now))
	if err != nil {
		return nil, false, err
	}
	n, _ := res.RowsAffected()
	created := n == 1
	if created {
		if markerKey != "" {
			if _, err := tx.ExecContext(ctx, `INSERT INTO idempotency (key, run_id, created_ms) VALUES (?,?,?)
				ON CONFLICT DO NOTHING`, markerKey, work.Revision, ms(now)); err != nil {
				return nil, false, err
			}
		}
	} else {
		var oldAssignee string
		if err := tx.QueryRowContext(ctx, `SELECT assignee FROM tasks WHERE id = ?`, id).Scan(&oldAssignee); err != nil {
			return nil, false, fmt.Errorf("read assignee: %w", err)
		}
		// The platform reassigned it: say so on the task, once per change.
		if oldAssignee != snap.Assignee {
			if err := addPlatformAssigneeTx(ctx, tx, id, work.Provider, snap.Assignee); err != nil {
				return nil, false, err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE tasks SET
			url = ?, revision = ?, title = ?, body = ?, labels = ?, author = ?, assignee = ?,
			platform_state = ?, platform_state_group = ?, updated_at_ms = ?, synced_at_ms = ?
			WHERE provider = ? AND instance = ? AND work_type = ? AND work_id = ?`,
			work.URL, work.Revision, snap.Title, snap.Body, string(labels), snap.Author, snap.Assignee,
			snap.Status, snap.StatusGroup, ms(now), ms(now),
			work.Provider, work.Instance, work.Type, work.ID); err != nil {
			return nil, false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	task, err := s.GetTask(ctx, id)
	return task, created, err
}

// SetTaskBranches records which branch a pull request's task is on, and the
// one it goes into.
func (s *Store) SetTaskBranches(ctx context.Context, id, head, headRepo, base string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE tasks SET head_branch = ?, head_repo = ?, base_branch = ? WHERE id = ?`, head, headRepo, base, id)
	return err
}

// SetTaskPlatformState records the external state and optionally maps local status.
func (s *Store) SetTaskPlatformState(ctx context.Context, id, state, group, localStatus string) error {
	now := ms(time.Now())
	if localStatus == "" {
		_, err := s.db.ExecContext(ctx, `UPDATE tasks SET platform_state = ?, platform_state_group = ?, updated_at_ms = ? WHERE id = ?`, state, group, now, id)
		return err
	}
	_, err := s.db.ExecContext(ctx, `UPDATE tasks SET platform_state = ?, platform_state_group = ?, status = ?, updated_at_ms = ? WHERE id = ?`, state, group, localStatus, now, id)
	return err
}

// SetTaskIteration assigns a task to an iteration (empty clears it).
func (s *Store) SetTaskIteration(ctx context.Context, id, iterationID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE tasks SET iteration_id = ?, updated_at_ms = ? WHERE id = ?`,
		iterationID, ms(time.Now()), id)
	return err
}

// SetTaskOrigin marks a task as local or external.
func (s *Store) SetTaskOrigin(ctx context.Context, id, origin string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE tasks SET origin = ?, updated_at_ms = ? WHERE id = ?`, origin, ms(time.Now()), id)
	return err
}

// SetTaskMemberAssignee assigns a workspace member and clears agent/group assignments.
func (s *Store) SetTaskMemberAssignee(ctx context.Context, id, memberID, login string, by AssignedBy) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	// Best-effort rollback after a failed statement or commit.
	defer func() { _ = tx.Rollback() }()
	var oldMember string
	if err := tx.QueryRowContext(ctx, `SELECT assignee_member_id FROM tasks WHERE id = ?`, id).Scan(&oldMember); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return fmt.Errorf("read assignee: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE tasks SET assignee_member_id = ?, assignee = ?, assignee_agent_id = '', assignee_group_id = '', updated_at_ms = ? WHERE id = ?`,
		memberID, login, ms(time.Now()), id); err != nil {
		return err
	}
	if oldMember != memberID {
		if err := addTaskEventTx(ctx, tx, id, by.Actor, "task.assignee", assigneePayload(map[string]any{
			"memberId": memberID, "assignee": login,
		}, by)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SetTaskAssigneeGroup assigns a group and clears any agent assignment.
func (s *Store) SetTaskAssigneeGroup(ctx context.Context, id, groupID string, by AssignedBy) error {
	return s.assignTask(ctx, id, "", groupID, by)
}

// SetTaskAssignee records the agent responsible for a task (empty clears it).
func (s *Store) SetTaskAssignee(ctx context.Context, id, agentID string, by AssignedBy) error {
	return s.assignTask(ctx, id, agentID, "", by)
}

func (s *Store) assignTask(ctx context.Context, id, agentID, groupID string, by AssignedBy) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	// Best-effort rollback after a failed statement or commit.
	defer func() { _ = tx.Rollback() }()
	if err := assignTaskTx(ctx, tx, id, agentID, groupID, by); err != nil {
		return err
	}
	return tx.Commit()
}

// SetTaskStatus updates the local projection status. The source system may
// overwrite it on the next sync.
func (s *Store) SetTaskStatus(ctx context.Context, id, status string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE tasks SET status = ?, updated_at_ms = ? WHERE id = ?`,
		status, ms(time.Now()), id)
	return err
}

// SetTaskExecutionState updates the dispatch/DAG state without touching local status.
func (s *Store) SetTaskExecutionState(ctx context.Context, id, state string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE tasks SET execution_state = ?, updated_at_ms = ? WHERE id = ?`,
		state, ms(time.Now()), id)
	return err
}

// taskSelect reads what scanTask scans.
const taskSelect = `SELECT id, workspace_id, provider, instance, work_type, work_id, url, revision, head_branch, head_repo, base_branch,
		title, body, labels, author, assignee, assignee_agent_id, assignee_group_id, assignee_member_id, origin, status, platform_state, platform_state_group, execution_state, created_at_ms, updated_at_ms, synced_at_ms,
		inbox_state, inbox_read_at_ms, iteration_id, done_at_ms, parent_id, auto_dispatched_at_ms,
		(SELECT COUNT(*) FROM runs WHERE runs.task_id = tasks.id),
		(SELECT COUNT(*) FROM runs WHERE runs.task_id = tasks.id AND runs.status IN ('queued','leased','preparing','running','waiting_approval','finalizing')),
		(SELECT COUNT(*) FROM runs WHERE runs.task_id = tasks.id AND runs.status = 'failed'),
		(SELECT COUNT(*) FROM runs WHERE runs.task_id = tasks.id AND runs.status = 'succeeded'),
		(SELECT status FROM runs WHERE runs.task_id = tasks.id AND runs.status IN ('succeeded','failed','cancelled') ORDER BY COALESCE(ended_at_ms, created_at_ms) DESC LIMIT 1),
		(SELECT agent_id FROM runs WHERE runs.task_id = tasks.id AND runs.status IN ('queued','leased','preparing','running','waiting_approval') ORDER BY started_at_ms DESC LIMIT 1),
		(SELECT COUNT(*) FROM task_comments WHERE task_comments.task_id = tasks.id),
		(SELECT body FROM task_comments WHERE task_comments.task_id = tasks.id ORDER BY created_at_ms DESC LIMIT 1),
		(SELECT author FROM task_comments WHERE task_comments.task_id = tasks.id ORDER BY created_at_ms DESC LIMIT 1),
		` + taskExecution + `
		FROM tasks`

// GetTask returns one task projection or nil.
func (s *Store) GetTask(ctx context.Context, id string) (*domain.Task, error) {
	row := s.db.QueryRowContext(ctx, taskSelect+" WHERE id = ?", id)
	t, err := scanTask(row)
	if err != nil || t == nil {
		return t, err
	}
	return t, s.locateExecutions(ctx, []*domain.Task{t})
}

// TaskFilter narrows a task list.
type TaskFilter struct {
	Workspace string
	Status    string
	Provider  string
	Type      string
	Instance  string
	Label     string
	Agent     string
	// Inbox keeps tasks in this inbox state for InboxUser.
	Inbox     string
	InboxUser string
	Assignee  string
	// AssigneeAgent and AssigneeGroup keep tasks assigned to this agent or
	// group in Tandemesh; Agent keeps tasks an agent has run on.
	AssigneeAgent string
	AssigneeGroup string
	// Member keeps tasks assigned to this member: locally, or on the
	// platform through one of the member's linked or mapped accounts.
	Member string
	// Execution keeps tasks whose execution is in this state.
	Execution  string
	Iteration  string
	Parent     string
	Query      string
	Unassigned bool
	// Workspaces, when not nil, keeps tasks in these workspaces only; an
	// empty list matches nothing.
	Workspaces []string
	Limit      int
	// Cursor continues from a previous page's next cursor.
	Cursor string
}

// ListTasks returns one page of task projections, most recently updated
// first.
func (s *Store) ListTasks(ctx context.Context, filter TaskFilter) ([]*domain.Task, error) {
	tasks, _, err := s.PageTasks(ctx, filter)
	return tasks, err
}

// AllTasks returns every task the filter matches, page by page, for
// callers that must not miss older tasks (linking commits and pull
// requests, iteration totals).
func (s *Store) AllTasks(ctx context.Context, filter TaskFilter) ([]*domain.Task, error) {
	var out []*domain.Task
	filter.Limit = 200
	filter.Cursor = ""
	for {
		page, next, err := s.PageTasks(ctx, filter)
		if err != nil {
			return nil, err
		}
		out = append(out, page...)
		if next == "" {
			return out, nil
		}
		filter.Cursor = next
	}
}

// PageTasks returns one page of tasks and the cursor of the next page, ""
// on the last one.
func (s *Store) PageTasks(ctx context.Context, filter TaskFilter) ([]*domain.Task, string, error) {
	q := taskSelect
	where, args := taskWhere(filter)
	order, limit, err := Page{Limit: filter.Limit, Cursor: filter.Cursor}.keyset("updated_at_ms", "id", 100, 200, &where, &args)
	if err != nil {
		return nil, "", err
	}
	q += " WHERE " + strings.Join(where, " AND ") + order

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, "", fmt.Errorf("list tasks: %w", err)
	}
	defer rows.Close()
	var out []*domain.Task
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, "", err
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	_ = rows.Close() // SQLite has one connection, which the next query needs.
	out, next := paged(out, limit, func(t *domain.Task) (int64, string) { return ms(t.UpdatedAt), t.ID })
	return out, next, s.locateExecutions(ctx, out)
}

// taskInboxState is a task's inbox state for one user (the first
// argument): a task the user never moved is in their inbox.
const taskInboxState = `COALESCE((SELECT ti.state FROM task_inbox ti WHERE ti.task_id = tasks.id AND ti.user_id = ?), 'inbox')`

// taskWhere returns the conditions a task filter applies, shared by
// listing and counting.
func taskWhere(filter TaskFilter) ([]string, []any) {
	// Tasks kept only for their execution history after their project was
	// unbound stay out of lists; they are still reachable by id.
	where := []string{"platform_state != '" + domain.PlatformStateUnbound + "'"}
	var args []any
	if filter.Unassigned {
		// No one has it: no one on the platform, no member, agent or group.
		where = append(where, "(assignee_agent_id = '' AND assignee_group_id = '' AND assignee_member_id = '' AND assignee = '')")
	}
	if filter.AssigneeAgent != "" {
		where = append(where, "assignee_agent_id = ?")
		args = append(args, filter.AssigneeAgent)
	}
	if filter.AssigneeGroup != "" {
		where = append(where, "assignee_group_id = ?")
		args = append(args, filter.AssigneeGroup)
	}
	if filter.Workspace != "" {
		where = append(where, "workspace_id = ?")
		args = append(args, filter.Workspace)
	}
	if filter.Workspaces != nil {
		where = append(where, inClause("workspace_id", filter.Workspaces, &args))
	}
	if filter.Member != "" {
		where = append(where, `(assignee_member_id = ?
			OR EXISTS (SELECT 1 FROM member_identities mi WHERE mi.member_id = ?
				AND mi.provider = tasks.provider AND tasks.assignee != '' AND (mi.login = tasks.assignee OR mi.external_id = tasks.assignee))
			OR EXISTS (SELECT 1 FROM external_identities ei WHERE ei.member_id = ? AND ei.workspace_id = tasks.workspace_id
				AND ei.provider = tasks.provider AND tasks.assignee != '' AND ei.external_id = tasks.assignee))`)
		args = append(args, filter.Member, filter.Member, filter.Member)
	}
	switch filter.Status {
	case "":
	case "active":
		where = append(where, "status NOT IN ('done', 'cancelled')")
	default:
		where = append(where, "status = ?")
		args = append(args, filter.Status)
	}
	if filter.Provider != "" {
		where = append(where, "provider = ?")
		args = append(args, filter.Provider)
	}
	if filter.Type != "" {
		where = append(where, "work_type = ?")
		args = append(args, filter.Type)
	}
	if filter.Instance != "" {
		where = append(where, "instance = ?")
		args = append(args, filter.Instance)
	}
	if filter.Label != "" {
		where = append(where, "labels LIKE ?")
		args = append(args, "%\""+filter.Label+"\"%")
	}
	if filter.Agent != "" {
		where = append(where, "EXISTS (SELECT 1 FROM runs WHERE runs.task_id = tasks.id AND runs.agent_id = ?)")
		args = append(args, filter.Agent)
	}
	if filter.Execution != "" {
		where = append(where, taskExecution+" LIKE ?")
		args = append(args, filter.Execution+"|%")
	}
	if filter.Inbox != "" {
		where = append(where, taskInboxState+" = ?")
		args = append(args, filter.InboxUser, filter.Inbox)
	}
	if filter.Assignee != "" {
		where = append(where, "assignee = ?")
		args = append(args, filter.Assignee)
	}
	if filter.Iteration != "" {
		where = append(where, "iteration_id = ?")
		args = append(args, filter.Iteration)
	}
	if filter.Parent != "" {
		where = append(where, "parent_id = ?")
		args = append(args, filter.Parent)
	}
	if filter.Query != "" {
		where = append(where, "(title LIKE ? OR body LIKE ? OR work_id LIKE ?)")
		like := "%" + filter.Query + "%"
		args = append(args, like, like, like)
	}
	return where, args
}

// TaskInboxCounts counts the tasks a filter matches in each of the user's
// inbox states, and those in the inbox the user has not read.
func (s *Store) TaskInboxCounts(ctx context.Context, filter TaskFilter, user string) (map[string]int, int, error) {
	filter.Inbox = ""
	where, args := taskWhere(filter)
	q := `SELECT COALESCE(ti.state, 'inbox'), COUNT(*),
		SUM(CASE WHEN COALESCE(ti.state, 'inbox') = 'inbox' AND ti.read_at_ms IS NULL THEN 1 ELSE 0 END)
		FROM tasks LEFT JOIN task_inbox ti ON ti.task_id = tasks.id AND ti.user_id = ?
		WHERE ` + strings.Join(where, " AND ") + ` GROUP BY COALESCE(ti.state, 'inbox')`
	rows, err := s.db.QueryContext(ctx, q, append([]any{user}, args...)...)
	if err != nil {
		return nil, 0, fmt.Errorf("count task inbox: %w", err)
	}
	defer rows.Close()
	counts := map[string]int{"inbox": 0, "later": 0, "cleared": 0}
	unread := 0
	for rows.Next() {
		var (
			state    string
			n        int
			unreadIn sql.NullInt64
		)
		if err := rows.Scan(&state, &n, &unreadIn); err != nil {
			return nil, 0, err
		}
		counts[state] = n
		unread += int(unreadIn.Int64)
	}
	return counts, unread, rows.Err()
}

// ListRunsByTask returns every run started for a task.
func (s *Store) ListRunsByTask(ctx context.Context, taskID string) ([]*domain.Run, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+runColumns+` FROM runs WHERE task_id = ?
		ORDER BY created_at_ms ASC`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Run
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// AddTaskNote stores a local instruction for the agents working a task.
func (s *Store) AddTaskNote(ctx context.Context, n *domain.TaskNote) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO task_notes (id, task_id, author, body, created_at_ms)
		VALUES (?,?,?,?,?)`, n.ID, n.TaskID, n.Author, n.Body, ms(n.CreatedAt))
	return err
}

// ListTaskNotes returns notes in creation order.
func (s *Store) ListTaskNotes(ctx context.Context, taskID string) ([]*domain.TaskNote, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, task_id, author, body, created_at_ms
		FROM task_notes WHERE task_id = ? ORDER BY created_at_ms ASC`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.TaskNote
	for rows.Next() {
		var (
			n       domain.TaskNote
			created int64
		)
		if err := rows.Scan(&n.ID, &n.TaskID, &n.Author, &n.Body, &created); err != nil {
			return nil, err
		}
		n.CreatedAt = fromMS(created)
		out = append(out, &n)
	}
	return out, rows.Err()
}

// ListWorkspaces returns all local workspaces.
func (s *Store) ListWorkspaces(ctx context.Context) ([]*domain.Workspace, error) {
	return s.listWorkspaces(ctx, false)
}

// ListDisabledWorkspaces returns the stopped workspaces, waiting to be
// restored or deleted for good.
func (s *Store) ListDisabledWorkspaces(ctx context.Context) ([]*domain.Workspace, error) {
	return s.listWorkspaces(ctx, true)
}

func (s *Store) listWorkspaces(ctx context.Context, disabled bool) ([]*domain.Workspace, error) {
	where := `disabled_at_ms = 0`
	if disabled {
		where = `disabled_at_ms > 0`
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, slug, workdir, instructions, isolation_json, created_at_ms, disabled_at_ms FROM workspaces WHERE `+where+` ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Workspace
	for rows.Next() {
		var (
			w                 domain.Workspace
			isolation         string
			created, disabled int64
		)
		if err := rows.Scan(&w.ID, &w.Name, &w.Slug, &w.Workdir, &w.Instructions, &isolation, &created, &disabled); err != nil {
			return nil, err
		}
		if w.Isolation, err = decodeIsolation(isolation); err != nil {
			return nil, fmt.Errorf("workspace %s: %w", w.ID, err)
		}
		w.CreatedAt = fromMS(created)
		w.DisabledAt = optionalMS(disabled)
		out = append(out, &w)
	}
	return out, rows.Err()
}

// CreateWorkspace inserts a local workspace.
func (s *Store) CreateWorkspace(ctx context.Context, w *domain.Workspace) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO workspaces (id, name, slug, created_at_ms)
		VALUES (?,?,?,?)`, w.ID, w.Name, w.Slug, ms(time.Now()))
	return err
}

// GetWorkspace returns one workspace or nil.
func (s *Store) GetWorkspace(ctx context.Context, id string) (*domain.Workspace, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, name, slug, workdir, instructions, isolation_json, created_at_ms, disabled_at_ms FROM workspaces WHERE id = ?`, id)
	var (
		w                 domain.Workspace
		isolation         string
		created, disabled int64
	)
	err := row.Scan(&w.ID, &w.Name, &w.Slug, &w.Workdir, &w.Instructions, &isolation, &created, &disabled)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if w.Isolation, err = decodeIsolation(isolation); err != nil {
		return nil, fmt.Errorf("workspace %s: %w", w.ID, err)
	}
	w.CreatedAt = fromMS(created)
	w.DisabledAt = optionalMS(disabled)
	return &w, nil
}

// UpdateWorkspaceName renames a workspace and returns the updated row.
func (s *Store) UpdateWorkspaceName(ctx context.Context, id, name string) (*domain.Workspace, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE workspaces SET name = ? WHERE id = ?`, name, id)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, nil
	}
	return s.GetWorkspace(ctx, id)
}

// SetWorkspaceWorkdir sets the directory task runs start in; empty clears it.
func (s *Store) SetWorkspaceWorkdir(ctx context.Context, id, workdir string) (*domain.Workspace, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE workspaces SET workdir = ? WHERE id = ?`, workdir, id)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, nil
	}
	return s.GetWorkspace(ctx, id)
}

// SetWorkspaceInstructions replaces what every agent in the workspace reads.
func (s *Store) SetWorkspaceInstructions(ctx context.Context, id, instructions string) (*domain.Workspace, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE workspaces SET instructions = ? WHERE id = ?`, instructions, id)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, nil
	}
	return s.GetWorkspace(ctx, id)
}

// SetWorkspaceIsolation turns isolated runs on, or off with nil.
func (s *Store) SetWorkspaceIsolation(ctx context.Context, id string, isolation *domain.Isolation) (*domain.Workspace, error) {
	raw := ""
	if isolation != nil {
		b, err := json.Marshal(isolation)
		if err != nil {
			return nil, err
		}
		raw = string(b)
	}
	res, err := s.db.ExecContext(ctx, `UPDATE workspaces SET isolation_json = ? WHERE id = ?`, raw, id)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, nil
	}
	return s.GetWorkspace(ctx, id)
}

// decodeIsolation fails on what it cannot read: taking it for "off" would
// run agents without the walls their workspace asks for.
func decodeIsolation(raw string) (*domain.Isolation, error) {
	if raw == "" {
		return nil, nil
	}
	var out domain.Isolation
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, fmt.Errorf("read isolation: %w", err)
	}
	return &out, nil
}

// ListGroups returns groups in a workspace.
func (s *Store) ListGroups(ctx context.Context, workspaceID string) ([]*domain.Group, error) {
	q := `SELECT id, workspace_id, name, description, flow_json, own_flow_json, created_at_ms FROM groups`
	var args []any
	if workspaceID != "" {
		q += " WHERE workspace_id = ?"
		args = append(args, workspaceID)
	}
	q += " ORDER BY created_at_ms"
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Group
	for rows.Next() {
		var (
			g         domain.Group
			flow, own string
			created   int64
		)
		if err := rows.Scan(&g.ID, &g.WorkspaceID, &g.Name, &g.Description, &flow, &own, &created); err != nil {
			return nil, err
		}
		g.CreatedAt = fromMS(created)
		g.Flow = groupFlowOf(flow)
		g.OwnFlow = ownFlowOf(own)
		out = append(out, &g)
	}
	return out, rows.Err()
}

// GetGroup returns one group or nil.
func (s *Store) GetGroup(ctx context.Context, id string) (*domain.Group, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, name, description, flow_json, own_flow_json, created_at_ms
		FROM groups WHERE id = ?`, id)
	var (
		g         domain.Group
		flow, own string
		created   int64
	)
	err := row.Scan(&g.ID, &g.WorkspaceID, &g.Name, &g.Description, &flow, &own, &created)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	g.CreatedAt = fromMS(created)
	g.Flow = groupFlowOf(flow)
	g.OwnFlow = ownFlowOf(own)
	return &g, nil
}

// CreateGroup inserts a group.
func (s *Store) CreateGroup(ctx context.Context, g *domain.Group) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO groups (id, workspace_id, name, description, created_at_ms)
		VALUES (?,?,?,?,?)`, g.ID, g.WorkspaceID, g.Name, g.Description, ms(time.Now()))
	return err
}

// ListGroupMembers returns members of a group.
func (s *Store) ListGroupMembers(ctx context.Context, groupID string) ([]*domain.GroupMember, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT group_id, agent_id, role, duty FROM group_members WHERE group_id = ? ORDER BY agent_id`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.GroupMember
	for rows.Next() {
		var m domain.GroupMember
		if err := rows.Scan(&m.GroupID, &m.AgentID, &m.Role, &m.Duty); err != nil {
			return nil, err
		}
		out = append(out, &m)
	}
	return out, rows.Err()
}

func scanTask(sc interface{ Scan(...any) error }) (*domain.Task, error) {
	var (
		t                        domain.Task
		labels                   string
		created, updated, synced int64
		readAt                   sql.NullInt64
		doneAt                   sql.NullInt64
		autoDispatched           sql.NullInt64
		activeAgent              sql.NullString
		lastComment              sql.NullString
		lastCommentBy            sql.NullString
		lastFinished             sql.NullString
		execution                string
	)
	err := sc.Scan(&t.ID, &t.WorkspaceID, &t.Provider, &t.Instance, &t.WorkType, &t.WorkID, &t.URL, &t.Revision, &t.HeadBranch, &t.HeadRepo, &t.BaseBranch,
		&t.Title, &t.Body, &labels, &t.Author, &t.Assignee, &t.AssigneeAgentID, &t.AssigneeGroupID, &t.AssigneeMemberID, &t.Origin, &t.Status, &t.PlatformState, &t.PlatformStateGroup, &t.ExecutionState, &created, &updated, &synced,
		&t.InboxState, &readAt, &t.IterationID, &doneAt, &t.ParentID, &autoDispatched,
		&t.RunCount, &t.ActiveRuns, &t.FailedRuns, &t.Succeeded, &lastFinished,
		&activeAgent, &t.CommentCount, &lastComment, &lastCommentBy, &execution)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// The latest outcome counts: a run that failed and was tried again, or a
	// group that recovered, should not keep the task from being closed.
	t.ReadyToClose = t.ActiveRuns == 0 && domain.RunStatus(lastFinished.String) == domain.RunSucceeded
	_ = json.Unmarshal([]byte(labels), &t.Labels)
	// Tasks saved without labels hold null; clients read the list as a list.
	if t.Labels == nil {
		t.Labels = []string{}
	}
	t.CreatedAt = fromMS(created)
	t.UpdatedAt = fromMS(updated)
	t.SyncedAt = fromMS(synced)
	t.InboxReadAt = fromNull(readAt)
	t.DoneAt = fromNull(doneAt)
	t.AutoDispatchedAt = fromNull(autoDispatched)
	t.Execution = parseExecution(execution)
	if activeAgent.Valid {
		t.ActiveAgentID = activeAgent.String
	}
	if lastComment.Valid {
		t.LastComment = lastComment.String
	}
	if lastCommentBy.Valid {
		t.LastCommentBy = lastCommentBy.String
	}
	return &t, nil
}

// GetRun returns one run.
func (s *Store) GetRun(ctx context.Context, id string) (*domain.Run, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+runColumns+` FROM runs WHERE id = ?`, id)
	r, err := scanRun(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return r, err
}

// RunStatusActive filters a run listing to runs not yet finished: queued,
// on a machine, or waiting for approval.
const RunStatusActive = "active"

// RunFilter narrows a run listing. Workspaces, when not nil, keeps runs in
// these workspaces only.
type RunFilter struct {
	Workspaces []string
	Status     string
	// Attention keeps runs waiting on a person.
	Attention bool
	// ExcludeRole drops runs of agents with this role: the assistant's runs
	// belong to its chats, not to the run history.
	ExcludeRole string
}

// PageRuns returns one page of runs, newest first, for people browsing
// history; the scheduler uses ListRuns and ListActiveRuns instead.
func (s *Store) PageRuns(ctx context.Context, f RunFilter, p Page) ([]*domain.Run, string, error) {
	where := []string{"1 = 1"}
	args := []any{}
	if f.Workspaces != nil {
		where = append(where, inClause("workspace_id", f.Workspaces, &args))
	}
	switch f.Status {
	case "":
	case RunStatusActive:
		where = append(where, "status IN "+activeRunStates)
	default:
		where = append(where, "status = ?")
		args = append(args, f.Status)
	}
	if f.Attention {
		where = append(where, runAttention+" != ''")
	}
	if f.ExcludeRole != "" {
		where = append(where, "agent_id NOT IN (SELECT id FROM agents WHERE role = ?)")
		args = append(args, f.ExcludeRole)
	}
	order, limit, err := p.keyset("created_at_ms", "id", 100, 500, &where, &args)
	if err != nil {
		return nil, "", err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+runColumns+` FROM runs WHERE `+strings.Join(where, " AND ")+order, args...)
	if err != nil {
		return nil, "", fmt.Errorf("list runs: %w", err)
	}
	defer rows.Close()
	var out []*domain.Run
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, "", err
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	out, next := paged(out, limit, func(r *domain.Run) (int64, string) { return ms(r.CreatedAt), r.ID })
	return out, next, nil
}

// ListActiveRuns returns every run holding a machine or a session slot,
// however many finished runs came before them.
func (s *Store) ListActiveRuns(ctx context.Context) ([]*domain.Run, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+runColumns+` FROM runs WHERE status IN (?,?,?,?)`,
		string(domain.RunLeased), string(domain.RunPreparing), string(domain.RunRunning), string(domain.RunWaitingApproval))
	if err != nil {
		return nil, fmt.Errorf("list active runs: %w", err)
	}
	defer rows.Close()
	var out []*domain.Run
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListRuns lists runs, optionally filtered by status.
func (s *Store) ListRuns(ctx context.Context, workspaceID, status string, limit int) ([]*domain.Run, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	q := `SELECT ` + runColumns + ` FROM runs`
	where := []string{}
	args := []any{}
	if workspaceID != "" {
		where = append(where, "workspace_id = ?")
		args = append(args, workspaceID)
	}
	if status != "" {
		where = append(where, "status = ?")
		args = append(args, status)
	}
	if len(where) > 0 {
		q += ` WHERE ` + strings.Join(where, " AND ")
	}
	q += ` ORDER BY priority DESC, created_at_ms ASC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Run
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// AssignRun leases a queued run to a machine. It returns the new fence.
func (s *Store) AssignRun(ctx context.Context, id, machineID string, leaseUntil time.Time) (int64, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, err
	}
	defer func() { _ = tx.Rollback() }()

	var status string
	var fence int64
	if err := tx.QueryRowContext(ctx, `SELECT status, fence FROM runs WHERE id = ?`, id).Scan(&status, &fence); err != nil {
		if err == sql.ErrNoRows {
			return 0, false, nil
		}
		return 0, false, err
	}
	if domain.RunStatus(status) != domain.RunQueued {
		return 0, false, nil
	}
	fence++
	res, err := tx.ExecContext(ctx, `UPDATE runs
		SET machine_id = ?, status = ?, fence = ?, lease_expires_ms = ?, retry_at_ms = 0,
		    started_at_ms = COALESCE(started_at_ms, ?)
		WHERE id = ? AND status = ? AND fence = ?`,
		machineID, string(domain.RunLeased), fence, ms(leaseUntil), ms(time.Now()), id, string(domain.RunQueued), fence-1)
	if err != nil {
		return 0, false, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return 0, false, nil
	}
	if err := tx.Commit(); err != nil {
		return 0, false, err
	}
	return fence, true, nil
}

// UpdateStatus transitions a run and records an optional error.
func (s *Store) UpdateStatus(ctx context.Context, id string, from, to domain.RunStatus, code, message string) (bool, error) {
	var ended any
	if to.Terminal() {
		ended = ms(time.Now())
	}
	res, err := s.db.ExecContext(ctx, `UPDATE runs SET status = ?, error_code = ?, error_message = ?, ended_at_ms = COALESCE(?, ended_at_ms)
		WHERE id = ? AND status = ?`, string(to), code, message, ended, id, string(from))
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	if n == 0 || !to.Terminal() {
		return n > 0, nil
	}
	// A run that is over runs nothing any more, whatever is decided. A
	// document's change is the plane's to make and can still be approved.
	if _, err := s.db.ExecContext(ctx, `UPDATE approvals SET status = ?, decided_at_ms = ? WHERE run_id = ? AND status = ?
		AND id NOT IN (SELECT approval_id FROM doc_writes)`, domain.ApprovalExpired, ended, id, domain.ApprovalPending); err != nil {
		return true, fmt.Errorf("expire approvals: %w", err)
	}
	return true, nil
}

// AppendEvent appends one event, allocating the next sequence number.
func (s *Store) AppendEvent(ctx context.Context, runID, typ string, payload map[string]any) (domain.Event, error) {
	if payload == nil {
		payload = map[string]any{}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return domain.Event{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Event{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var seq int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq),0)+1 FROM run_events WHERE run_id = ?`, runID).Scan(&seq); err != nil {
		return domain.Event{}, err
	}
	now := time.Now().UTC()
	if _, err := tx.ExecContext(ctx, `INSERT INTO run_events (run_id, seq, ts_ms, type, payload) VALUES (?,?,?,?,?)`,
		runID, seq, ms(now), typ, string(raw)); err != nil {
		return domain.Event{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.Event{}, err
	}
	ev := domain.Event{RunID: runID, Seq: seq, TS: now, Type: typ, Payload: payload}
	return ev, nil
}

// ListEvents returns events with seq greater than after.
func (s *Store) ListEvents(ctx context.Context, runID string, after int) ([]domain.Event, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT run_id, seq, ts_ms, type, payload FROM run_events
		WHERE run_id = ? AND seq > ? ORDER BY seq ASC LIMIT 500`, runID, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Event
	for rows.Next() {
		var (
			ev  domain.Event
			ts  int64
			raw string
		)
		if err := rows.Scan(&ev.RunID, &ev.Seq, &ts, &ev.Type, &raw); err != nil {
			return nil, err
		}
		ev.TS = fromMS(ts)
		_ = json.Unmarshal([]byte(raw), &ev.Payload)
		out = append(out, ev)
	}
	return out, rows.Err()
}

// ListEventsOfTypes returns a run's events of the given types, oldest first,
// however much its agent wrote in between.
func (s *Store) ListEventsOfTypes(ctx context.Context, runID string, types ...string) ([]domain.Event, error) {
	args := []any{runID}
	for _, typ := range types {
		args = append(args, typ)
	}
	marks := strings.TrimSuffix(strings.Repeat("?,", len(types)), ",")
	return s.listEventsQuery(ctx, `SELECT run_id, seq, ts_ms, type, payload FROM run_events WHERE run_id = ? AND type IN (`+marks+`) ORDER BY seq DESC`, args...)
}

// RunDiffs returns the diff each of the given runs reported, by run id. Runs
// that changed nothing, or ran in place, are left out.
func (s *Store) RunDiffs(ctx context.Context, runIDs []string) (map[string]string, error) {
	out := map[string]string{}
	if len(runIDs) == 0 {
		return out, nil
	}
	args := make([]any, len(runIDs))
	for i, id := range runIDs {
		args[i] = id
	}
	marks := strings.TrimSuffix(strings.Repeat("?,", len(runIDs)), ",")
	rows, err := s.db.QueryContext(ctx, `SELECT run_id, payload FROM run_events
		WHERE type = 'workspace.diff' AND run_id IN (`+marks+`) ORDER BY seq`, args...)
	if err != nil {
		return nil, fmt.Errorf("run diffs: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var runID, raw string
		if err := rows.Scan(&runID, &raw); err != nil {
			return nil, fmt.Errorf("scan run diff: %w", err)
		}
		var payload struct {
			Diff string `json:"diff"`
		}
		if err := json.Unmarshal([]byte(raw), &payload); err != nil {
			return nil, fmt.Errorf("read run diff: %w", err)
		}
		if payload.Diff != "" {
			out[runID] = payload.Diff
		}
	}
	return out, rows.Err()
}

// payloadText reads a text field of an event's payload; each database has its
// own way. On Postgres the json type keeps an escaped NUL, which jsonb refuses.
func (s *Store) payloadText(field string) string {
	if s.postgres {
		return `(payload::json->>'` + field + `')`
	}
	return `json_extract(payload, '$.` + field + `')`
}

// payloadChunk tells whether an event is a piece of a streamed message.
func (s *Store) payloadChunk() string {
	if s.postgres {
		return `COALESCE(payload::json->>'chunk', '') = 'true'`
	}
	return `COALESCE(json_extract(payload, '$.chunk'), 0) = 1`
}

// ListTranscriptEvents returns a run's newest events, older than before when
// it is set, in chronological order. It leaves out the pieces of messages
// that were later recorded whole, which would crowd out everything else, but
// keeps the line that ends each turn.
func (s *Store) ListTranscriptEvents(ctx context.Context, runID string, before, limit int) ([]domain.Event, error) {
	if before <= 0 {
		before = math.MaxInt32
	}
	return s.listEventsQuery(ctx, `SELECT run_id, seq, ts_ms, type, payload FROM run_events
		WHERE run_id = ? AND seq < ? AND (type <> 'agent.message' OR NOT (`+s.payloadChunk()+`) OR seq > (
			SELECT COALESCE(MAX(seq), 0) FROM run_events WHERE run_id = ? AND type = 'agent.message.complete'))
		ORDER BY seq DESC LIMIT ?`, runID, before, runID, limit)
}

// StreamedMessageBefore returns the last message a run's agent streamed
// before seq, joined from its pieces; empty when its pieces carry no id.
func (s *Store) StreamedMessageBefore(ctx context.Context, runID string, before int) (string, error) {
	var id sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT `+s.payloadText("messageId")+` FROM run_events
		WHERE run_id = ? AND seq < ? AND type = 'agent.message' AND `+s.payloadChunk()+`
			AND COALESCE(`+s.payloadText("role")+`, '') <> 'thought'
		ORDER BY seq DESC LIMIT 1`, runID, before).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && id.String == "") {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("last streamed message: %w", err)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT COALESCE(`+s.payloadText("text")+`, '') FROM run_events
		WHERE run_id = ? AND seq < ? AND type = 'agent.message' AND `+s.payloadText("messageId")+` = ?
		ORDER BY seq`, runID, before, id.String)
	if err != nil {
		return "", fmt.Errorf("streamed message pieces: %w", err)
	}
	defer rows.Close()
	var text strings.Builder
	for rows.Next() {
		var piece string
		if err := rows.Scan(&piece); err != nil {
			return "", fmt.Errorf("scan streamed piece: %w", err)
		}
		text.WriteString(piece)
	}
	return text.String(), rows.Err()
}

// ListEventsTail returns the newest events in chronological order.
func (s *Store) ListEventsTail(ctx context.Context, runID string, limit int) ([]domain.Event, error) {
	return s.listEventsQuery(ctx, `SELECT run_id, seq, ts_ms, type, payload FROM run_events WHERE run_id = ? ORDER BY seq DESC LIMIT ?`, runID, limit)
}

// ListEventsBefore returns events older than a cursor in chronological order.
func (s *Store) ListEventsBefore(ctx context.Context, runID string, before int, limit int) ([]domain.Event, error) {
	return s.listEventsQuery(ctx, `SELECT run_id, seq, ts_ms, type, payload FROM run_events WHERE run_id = ? AND seq < ? ORDER BY seq DESC LIMIT ?`, runID, before, limit)
}

func (s *Store) listEventsQuery(ctx context.Context, query string, args ...any) ([]domain.Event, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Event
	for rows.Next() {
		var (
			ev  domain.Event
			ts  int64
			raw string
		)
		if err := rows.Scan(&ev.RunID, &ev.Seq, &ts, &ev.Type, &raw); err != nil {
			return nil, err
		}
		ev.TS = fromMS(ts)
		_ = json.Unmarshal([]byte(raw), &ev.Payload)
		out = append(out, ev)
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, rows.Err()
}

// TakeoverMachine moves agents to another machine and requeues active runs
// from the source in one transaction.
func (s *Store) TakeoverMachine(ctx context.Context, from, to string) (int64, int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = tx.Rollback() }()

	agentRes, err := tx.ExecContext(ctx, `UPDATE agents SET machine_id = ? WHERE machine_id = ?`, to, from)
	if err != nil {
		return 0, 0, err
	}
	agents, _ := agentRes.RowsAffected()

	runRes, err := tx.ExecContext(ctx, `UPDATE runs SET status = ?, machine_id = '', lease_expires_ms = NULL
		WHERE machine_id = ? AND status IN (?,?,?,?)`,
		string(domain.RunQueued), from, string(domain.RunLeased), string(domain.RunPreparing),
		string(domain.RunRunning), string(domain.RunWaitingApproval))
	if err != nil {
		return 0, 0, err
	}
	runs, _ := runRes.RowsAffected()
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return agents, runs, nil
}

// ReassignAgentsMachine moves agents bound to one machine to another.
func (s *Store) ReassignAgentsMachine(ctx context.Context, from, to string) (int64, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE agents SET machine_id = ? WHERE machine_id = ?`, to, from)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// CountActiveRunsOnMachine counts runs a machine holds: restarting its
// agentd would cut them off.
func (s *Store) CountActiveRunsOnMachine(ctx context.Context, machineID string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM runs WHERE machine_id = ? AND status IN (?,?,?,?)`,
		machineID, string(domain.RunLeased), string(domain.RunPreparing),
		string(domain.RunRunning), string(domain.RunWaitingApproval)).Scan(&n)
	return n, err
}

func parseMachineMetrics(raw string) *domain.MachineMetrics {
	var metrics domain.MachineMetrics
	if err := json.Unmarshal([]byte(raw), &metrics); err != nil || metrics.CollectedAt.IsZero() {
		return nil
	}
	return &metrics
}

const machineColumns = `id, name, labels_json, agents_json, runtimes_json, runtime_details_json, metrics_json, concurrency, status, version, last_seen_ms`

type rowScanner interface {
	Scan(dest ...any) error
}

// scanMachine reads one row selected with machineColumns.
func scanMachine(row rowScanner) (*domain.Machine, error) {
	var (
		m        domain.Machine
		labels   string
		agents   string
		runtimes string
		details  string
		metrics  string
		lastSee  int64
	)
	if err := row.Scan(&m.ID, &m.Name, &labels, &agents, &runtimes, &details, &metrics, &m.Concurrency, &m.Status, &m.Version, &lastSee); err != nil {
		return nil, err
	}
	// Columns default to valid JSON; a malformed value leaves the field empty.
	_ = json.Unmarshal([]byte(labels), &m.Labels)
	_ = json.Unmarshal([]byte(agents), &m.Agents)
	_ = json.Unmarshal([]byte(runtimes), &m.Runtimes)
	_ = json.Unmarshal([]byte(details), &m.RuntimeDetails)
	m.Metrics = parseMachineMetrics(metrics)
	m.LastSeen = fromMS(lastSee)
	return &m, nil
}

// GetMachineByName returns a machine by name, case-insensitively.
func (s *Store) GetMachineByName(ctx context.Context, name string) (*domain.Machine, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+machineColumns+` FROM machines WHERE LOWER(name) = LOWER(?) LIMIT 1`, name)
	m, err := scanMachine(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return m, err
}

// GetMachine returns one machine by ID or nil.
func (s *Store) GetMachine(ctx context.Context, id string) (*domain.Machine, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+machineColumns+` FROM machines WHERE id = ?`, id)
	m, err := scanMachine(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return m, err
}

// UpsertMachine registers or updates a machine and refreshes its heartbeat.
func (s *Store) UpsertMachine(ctx context.Context, m *domain.Machine) error {
	labels, _ := json.Marshal(m.Labels)
	agents, _ := json.Marshal(m.Agents)
	runtimes, _ := json.Marshal(m.Runtimes)
	details, _ := json.Marshal(m.RuntimeDetails)
	if m.RuntimeDetails == nil {
		details = []byte("[]")
	}
	metrics, _ := json.Marshal(m.Metrics)
	if m.Metrics == nil {
		metrics = []byte("{}")
	}
	now := ms(time.Now())
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO machines (id, name, labels_json, agents_json, runtimes_json, runtime_details_json, metrics_json, concurrency, status, version, last_seen_ms, created_at_ms)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name, labels_json = excluded.labels_json, agents_json = excluded.agents_json,
			runtimes_json = excluded.runtimes_json, runtime_details_json = excluded.runtime_details_json,
			metrics_json = excluded.metrics_json,
			concurrency = excluded.concurrency, status = excluded.status, version = excluded.version,
			last_seen_ms = excluded.last_seen_ms`,
		m.ID, m.Name, string(labels), string(agents), string(runtimes), string(details), string(metrics), m.Concurrency, m.Status, m.Version, now, now)
	return err
}

// SetMachineTokenHash stores the hash of a machine's credential, replacing any
// earlier one.
func (s *Store) SetMachineTokenHash(ctx context.Context, id, hash string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE machines SET token_hash = ? WHERE id = ?`, hash, id)
	return err
}

// MachineByTokenHash returns the id of the machine holding the credential.
func (s *Store) MachineByTokenHash(ctx context.Context, hash string) (string, bool, error) {
	if hash == "" {
		return "", false, nil
	}
	var id string
	err := s.db.QueryRowContext(ctx, `SELECT id FROM machines WHERE token_hash = ?`, hash).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return id, err == nil, err
}

// Heartbeat refreshes a machine's last-seen timestamp and optionally its runtimes.
func (s *Store) Heartbeat(ctx context.Context, id string, runtimes ...map[string]string) error {
	if len(runtimes) > 0 {
		raw, _ := json.Marshal(runtimes[0])
		_, err := s.db.ExecContext(ctx, `UPDATE machines SET last_seen_ms = ?, status = 'online', runtimes_json = ? WHERE id = ?`,
			ms(time.Now()), string(raw), id)
		return err
	}
	_, err := s.db.ExecContext(ctx, `UPDATE machines SET last_seen_ms = ?, status = 'online' WHERE id = ?`, ms(time.Now()), id)
	return err
}

// SetMachineRuntimes stores what a host can run, as reported by the host.
// A nil agents slice leaves the configured backends unchanged.
func (s *Store) SetMachineRuntimes(ctx context.Context, id string, runtimes map[string]string, details []domain.RuntimeStatus, agents []string) error {
	if runtimes == nil {
		runtimes = map[string]string{}
	}
	if details == nil {
		details = []domain.RuntimeStatus{}
	}
	rawRuntimes, _ := json.Marshal(runtimes)
	rawDetails, _ := json.Marshal(details)
	if agents == nil {
		_, err := s.db.ExecContext(ctx, `UPDATE machines SET runtimes_json = ?, runtime_details_json = ? WHERE id = ?`,
			string(rawRuntimes), string(rawDetails), id)
		return err
	}
	rawAgents, _ := json.Marshal(agents)
	_, err := s.db.ExecContext(ctx, `UPDATE machines SET runtimes_json = ?, runtime_details_json = ?, agents_json = ? WHERE id = ?`,
		string(rawRuntimes), string(rawDetails), string(rawAgents), id)
	return err
}

// SetMachineMetrics stores the latest resource sample for a machine.
func (s *Store) SetMachineMetrics(ctx context.Context, id string, metrics *domain.MachineMetrics) error {
	if metrics == nil {
		return nil
	}
	raw, _ := json.Marshal(metrics)
	_, err := s.db.ExecContext(ctx, `UPDATE machines SET metrics_json = ?, last_seen_ms = ?, status = 'online' WHERE id = ?`,
		string(raw), ms(time.Now()), id)
	return err
}

// ListMachines returns all machines ordered by name.
func (s *Store) ListMachines(ctx context.Context) ([]*domain.Machine, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+machineColumns+` FROM machines ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Machine
	for rows.Next() {
		m, err := scanMachine(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ListStaleMachines returns online machines whose heartbeat is older than cutoff.
func (s *Store) ListStaleMachines(ctx context.Context, cutoff time.Time) ([]*domain.Machine, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+machineColumns+`
		FROM machines WHERE status = 'online' AND last_seen_ms < ? ORDER BY last_seen_ms`, ms(cutoff))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Machine
	for rows.Next() {
		m, err := scanMachine(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ErrMachineInUse means agents or connections still run on the machine.
var ErrMachineInUse = errors.New("machine still has agents or connections")

// DeleteMachine removes a host and the per-host queues and caches that only
// it would consume. Runs keep their machine id: they are execution history.
func (s *Store) DeleteMachine(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("delete machine: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var refs int
	if err := tx.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM agents WHERE machine_id = ?) +
		(SELECT COUNT(*) FROM connections WHERE runner_machine_id = ?)`, id, id).Scan(&refs); err != nil {
		return fmt.Errorf("count machine references: %w", err)
	}
	if refs > 0 {
		return ErrMachineInUse
	}
	for _, stmt := range []string{
		`DELETE FROM machine_jobs WHERE machine_id = ?`,
		`DELETE FROM history_scans WHERE machine_id = ?`,
		`DELETE FROM machine_history WHERE machine_id = ?`,
		`DELETE FROM history_cache WHERE machine_id = ?`,
	} {
		if _, err := tx.ExecContext(ctx, stmt, id); err != nil {
			return fmt.Errorf("delete machine: %w", err)
		}
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM machines WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete machine: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return tx.Commit()
}

// SetMachineStatus updates a machine's scheduling status.
func (s *Store) SetMachineStatus(ctx context.Context, id, status string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE machines SET status = ? WHERE id = ?`, status, id)
	return err
}

// ClaimIdempotency records a key. It reports false when the key already exists.
func (s *Store) ClaimIdempotency(ctx context.Context, key, runID string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `INSERT INTO idempotency (key, run_id, created_ms) VALUES (?,?,?)
		ON CONFLICT DO NOTHING`,
		key, runID, ms(time.Now()))
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// ReleaseIdempotency allows a failed operation to retry its claim.
func (s *Store) ReleaseIdempotency(ctx context.Context, key string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM idempotency WHERE key = ?`, key)
	return err
}

// IdempotencyClaimed reports whether a key has been claimed.
func (s *Store) IdempotencyClaimed(ctx context.Context, key string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM idempotency WHERE key = ?`, key).Scan(&n)
	return n > 0, err
}

// IdempotencyRunID returns the run recorded for a claim, empty while the
// claimant is still admitting work or after a failed admission.
func (s *Store) IdempotencyRunID(ctx context.Context, key string) (string, error) {
	var runID string
	err := s.db.QueryRowContext(ctx, `SELECT run_id FROM idempotency WHERE key = ?`, key).Scan(&runID)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return runID, err
}

// IdempotencyClaim returns the recorded run ID, claim creation time and
// whether the key exists.
func (s *Store) IdempotencyClaim(ctx context.Context, key string) (string, time.Time, bool, error) {
	var runID string
	var created int64
	err := s.db.QueryRowContext(ctx, `SELECT run_id, created_ms FROM idempotency WHERE key = ?`, key).Scan(&runID, &created)
	if err == sql.ErrNoRows {
		return "", time.Time{}, false, nil
	}
	if err != nil {
		return "", time.Time{}, false, err
	}
	return runID, fromMS(created), true, nil
}

// ReclaimIdempotency removes an unaccepted claim whose claimant has not
// recorded a run within lease, so a crashed process cannot block retries.
func (s *Store) ReclaimIdempotency(ctx context.Context, key string, lease time.Duration) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM idempotency
		WHERE key = ? AND (run_id = '' OR run_id LIKE 'pending:%') AND created_ms <= ?`, key, ms(time.Now().Add(-lease)))
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// ReleaseIdempotencyOwner releases a claim only while this owner still holds
// it, so a replaced claimant cannot delete its replacement's claim.
func (s *Store) ReleaseIdempotencyOwner(ctx context.Context, key, owner string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM idempotency WHERE key = ? AND run_id = ?`, key, owner)
	return err
}

// HasAutomationRunForRevision reports whether a run for this automation and
// issue revision already exists. It is fallback evidence for a polled event
// whose claim was created by another delivery but whose run ID was not
// recorded on the claim.
func (s *Store) HasAutomationRunForRevision(ctx context.Context, automationID, taskID, revision string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM runs
		WHERE automation_id = ? AND task_id = ? AND work_revision = ?`, automationID, taskID, revision).Scan(&n)
	if err != nil || n > 0 {
		return n > 0, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT state_json FROM group_runs WHERE task_id = ?`, taskID)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return false, err
		}
		var state struct {
			AutomationID string `json:"automationId"`
			Revision     string `json:"revision"`
		}
		if err := json.Unmarshal([]byte(raw), &state); err != nil {
			continue
		}
		if state.AutomationID == automationID && state.Revision != "" && state.Revision == revision {
			return true, nil
		}
	}
	return false, rows.Err()
}

// Audit appends an audit record.
func (s *Store) Audit(ctx context.Context, actor, action, target, ip string, meta map[string]any) error {
	raw, _ := json.Marshal(meta)
	_, err := s.db.ExecContext(ctx, `INSERT INTO audit_log (ts_ms, actor, action, target, ip, meta) VALUES (?,?,?,?,?,?)`,
		ms(time.Now()), actor, action, target, ip, string(raw))
	return err
}

// CancelRun cancels a non-terminal run.
func (s *Store) CancelRun(ctx context.Context, id string) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("cancel run: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	now := ms(time.Now())
	res, err := tx.ExecContext(ctx, `UPDATE runs SET status = ?, ended_at_ms = ?
		WHERE id = ? AND status NOT IN ('succeeded','failed','cancelled')`,
		string(domain.RunCancelled), now, id)
	if err != nil {
		return false, fmt.Errorf("cancel run: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, nil
	}
	// Nobody can act on what a cancelled run was waiting for, so it must not
	// keep the run in anyone's queue.
	if _, err := tx.ExecContext(ctx, `UPDATE approvals SET status = ?, decided_at_ms = ? WHERE run_id = ? AND status = ?`,
		domain.ApprovalExpired, now, id, domain.ApprovalPending); err != nil {
		return false, fmt.Errorf("cancel run: expire approvals: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE agent_questions SET status = 'expired' WHERE run_id = ? AND status = 'pending'`, id); err != nil {
		return false, fmt.Errorf("cancel run: expire questions: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("cancel run: %w", err)
	}
	return true, nil
}

// CheckFence reports whether the run's current fence matches.
func (s *Store) CheckFence(ctx context.Context, id string, fence int64) (bool, error) {
	var current int64
	err := s.db.QueryRowContext(ctx, `SELECT fence FROM runs WHERE id = ?`, id).Scan(&current)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return current == fence, nil
}

// RenewLease extends a run lease while the daemon is still executing it.
func (s *Store) RenewLease(ctx context.Context, id, machineID string, fence int64, until time.Time) (bool, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE runs SET lease_expires_ms = ?
		WHERE id = ? AND machine_id = ? AND fence = ? AND status IN (?,?,?,?)`,
		ms(until), id, machineID, fence, string(domain.RunLeased), string(domain.RunPreparing),
		string(domain.RunRunning), string(domain.RunWaitingApproval))
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// SetRunUsage adds what one attempt spent to the run's usage.
func (s *Store) SetRunUsage(ctx context.Context, id string, input, output, cacheRead, cacheWrite int, cost float64, estimated bool, model string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE runs SET input_tokens = input_tokens + ?, output_tokens = output_tokens + ?,
		cache_read_tokens = cache_read_tokens + ?, cache_write_tokens = cache_write_tokens + ?, cost_usd = cost_usd + ?, usage_estimated = ?, model = ? WHERE id = ?`,
		input, output, cacheRead, cacheWrite, cost, estimated, model, id)
	return err
}

// NextLease returns the oldest leased run for a machine, if any.
func (s *Store) NextLease(ctx context.Context, machineID string) (*domain.Run, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+runColumns+` FROM runs
		WHERE machine_id = ? AND status = ? ORDER BY created_at_ms ASC LIMIT 1`,
		machineID, string(domain.RunLeased))
	r, err := scanRun(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return r, err
}

// UpsertAgent creates or replaces an agent.
func (s *Store) UpsertAgent(ctx context.Context, a *domain.Agent) error {
	if a.WorkspaceID == "" {
		a.WorkspaceID = "ws_default"
	}
	tools, _ := json.Marshal(a.Tools)
	now := time.Now().UTC()
	if a.CreatedAt.IsZero() {
		a.CreatedAt = now
	}
	a.UpdatedAt = now
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO agents (id, workspace_id, machine_id, name, instructions, backend, role, model, skills_json, tools_json, session_mode, created_at_ms, updated_at_ms)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET
			machine_id = excluded.machine_id,
			workspace_id = excluded.workspace_id,
			name = excluded.name, instructions = excluded.instructions, backend = excluded.backend,
			role = excluded.role,
			model = excluded.model, skills_json = excluded.skills_json,
			tools_json = excluded.tools_json, session_mode = excluded.session_mode, updated_at_ms = excluded.updated_at_ms`,
		a.ID, a.WorkspaceID, a.MachineID, a.Name, a.Instructions, a.Backend, a.Role, a.Model, "[]", string(tools), a.SessionMode, ms(a.CreatedAt), ms(a.UpdatedAt))
	return err
}

// GetAgent returns one agent or nil.
func (s *Store) GetAgent(ctx context.Context, id string) (*domain.Agent, error) {
	var (
		a            domain.Agent
		unusedSkills string // skills_json is no longer read: agents carry no skills
		tools        string
		created, upd int64
	)
	err := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, machine_id, name, instructions, backend, role, model, skills_json, tools_json, session_mode, created_at_ms, updated_at_ms
		FROM agents WHERE id = ?`, id).
		Scan(&a.ID, &a.WorkspaceID, &a.MachineID, &a.Name, &a.Instructions, &a.Backend, &a.Role, &a.Model, &unusedSkills, &tools, &a.SessionMode, &created, &upd)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(tools), &a.Tools)
	a.CreatedAt = fromMS(created)
	a.UpdatedAt = fromMS(upd)
	if err := s.attachAgentWorkspaces(ctx, []*domain.Agent{&a}); err != nil {
		return nil, err
	}
	return &a, nil
}

// ListAgents returns agents in a workspace ordered by name.
func (s *Store) ListAgents(ctx context.Context, workspaceID string) ([]*domain.Agent, error) {
	q := `SELECT id, workspace_id, machine_id, name, instructions, backend, role, model, skills_json, tools_json, session_mode, created_at_ms, updated_at_ms FROM agents`
	args := []any{}
	if workspaceID != "" {
		q += ` WHERE workspace_id = ? OR EXISTS (SELECT 1 FROM agent_workspaces aw WHERE aw.agent_id = agents.id AND aw.workspace_id = ?)`
		args = append(args, workspaceID, workspaceID)
	}
	q += ` ORDER BY name`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Agent
	for rows.Next() {
		var (
			a            domain.Agent
			unusedSkills string // skills_json is no longer read: agents carry no skills
			tools        string
			created, upd int64
		)
		if err := rows.Scan(&a.ID, &a.WorkspaceID, &a.MachineID, &a.Name, &a.Instructions, &a.Backend, &a.Role, &a.Model, &unusedSkills, &tools, &a.SessionMode, &created, &upd); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(tools), &a.Tools)
		a.CreatedAt = fromMS(created)
		a.UpdatedAt = fromMS(upd)
		out = append(out, &a)
	}
	if err := s.attachAgentWorkspaces(ctx, out); err != nil {
		return nil, err
	}
	return out, rows.Err()
}

// SetAgentWorkspaces replaces the workspaces an agent can serve.
func (s *Store) SetAgentWorkspaces(ctx context.Context, agentID string, workspaceIDs []string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM agent_workspaces WHERE agent_id = ?`, agentID); err != nil {
		return err
	}
	seen := map[string]struct{}{}
	for _, workspaceID := range workspaceIDs {
		if workspaceID == "" {
			continue
		}
		if _, ok := seen[workspaceID]; ok {
			continue
		}
		seen[workspaceID] = struct{}{}
		if _, err := tx.ExecContext(ctx, `INSERT INTO agent_workspaces (agent_id, workspace_id, created_at_ms)
			VALUES (?,?,?)`, agentID, workspaceID, ms(time.Now())); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) attachAgentWorkspaces(ctx context.Context, agents []*domain.Agent) error {
	if len(agents) == 0 {
		return nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT agent_id, workspace_id FROM agent_workspaces ORDER BY created_at_ms`)
	if err != nil {
		return err
	}
	defer rows.Close()
	byAgent := map[string][]string{}
	for rows.Next() {
		var agentID, workspaceID string
		if err := rows.Scan(&agentID, &workspaceID); err != nil {
			return err
		}
		byAgent[agentID] = append(byAgent[agentID], workspaceID)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, agent := range agents {
		agent.WorkspaceIDs = byAgent[agent.ID]
		if len(agent.WorkspaceIDs) == 0 && agent.WorkspaceID != "" {
			agent.WorkspaceIDs = []string{agent.WorkspaceID}
		}
	}
	return nil
}

// DeleteAgent removes an agent and its workspace assignments.
func (s *Store) DeleteAgent(ctx context.Context, id string) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM agent_workspaces WHERE agent_id = ?`, id); err != nil {
		return false, err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM agents WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return n > 0, nil
}

// CreateApproval inserts a pending approval.
func (s *Store) CreateApproval(ctx context.Context, a *domain.Approval) error {
	if a.Status == "" {
		a.Status = domain.ApprovalPending
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO approvals
		(id, run_id, tool, command, risk, status, requested_at_ms, expires_at_ms, message_ref)
		VALUES (?,?,?,?,?,?,?,?,?)`,
		a.ID, a.RunID, a.Tool, a.Command, a.Risk, a.Status, ms(a.RequestedAt), ms(a.ExpiresAt), a.MessageRef)
	return err
}

// SetApprovalMessageRef stores the notifier message reference for card updates.
func (s *Store) SetApprovalMessageRef(ctx context.Context, id, ref string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE approvals SET message_ref = ? WHERE id = ?`, ref, id)
	return err
}

// ListApprovals returns approvals, optionally filtered by status.
func (s *Store) ListApprovals(ctx context.Context, f ApprovalFilter, p Page) ([]*domain.Approval, string, error) {
	q := `SELECT a.id, COALESCE(r.workspace_id, 'ws_default') AS workspace_id, a.run_id, a.tool, a.command, a.risk, a.status, a.requested_at_ms,
		a.expires_at_ms, a.decided_at_ms, a.decided_by, a.message_ref
		FROM approvals a LEFT JOIN runs r ON r.id = a.run_id`
	where := []string{"1 = 1"}
	args := []any{}
	if f.Status != "" {
		where = append(where, "a.status = ?")
		args = append(args, f.Status)
	}
	if f.Workspaces != nil {
		where = append(where, inClause("COALESCE(r.workspace_id, 'ws_default')", f.Workspaces, &args))
	}
	order, limit, err := p.keyset("a.requested_at_ms", "a.id", 200, 500, &where, &args)
	if err != nil {
		return nil, "", err
	}
	rows, err := s.db.QueryContext(ctx, q+` WHERE `+strings.Join(where, " AND ")+order, args...)
	if err != nil {
		return nil, "", fmt.Errorf("list approvals: %w", err)
	}
	defer rows.Close()
	var out []*domain.Approval
	for rows.Next() {
		var (
			a         domain.Approval
			requested int64
			expires   int64
			decided   sql.NullInt64
		)
		if err := rows.Scan(&a.ID, &a.WorkspaceID, &a.RunID, &a.Tool, &a.Command, &a.Risk, &a.Status, &requested, &expires, &decided, &a.DecidedBy, &a.MessageRef); err != nil {
			return nil, "", err
		}
		a.RequestedAt = fromMS(requested)
		a.ExpiresAt = fromMS(expires)
		a.DecidedAt = fromNull(decided)
		out = append(out, &a)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	out, next := paged(out, limit, func(a *domain.Approval) (int64, string) { return ms(a.RequestedAt), a.ID })
	return out, next, nil
}

// ApprovalFilter narrows an approval listing. Workspaces, when not nil,
// keeps approvals in these workspaces only.
type ApprovalFilter struct {
	Status     string
	Workspaces []string
}

// GetApproval returns one approval or nil.
func (s *Store) GetApproval(ctx context.Context, id string) (*domain.Approval, error) {
	var (
		a         domain.Approval
		requested int64
		expires   int64
		decided   sql.NullInt64
	)
	err := s.db.QueryRowContext(ctx, `SELECT a.id, COALESCE(r.workspace_id, 'ws_default') AS workspace_id, a.run_id, a.tool, a.command, a.risk, a.status, a.requested_at_ms, a.expires_at_ms, a.decided_at_ms, a.decided_by, a.message_ref
		FROM approvals a LEFT JOIN runs r ON r.id = a.run_id WHERE a.id = ?`, id).
		Scan(&a.ID, &a.WorkspaceID, &a.RunID, &a.Tool, &a.Command, &a.Risk, &a.Status, &requested, &expires, &decided, &a.DecidedBy, &a.MessageRef)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	a.RequestedAt = fromMS(requested)
	a.ExpiresAt = fromMS(expires)
	a.DecidedAt = fromNull(decided)
	return &a, nil
}

// DecideApproval records a decision on a pending approval.
func (s *Store) DecideApproval(ctx context.Context, id, decision, by string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE approvals SET status = ?, decided_at_ms = ?, decided_by = ?
		WHERE id = ? AND status = ?`, decision, ms(time.Now()), by, id, domain.ApprovalPending)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// ListExpiredApprovals returns pending approvals whose deadline has passed.
func (s *Store) ListExpiredApprovals(ctx context.Context, now time.Time) ([]*domain.Approval, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, run_id, tool, command, risk, status, requested_at_ms, expires_at_ms, decided_at_ms, decided_by, message_ref
		FROM approvals WHERE status = ? AND expires_at_ms <= ? ORDER BY expires_at_ms`,
		domain.ApprovalPending, ms(now))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Approval
	for rows.Next() {
		var (
			a         domain.Approval
			requested int64
			expires   int64
			decided   sql.NullInt64
		)
		if err := rows.Scan(&a.ID, &a.RunID, &a.Tool, &a.Command, &a.Risk, &a.Status, &requested, &expires, &decided, &a.DecidedBy, &a.MessageRef); err != nil {
			return nil, err
		}
		a.RequestedAt = fromMS(requested)
		a.ExpiresAt = fromMS(expires)
		a.DecidedAt = fromNull(decided)
		out = append(out, &a)
	}
	return out, rows.Err()
}

// ExpireApproval marks a pending approval as expired.
func (s *Store) ExpireApproval(ctx context.Context, id string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE approvals SET status = ?, decided_at_ms = ? WHERE id = ? AND status = ?`,
		domain.ApprovalExpired, ms(time.Now()), id, domain.ApprovalPending)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// EnqueueWriteback inserts a queued publication. Duplicate (run, action)
// entries are ignored so a retried finish cannot double-post.
func (s *Store) EnqueueWriteback(ctx context.Context, w *domain.Writeback) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO outbox
		(id, run_id, provider, connection_id, account_id, action, work_provider, work_instance, work_type, work_id, work_url, work_revision,
		 markdown, url, kind, attempts, next_at_ms)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT DO NOTHING`,
		w.ID, w.RunID, w.Provider, w.ConnectionID, w.AccountID, w.Action,
		w.Work.Provider, w.Work.Instance, w.Work.Type, w.Work.ID, w.Work.URL, w.Work.Revision,
		w.Markdown, w.URL, w.Kind, w.Attempts, ms(w.NextAt))
	return err
}

// DueWritebacks returns queued publications whose next attempt is due.
func (s *Store) DueWritebacks(ctx context.Context, now time.Time, limit int) ([]*domain.Writeback, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, run_id, provider, connection_id, account_id, action,
		work_provider, work_instance, work_type, work_id, work_url, work_revision,
		markdown, url, kind, attempts, next_at_ms, done_at_ms, last_error
		FROM outbox WHERE done_at_ms IS NULL AND next_at_ms <= ?
		ORDER BY next_at_ms ASC LIMIT ?`, ms(now), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Writeback
	for rows.Next() {
		var (
			w      domain.Writeback
			nextAt int64
			doneAt sql.NullInt64
		)
		if err := rows.Scan(&w.ID, &w.RunID, &w.Provider, &w.ConnectionID, &w.AccountID, &w.Action,
			&w.Work.Provider, &w.Work.Instance, &w.Work.Type, &w.Work.ID, &w.Work.URL, &w.Work.Revision,
			&w.Markdown, &w.URL, &w.Kind, &w.Attempts, &nextAt, &doneAt, &w.LastError); err != nil {
			return nil, err
		}
		w.NextAt = fromMS(nextAt)
		w.DoneAt = fromNull(doneAt)
		out = append(out, &w)
	}
	return out, rows.Err()
}

// CompleteWriteback marks a publication as done.
func (s *Store) CompleteWriteback(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE outbox SET done_at_ms = ? WHERE id = ?`, ms(time.Now()), id)
	return err
}

// FailWriteback records a failed attempt. dead marks the row exhausted.
func (s *Store) FailWriteback(ctx context.Context, id string, attempts int, nextAt time.Time, lastErr string, dead bool) error {
	if dead {
		_, err := s.db.ExecContext(ctx, `UPDATE outbox SET attempts = ?, done_at_ms = ?, last_error = ? WHERE id = ?`,
			attempts, ms(time.Now()), lastErr, id)
		return err
	}
	_, err := s.db.ExecContext(ctx, `UPDATE outbox SET attempts = ?, next_at_ms = ?, last_error = ? WHERE id = ?`,
		attempts, ms(nextAt), lastErr, id)
	return err
}

// CredentialMeta describes a stored credential without exposing the secret.
type CredentialMeta struct {
	Provider  string     `json:"provider"`
	Subject   string     `json:"subject"`
	Kind      string     `json:"kind"`
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
	UpdatedAt time.Time  `json:"updatedAt"`
}

// PutCredential stores an encrypted credential, replacing any existing one.
func (s *Store) PutCredential(ctx context.Context, provider, subject, kind, ciphertext string, meta map[string]any, expires *time.Time) error {
	rawMeta, _ := json.Marshal(meta)
	now := ms(time.Now())
	var exp any
	if expires != nil {
		exp = ms(*expires)
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO credentials
		(provider, subject, kind, ciphertext, meta, expires_at_ms, created_at_ms, updated_at_ms)
		VALUES (?,?,?,?,?,?,?,?)
		ON CONFLICT(provider, subject) DO UPDATE SET
			kind = excluded.kind, ciphertext = excluded.ciphertext, meta = excluded.meta,
			expires_at_ms = excluded.expires_at_ms, updated_at_ms = excluded.updated_at_ms`,
		provider, subject, kind, ciphertext, string(rawMeta), exp, now, now)
	return err
}

// GetCredential returns the ciphertext and metadata, or ok=false.
func (s *Store) GetCredential(ctx context.Context, provider, subject string) (string, string, map[string]any, *time.Time, bool, error) {
	var (
		ciphertext, kind, meta string
		expires                sql.NullInt64
	)
	err := s.db.QueryRowContext(ctx, `SELECT ciphertext, kind, meta, expires_at_ms
		FROM credentials WHERE provider = ? AND subject = ?`, provider, subject).
		Scan(&ciphertext, &kind, &meta, &expires)
	if err == sql.ErrNoRows {
		return "", "", nil, nil, false, nil
	}
	if err != nil {
		return "", "", nil, nil, false, err
	}
	var metaMap map[string]any
	_ = json.Unmarshal([]byte(meta), &metaMap)
	return ciphertext, kind, metaMap, fromNull(expires), true, nil
}

// ListCredentialMeta returns all credential metadata, never secrets.
func (s *Store) ListCredentialMeta(ctx context.Context) ([]CredentialMeta, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT provider, subject, kind, expires_at_ms, updated_at_ms
		FROM credentials ORDER BY provider, subject`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CredentialMeta
	for rows.Next() {
		var (
			m       CredentialMeta
			exp     sql.NullInt64
			updated int64
		)
		if err := rows.Scan(&m.Provider, &m.Subject, &m.Kind, &exp, &updated); err != nil {
			return nil, err
		}
		m.ExpiresAt = fromNull(exp)
		m.UpdatedAt = fromMS(updated)
		out = append(out, m)
	}
	return out, rows.Err()
}

// DeleteCredential removes a credential.
func (s *Store) DeleteCredential(ctx context.Context, provider, subject string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM credentials WHERE provider = ? AND subject = ?`, provider, subject)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

const automationColumns = `id, workspace_id, name, schedule, provider, instance, trigger_kind, trigger_value,
	writeback_json, state_map, connection_id, connection_inferred, priority, agent_id, group_id, repo, base, prompt, enabled, precheck,
	missed_grace_secs, session_id, reuse_session, last_status, last_error, next_run_ms, last_run_ms, created_at_ms, created_by, skip_json`

// UpsertAutomation creates or replaces a scheduled or event automation.
func (s *Store) UpsertAutomation(ctx context.Context, a *domain.Automation) error {
	if a.WorkspaceID == "" {
		a.WorkspaceID = "ws_default"
	}
	if a.ConnectionInferred {
		// Inferred automations follow the project binding. Resolve and write
		// under the binding row lock so a concurrent binding takeover either
		// precedes this write (and the new connection is used) or follows it
		// (and the takeover sees and moves the automation).
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("upsert automation: begin: %w", err)
		}
		// Best-effort rollback after a failed statement or commit.
		defer func() { _ = tx.Rollback() }()
		if err := lockWorkspaceScope(ctx, tx, a.WorkspaceID); err != nil {
			return fmt.Errorf("upsert automation: lock workspace: %w", err)
		}
		connectionID, err := resolveInferredConnection(ctx, tx, a.WorkspaceID, a.Provider, a.Instance)
		if err != nil {
			return fmt.Errorf("upsert automation: resolve connection: %w", err)
		}
		a.ConnectionID = connectionID
		if err := upsertAutomationExec(ctx, tx, a); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("upsert automation: commit: %w", err)
		}
		return nil
	}
	return upsertAutomationExec(ctx, s.db, a)
}

func upsertAutomationExec(ctx context.Context, exec sqlExecer, a *domain.Automation) error {
	if a.CreatedAt.IsZero() {
		a.CreatedAt = time.Now().UTC()
	}
	if a.WorkspaceID == "" {
		a.WorkspaceID = "ws_default"
	}
	enabled := 0
	if a.Enabled {
		enabled = 1
	}
	reuse := 0
	if a.ReuseSession {
		reuse = 1
	}
	inferred := 0
	if a.ConnectionInferred {
		inferred = 1
	}
	writeback, _ := json.Marshal(a.Writeback)
	stateMap, _ := json.Marshal(a.StateMap)
	var next, last any
	if a.NextRun != nil {
		next = ms(*a.NextRun)
	}
	if a.LastRun != nil {
		last = ms(*a.LastRun)
	}
	_, err := exec.ExecContext(ctx, `INSERT INTO automations
		(id, workspace_id, name, schedule, provider, instance, trigger_kind, trigger_value,
		 writeback_json, state_map, connection_id, connection_inferred, priority, agent_id, group_id, repo, base, prompt, enabled, precheck,
		 missed_grace_secs, session_id, reuse_session, last_status, last_error, next_run_ms, last_run_ms, created_at_ms, created_by, skip_json)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name, schedule = excluded.schedule,
			provider = excluded.provider, instance = excluded.instance,
			trigger_kind = excluded.trigger_kind, trigger_value = excluded.trigger_value,
			writeback_json = excluded.writeback_json, state_map = excluded.state_map,
			connection_id = excluded.connection_id, connection_inferred = excluded.connection_inferred, priority = excluded.priority,
			agent_id = excluded.agent_id, group_id = excluded.group_id, repo = excluded.repo, base = excluded.base, prompt = excluded.prompt,
			enabled = excluded.enabled, precheck = excluded.precheck, skip_json = excluded.skip_json, missed_grace_secs = excluded.missed_grace_secs,
			session_id = excluded.session_id, reuse_session = excluded.reuse_session,
			last_status = excluded.last_status, last_error = excluded.last_error,
			next_run_ms = excluded.next_run_ms, last_run_ms = excluded.last_run_ms`,
		a.ID, a.WorkspaceID, a.Name, a.Schedule, a.Provider, a.Instance, a.TriggerKind, a.TriggerValue,
		string(writeback), string(stateMap), a.ConnectionID, inferred, a.Priority,
		a.AgentID, a.GroupID, a.Repo, a.Base, a.Prompt, enabled, a.Precheck,
		a.MissedGraceSeconds, a.SessionID, reuse, a.LastStatus, a.LastError, next, last, ms(a.CreatedAt), a.CreatedBy, skipJSON(a.Skip))
	return err
}

// resolveInferredConnection locks the current binding covering instance and
// returns its connection. It retries if a takeover replaces the row while the
// lock is being acquired.
func resolveInferredConnection(ctx context.Context, tx *sql.Tx, workspaceID, provider, instance string) (string, error) {
	instance = strings.TrimSpace(instance)
	if provider == "" || instance == "" {
		return "", nil
	}
	for attempt := 0; attempt < 3; attempt++ {
		id, connectionID, found, err := findInferredBinding(ctx, tx, workspaceID, provider, instance)
		if err != nil {
			return "", err
		}
		if !found {
			return "", nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE resource_bindings SET updated_at_ms = updated_at_ms WHERE id = ?`, id); err != nil {
			return "", err
		}
		err = tx.QueryRowContext(ctx, `SELECT connection_id FROM resource_bindings
			WHERE id = ? AND workspace_id = ? AND provider = ? AND enabled = 1`, id, workspaceID, provider).Scan(&connectionID)
		if err == sql.ErrNoRows {
			continue // replaced while acquiring the lock; resolve again
		}
		if err != nil {
			return "", err
		}
		return connectionID, nil
	}
	return "", fmt.Errorf("binding for %s changed while resolving inferred connection", instance)
}

// findInferredBinding returns the most specific enabled binding covering
// instance, walking up from the full path.
func findInferredBinding(ctx context.Context, tx *sql.Tx, workspaceID, provider, instance string) (id, connectionID string, found bool, err error) {
	for scope := instance; scope != ""; {
		err = tx.QueryRowContext(ctx, `SELECT id, connection_id FROM resource_bindings
			WHERE workspace_id = ? AND provider = ? AND external_id = ? AND enabled = 1
			ORDER BY updated_at_ms DESC LIMIT 1`, workspaceID, provider, scope).Scan(&id, &connectionID)
		if err == nil {
			return id, connectionID, true, nil
		}
		if err != sql.ErrNoRows {
			return "", "", false, err
		}
		i := strings.LastIndex(scope, "/")
		if i < 0 {
			break
		}
		scope = scope[:i]
	}
	return "", "", false, nil
}

// effectiveInferredConnection reads the current binding connection without
// locking; takeover reconciliation uses it after locking the automation row.
func effectiveInferredConnection(ctx context.Context, tx *sql.Tx, workspaceID, provider, instance string) (string, error) {
	instance = strings.TrimSpace(instance)
	if provider == "" || instance == "" {
		return "", nil
	}
	_, connectionID, found, err := findInferredBinding(ctx, tx, workspaceID, provider, instance)
	if err != nil || !found {
		return "", err
	}
	return connectionID, nil
}

// GetAutomation returns one automation or nil.
func (s *Store) GetAutomation(ctx context.Context, id string) (*domain.Automation, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+automationColumns+` FROM automations WHERE id = ?`, id)
	return scanAutomation(row)
}

// ListAutomations returns automations in a workspace.
func (s *Store) ListAutomations(ctx context.Context, workspaceID string) ([]*domain.Automation, error) {
	return listAutomationsExec(ctx, s.db, workspaceID)
}

func listAutomationsExec(ctx context.Context, exec sqlQueryExecer, workspaceID string) ([]*domain.Automation, error) {
	rows, err := exec.QueryContext(ctx, `SELECT `+automationColumns+` FROM automations WHERE workspace_id = ? ORDER BY created_at_ms DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Automation
	for rows.Next() {
		a, err := scanAutomation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ListConnectionAutomations returns the automations of one connection across
// workspaces.
func (s *Store) ListConnectionAutomations(ctx context.Context, connectionID string) ([]*domain.Automation, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+automationColumns+` FROM automations WHERE connection_id = ? ORDER BY created_at_ms ASC`, connectionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Automation
	for rows.Next() {
		a, err := scanAutomation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// DeleteAutomation removes an automation.
func (s *Store) DeleteAutomation(ctx context.Context, id string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM automations WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// DueAutomations returns enabled automations whose next run is due.
func (s *Store) DueAutomations(ctx context.Context, now time.Time) ([]*domain.Automation, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+automationColumns+` FROM automations
		WHERE enabled = 1 AND next_run_ms IS NOT NULL AND next_run_ms <= ? AND `+openWorkspace+` ORDER BY next_run_ms`, ms(now))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*domain.Automation
	for rows.Next() {
		a, err := scanAutomation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// MarkAutomationRun records the last run, next scheduled time and outcome.
func (s *Store) MarkAutomationRun(ctx context.Context, id string, last, next time.Time, status, message string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE automations SET last_run_ms = ?, next_run_ms = ?, last_status = ?, last_error = ? WHERE id = ?`,
		ms(last), ms(next), status, message, id)
	return err
}

// SetAutomationSession stores a reusable session id.
func (s *Store) SetAutomationSession(ctx context.Context, id, sessionID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE automations SET session_id = ? WHERE id = ?`, sessionID, id)
	return err
}

func scanAutomation(sc interface{ Scan(...any) error }) (*domain.Automation, error) {
	var (
		a                   domain.Automation
		enabled             int
		reuse               int
		inferred            int
		writeback, stateMap string
		skip                string
		next                sql.NullInt64
		last                sql.NullInt64
		created             int64
	)
	if err := sc.Scan(&a.ID, &a.WorkspaceID, &a.Name, &a.Schedule, &a.Provider, &a.Instance,
		&a.TriggerKind, &a.TriggerValue, &writeback, &stateMap, &a.ConnectionID, &inferred, &a.Priority,
		&a.AgentID, &a.GroupID, &a.Repo, &a.Base, &a.Prompt, &enabled,
		&a.Precheck, &a.MissedGraceSeconds, &a.SessionID, &reuse, &a.LastStatus, &a.LastError, &next, &last, &created, &a.CreatedBy, &skip); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	_ = json.Unmarshal([]byte(writeback), &a.Writeback)
	_ = json.Unmarshal([]byte(stateMap), &a.StateMap)
	a.Skip = parseSkip(skip)
	a.Enabled = enabled == 1
	a.ReuseSession = reuse == 1
	a.ConnectionInferred = inferred == 1
	a.NextRun = fromNull(next)
	a.LastRun = fromNull(last)
	a.CreatedAt = fromMS(created)
	return &a, nil
}

// CountRunsByStatus returns run counts grouped by status.
func (s *Store) CountRunsByStatus(ctx context.Context) (map[string]int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT status, COUNT(*) FROM runs GROUP BY status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			return nil, err
		}
		out[status] = n
	}
	return out, rows.Err()
}

// CountApprovals returns the number of approvals in a status.
func (s *Store) CountApprovals(ctx context.Context, status string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM approvals WHERE status = ?`, status).Scan(&n)
	return n, err
}

// CountOutboxPending returns queued publications.
func (s *Store) CountOutboxPending(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM outbox WHERE done_at_ms IS NULL`).Scan(&n)
	return n, err
}

// CountOnlineMachines returns machines seen since the given time.
func (s *Store) CountOnlineMachines(ctx context.Context, since time.Time) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM machines WHERE status = 'online' AND last_seen_ms >= ?`, ms(since)).Scan(&n)
	return n, err
}

// TaskSource is one platform project that tasks come from, with how many.
type TaskSource struct {
	Provider string `json:"provider"`
	Instance string `json:"instance"`
	Count    int    `json:"count"`
	// WorkspaceID is a workspace the project is in, whose bindings name it.
	WorkspaceID string `json:"-"`
}

// ListTaskSources lists the projects the filter's tasks come from, by the
// project each task is in rather than by binding, so a binding that covers a
// whole platform workspace still lists each project.
func (s *Store) ListTaskSources(ctx context.Context, filter TaskFilter) ([]TaskSource, error) {
	where, args := taskWhere(filter)
	rows, err := s.db.QueryContext(ctx, `SELECT provider, instance, COUNT(*), MIN(workspace_id) FROM tasks WHERE `+strings.Join(where, " AND ")+`
		GROUP BY provider, instance ORDER BY provider, instance`, args...)
	if err != nil {
		return nil, fmt.Errorf("list task sources: %w", err)
	}
	defer rows.Close()
	var out []TaskSource
	for rows.Next() {
		var item TaskSource
		if err := rows.Scan(&item.Provider, &item.Instance, &item.Count, &item.WorkspaceID); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// WrittenState returns the platform state Tandemesh last set on a work item
// and when, so a sync can tell its own change from someone else's. With
// sending, a write still under way counts too: the platform's webhook for
// it can arrive before the write is recorded as done.
func (s *Store) WrittenState(ctx context.Context, provider, instance, workID string, sending bool) (string, time.Time, error) {
	var (
		state string
		done  int64
	)
	finished := `done_at_ms IS NOT NULL`
	if sending {
		finished = `(done_at_ms IS NOT NULL OR last_error = '')`
	}
	err := s.db.QueryRowContext(ctx, `SELECT url, COALESCE(done_at_ms, next_at_ms) AS at FROM outbox
		WHERE action = 'transition' AND work_provider = ? AND work_instance = ? AND work_id = ? AND `+finished+`
		ORDER BY at DESC LIMIT 1`, provider, instance, workID).Scan(&state, &done)
	if err == sql.ErrNoRows {
		return "", time.Time{}, nil
	}
	if err != nil {
		return "", time.Time{}, fmt.Errorf("read written state: %w", err)
	}
	return state, fromMS(done), nil
}
