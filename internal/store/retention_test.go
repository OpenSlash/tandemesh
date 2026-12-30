package store

import (
	"context"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestClearRunDetailsKeepsReplyAndMilestones(t *testing.T) {
	for _, tc := range []struct {
		name  string
		reply []map[string]any
		typ   string
		want  []string
	}{
		{"streamed", []map[string]any{piece("b", "all "), piece("b", "done")}, "agent.message", []string{"all ", "done"}},
		{"whole", []map[string]any{{"text": "all done", "role": "assistant"}}, "agent.message.complete", []string{"all done"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			st := openDeliveryStore(t)
			now := time.Now()
			fragmentRun(t, st, "run_1", domain.RunSucceeded, now.Add(-40*24*time.Hour))
			say := func(role, kind, text string) {
				if _, err := st.AppendSessionMessage(ctx, &domain.SessionMessage{SessionID: "ses_1", RunID: "run_1", Role: role, Kind: kind, Text: text}); err != nil {
					t.Fatal(err)
				}
			}
			add := func(typ string, payload map[string]any) {
				if _, err := st.AppendEvent(ctx, "run_1", typ, payload); err != nil {
					t.Fatal(err)
				}
			}
			say("user", "text", "please")
			add("run.started", nil)
			if tc.name == "streamed" {
				add("agent.message", piece("a", "looking"))
			} else {
				add("agent.message.complete", map[string]any{"text": "looking", "role": "assistant"})
			}
			say("assistant", "message.chunk", "looking")
			add("tool.call", map[string]any{"name": "cat secret.go"})
			say("assistant", "tool", "cat secret.go")
			add("tool.result", map[string]any{"output": "code"})
			say("system", "result", "code")
			for _, p := range tc.reply {
				add(tc.typ, p)
				say("assistant", "message.chunk", p["text"].(string))
			}
			add("agent.message", map[string]any{"text": "prompt finished: end_turn"})
			add("workspace.diff", map[string]any{"diff": "code"})
			add("run.finished", map[string]any{"status": "succeeded"})

			ok, err := st.ClearRunDetails(ctx, "run_1", now.Add(-30*24*time.Hour))
			if err != nil || !ok {
				t.Fatalf("cleared = %v err=%v", ok, err)
			}
			events, err := st.ListEvents(ctx, "run_1", 0)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, ev := range events {
				text, _ := ev.Payload["text"].(string)
				got = append(got, ev.Type+":"+text)
			}
			want := []string{"run.started:"}
			for _, text := range tc.want {
				want = append(want, tc.typ+":"+text)
			}
			want = append(want, "agent.message:prompt finished: end_turn", "run.finished:")
			sameStrings(t, "events", got, want)

			messages, err := st.ListSessionMessagesAfter(ctx, "ses_1", "", 50)
			if err != nil {
				t.Fatal(err)
			}
			got = nil
			for _, m := range messages {
				got = append(got, m.Text)
			}
			sameStrings(t, "messages", got, append([]string{"please"}, tc.want...))
			run, err := st.GetRun(ctx, "run_1")
			if err != nil || run.DetailsClearedAt == nil {
				t.Fatalf("run = %+v err=%v", run, err)
			}
		})
	}
}

func sameStrings(t *testing.T, what string, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s = %q, want %q", what, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%s = %q, want %q", what, got, want)
		}
	}
}

func TestClearableRuns(t *testing.T) {
	now := time.Now()
	old, cutoff := now.Add(-40*24*time.Hour), now.Add(-30*24*time.Hour)
	for _, tc := range []struct {
		name  string
		setup string
		args  []any
		want  int
	}{
		{"old and quiet", ``, nil, 1},
		{"still running", `UPDATE runs SET status = 'running'`, nil, 0},
		{"ended recently", `UPDATE runs SET ended_at_ms = ?`, []any{ms(now)}, 0},
		{"already cleared", `UPDATE runs SET details_cleared_at_ms = 1`, nil, 0},
		{"session in use", `INSERT INTO agent_sessions (id, created_at_ms, updated_at_ms) VALUES ('ses_1', 0, ?)`, []any{ms(now)}, 0},
		{"question open", `INSERT INTO agent_questions (id, session_id, run_id, question, created_at_ms) VALUES ('q', 'ses_1', 'run_1', '?', 0)`, nil, 0},
		{"latest of an open task", `UPDATE runs SET task_id = (SELECT id FROM tasks WHERE title = 'open')`, nil, 0},
		{"of a finished task", `UPDATE runs SET task_id = (SELECT id FROM tasks WHERE title = 'done')`, nil, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			st := openDeliveryStore(t)
			for _, title := range []string{"open", "done"} {
				task, err := st.EnsureTaskIn(ctx, "ws", domain.WorkRef{Provider: "local", Type: "issue", ID: title}, domain.Snapshot{Title: title})
				if err != nil {
					t.Fatal(err)
				}
				if title == "done" {
					if err := st.SetTaskStatus(ctx, task.ID, domain.TaskDone); err != nil {
						t.Fatal(err)
					}
				}
			}
			fragmentRun(t, st, "run_1", domain.RunSucceeded, old)
			if tc.setup != "" {
				if _, err := st.DB().ExecContext(ctx, tc.setup, tc.args...); err != nil {
					t.Fatal(err)
				}
			}
			if n, err := st.CountClearableRuns(ctx, cutoff); err != nil || n != tc.want {
				t.Fatalf("clearable = %d err=%v, want %d", n, err, tc.want)
			}
			if ok, err := st.ClearRunDetails(ctx, "run_1", cutoff); err != nil || ok != (tc.want == 1) {
				t.Fatalf("cleared = %v err=%v", ok, err)
			}
		})
	}
}

func TestCompactReturnsFreeSpace(t *testing.T) {
	ctx := context.Background()
	st := openDeliveryStore(t)
	if _, err := st.DB().ExecContext(ctx, `INSERT INTO webhook_deliveries (id, provider, automation_id, body, created_at_ms) VALUES ('d', 'p', '', hex(randomblob(2000000)), 0)`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ClearWebhookBodies(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	before, free, _, err := st.StorageSize(ctx)
	if err != nil || free < 3_000_000 {
		t.Fatalf("free = %d err=%v", free, err)
	}
	if err := st.Compact(ctx); err != nil {
		t.Fatal(err)
	}
	after, free, _, err := st.StorageSize(ctx)
	if err != nil || free != 0 || after > before-3_000_000 {
		t.Fatalf("size %d -> %d, free %d err=%v", before, after, free, err)
	}
}
