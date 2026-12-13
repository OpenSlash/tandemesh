package store

import (
	"context"
	"fmt"
	"regexp"
	"strings"
)

// legacyHardRule is how workspace instructions used to mark a hard rule:
// by the words in it, which only worked in English and Chinese. A leading
// "!" marks one now; these lines get it so they stay rules.
var legacyHardRule = regexp.MustCompile(`(?i)\b(must|never)\b|必须|禁止|不得|严禁`)

// markHardRules runs once: a database that has done it records so, because
// a person may later take the mark off a line on purpose.
func (s *Store) markHardRules(ctx context.Context) error {
	var done int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_marks WHERE name = 'hard-rule-mark'`).Scan(&done); err != nil {
		return fmt.Errorf("read mark: %w", err)
	}
	if done > 0 {
		return nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, instructions FROM workspaces WHERE instructions != ''`)
	if err != nil {
		return fmt.Errorf("list workspaces: %w", err)
	}
	marked := map[string]string{}
	for rows.Next() {
		var id, text string
		if err := rows.Scan(&id, &text); err != nil {
			_ = rows.Close()
			return err
		}
		if next := markLegacyRules(text); next != text {
			marked[id] = next
		}
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for id, text := range marked {
		if _, err := s.db.ExecContext(ctx, `UPDATE workspaces SET instructions = ? WHERE id = ?`, text, id); err != nil {
			return fmt.Errorf("mark rules of %s: %w", id, err)
		}
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO schema_marks(name) VALUES('hard-rule-mark')`)
	return err
}

func markLegacyRules(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		body := strings.TrimSpace(line)
		if body == "" || strings.HasPrefix(body, "!") || !legacyHardRule.MatchString(body) {
			continue
		}
		// The list bullet goes: the mark starts the line.
		body = strings.TrimSpace(strings.TrimLeft(body, "-*•"))
		lines[i] = "! " + body
	}
	return strings.Join(lines, "\n")
}
