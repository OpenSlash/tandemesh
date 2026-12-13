package store

import (
	"context"
	"fmt"
	"regexp"
	"strings"
)

// Notification titles used to carry what happened, in Chinese, ahead of what
// it was about. They name only the subject now and clients word the event
// from the type, so these prefixes come off; two of them also had a type of
// their own to move to.
var noticePrefixes = []struct{ typ, prefix, retype string }{
	{"run.succeeded", "已恢复正常：", "automation.recovered"},
	{"run.succeeded", "已完成：", ""},
	{"group.succeeded", "小组已完成：", ""},
	{"group.failed", "小组已完成，但改动没能推送：", "group.unpublished"},
	{"group.failed", "小组未完成：", ""},
	{"question.asked", "Agent 提问：", ""},
	{"run.failed", "运行失败：", ""},
	{"run.interrupted", "运行中断：", ""},
	{"approval.requested", "需要审批：", ""},
	{"plan.confirm", "确认方案：", ""},
	{"dispatch.failed", "任务执行失败：", ""},
	{"terminal.blocked", "终端等待你：", ""},
	{"terminal.error", "终端程序失败：", ""},
}

// failStreak is the old title of an automation that failed several times in
// a row; the count now follows the subject.
var failStreak = regexp.MustCompile(`^运行失败（连续 (\d+) 次）：(.*)$`)

const interruptedBody = "Its machine went away with no session to continue; it starts over on the next free machine."

// retitleNotices takes the old prefixes off notification titles. Titles
// without one are left alone, so it does nothing the second time.
func (s *Store) retitleNotices(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT id, type, title, body FROM notifications
		WHERE title LIKE '%：%' OR body LIKE '机器中途离开%'`)
	if err != nil {
		return fmt.Errorf("list notices: %w", err)
	}
	type fix struct{ id, typ, title, body string }
	var fixes []fix
	for rows.Next() {
		var f fix
		if err := rows.Scan(&f.id, &f.typ, &f.title, &f.body); err != nil {
			_ = rows.Close()
			return err
		}
		changed := false
		for _, p := range noticePrefixes {
			if f.typ == p.typ && strings.HasPrefix(f.title, p.prefix) {
				f.title = strings.TrimPrefix(f.title, p.prefix)
				if p.retype != "" {
					f.typ = p.retype
				}
				changed = true
				break
			}
		}
		if m := failStreak.FindStringSubmatch(f.title); f.typ == "run.failed" && m != nil {
			f.title, changed = m[2]+" ×"+m[1], true
		}
		if f.typ == "run.interrupted" && strings.HasPrefix(f.body, "机器中途离开") {
			f.body, changed = interruptedBody, true
		}
		if changed {
			fixes = append(fixes, f)
		}
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, f := range fixes {
		if _, err := s.db.ExecContext(ctx, `UPDATE notifications SET type = ?, title = ?, body = ? WHERE id = ?`,
			f.typ, f.title, f.body, f.id); err != nil {
			return fmt.Errorf("retitle notice %s: %w", f.id, err)
		}
	}
	return nil
}
