package store

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
)

// MigrationConfigTables move with every migration bundle, in insert order:
// what the user set up, plus the tasks so that run history and later syncs
// keep pointing at the same task ids. Platform data that is only a cache
// (sync cursors, deliveries) and anything bound to a machine (machines,
// worktrees, terminals, mobile tokens) stays behind.
var MigrationConfigTables = []string{
	"workspaces",
	"agents", "agent_workspaces",
	"groups", "group_members", "group_memories",
	"connections", "connection_accounts", "credentials", "oauth_apps",
	"resource_bindings", "assignment_rules", "automations", "workflows",
	"skills", "saved_views", "external_identities", "member_identities",
	"iterations", "task_fields",
	"tasks", "task_inbox", "task_dependencies", "task_notes", "task_comments",
	"task_events", "task_pull_requests", "task_commits",
}

// MigrationHistoryTables are the optional execution history. The audit log
// stays with the plane that recorded it.
var MigrationHistoryTables = []string{
	"runs", "run_events", "approvals", "decision_gates", "dispatches",
	"agent_sessions", "session_messages", "session_comments",
	"agent_conversations", "conversation_messages", "agent_messages",
	"agent_questions", "diff_annotations",
	"group_runs", "workflow_runs", "workflow_artifacts",
}

func migrationTable(table string) error {
	if slices.Contains(MigrationConfigTables, table) || slices.Contains(MigrationHistoryTables, table) {
		return nil
	}
	return fmt.Errorf("table %q is not part of a migration", table)
}

// tableColumns runs on the import transaction: SQLite has one connection,
// which the transaction holds.
func tableColumns(ctx context.Context, tx *sql.Tx, table string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, "SELECT * FROM "+table+" LIMIT 0")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return rows.Columns()
}

// DumpTable returns every row of a migration table as column → value.
func (s *Store) DumpTable(ctx context.Context, table string) ([]map[string]any, error) {
	if err := migrationTable(table); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, "SELECT * FROM "+table)
	if err != nil {
		return nil, fmt.Errorf("dump %s: %w", table, err)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var out []map[string]any
	for rows.Next() {
		values := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range values {
			ptrs[i] = &values[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, fmt.Errorf("dump %s: %w", table, err)
		}
		row := make(map[string]any, len(cols))
		for i, col := range cols {
			if b, ok := values[i].([]byte); ok {
				row[col] = string(b)
			} else {
				row[col] = values[i]
			}
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// LoadTables inserts migrated rows in one transaction. Rows whose key
// already exists are kept as they are, so importing twice is harmless.
// Columns this schema does not have are dropped: the bundle may come from
// another version, and its names must never reach the SQL unchecked.
func (s *Store) LoadTables(ctx context.Context, order []string, data map[string][]map[string]any) (map[string]int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	inserted := map[string]int{}
	for _, table := range order {
		rows := data[table]
		if len(rows) == 0 {
			continue
		}
		if err := migrationTable(table); err != nil {
			return nil, err
		}
		known, err := tableColumns(ctx, tx, table)
		if err != nil {
			return nil, fmt.Errorf("load %s: %w", table, err)
		}
		for _, row := range rows {
			var cols []string
			var args []any
			for _, col := range known {
				if v, ok := row[col]; ok {
					cols = append(cols, col)
					args = append(args, v)
				}
			}
			if len(cols) == 0 {
				continue
			}
			stmt := "INSERT INTO " + table + " (" + strings.Join(cols, ", ") + ") VALUES (" +
				strings.TrimSuffix(strings.Repeat("?, ", len(cols)), ", ") + ") ON CONFLICT DO NOTHING"
			res, err := tx.ExecContext(ctx, stmt, args...)
			if err != nil {
				return nil, fmt.Errorf("load %s: %w", table, err)
			}
			if n, err := res.RowsAffected(); err == nil {
				inserted[table] += int(n)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return inserted, nil
}
