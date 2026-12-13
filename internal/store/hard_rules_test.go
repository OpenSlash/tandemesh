package store

import (
	"context"
	"testing"
)

func TestMarkLegacyRules(t *testing.T) {
	for in, want := range map[string]string{
		"Write commit messages in English.":    "Write commit messages in English.",
		"- You must open draft PRs only.":      "! You must open draft PRs only.",
		"禁止提交密钥。":                              "! 禁止提交密钥。",
		"! Never push to main.":                "! Never push to main.",
		"Keep it short.\n\n* never force-push": "Keep it short.\n\n! never force-push",
	} {
		if got := markLegacyRules(in); got != want {
			t.Errorf("markLegacyRules(%q) = %q, want %q", in, got, want)
		}
	}
}

// A person may take the mark off a line later; the next start leaves it so.
func TestMarkHardRulesRunsOnce(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)
	if _, err := st.db.ExecContext(ctx, `DELETE FROM schema_marks`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.ExecContext(ctx, `UPDATE workspaces SET instructions = 'You must test.' WHERE id = 'ws_default'`); err != nil {
		t.Fatal(err)
	}
	read := func() string {
		var s string
		if err := st.db.QueryRowContext(ctx, `SELECT instructions FROM workspaces WHERE id = 'ws_default'`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	if err := st.markHardRules(ctx); err != nil {
		t.Fatal(err)
	}
	if got := read(); got != "! You must test." {
		t.Fatalf("first run = %q", got)
	}
	if _, err := st.db.ExecContext(ctx, `UPDATE workspaces SET instructions = 'You must test.' WHERE id = 'ws_default'`); err != nil {
		t.Fatal(err)
	}
	if err := st.markHardRules(ctx); err != nil {
		t.Fatal(err)
	}
	if got := read(); got != "You must test." {
		t.Fatalf("second run = %q", got)
	}
}
