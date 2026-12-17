package store

import (
	"context"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func assigneeEvents(t *testing.T, s *Store, taskID string) []*domain.TaskEvent {
	t.Helper()
	all, err := s.ListTaskEvents(context.Background(), taskID)
	if err != nil {
		t.Fatal(err)
	}
	var out []*domain.TaskEvent
	for _, e := range all {
		if e.Type == "task.assignee" {
			out = append(out, e)
		}
	}
	return out
}

func TestAssigningATaskRecordsOnlyChanges(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	work := domain.WorkRef{Provider: "github", Instance: "acme/api", Type: "issue", ID: "7"}
	task, err := s.EnsureTask(ctx, work, domain.Snapshot{Title: "t"})
	if err != nil {
		t.Fatal(err)
	}
	if got := assigneeEvents(t, s, task.ID); len(got) != 0 {
		t.Fatalf("a new task has %d assignments", len(got))
	}
	rule := AssignedBy{Via: AssignedByRule, Name: "bugs"}
	if err := s.SetTaskAssignee(ctx, task.ID, "agent_a", rule); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTaskAssignee(ctx, task.ID, "agent_a", rule); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTaskAssigneeGroup(ctx, task.ID, "grp_1", AssignedBy{Actor: "me"}); err != nil {
		t.Fatal(err)
	}
	got := assigneeEvents(t, s, task.ID)
	if len(got) != 2 {
		t.Fatalf("assignments = %d, want 2 (the repeat is no change)", len(got))
	}
	if got[0].Payload["agentId"] != "agent_a" || got[0].Payload["via"] != AssignedByRule || got[0].Payload["viaName"] != "bugs" {
		t.Fatalf("first = %v", got[0].Payload)
	}
	if got[1].Payload["groupId"] != "grp_1" || got[1].Actor != "me" || got[1].Payload["via"] != AssignedByHand {
		t.Fatalf("second = %v by %q", got[1].Payload, got[1].Actor)
	}
}

func TestPlatformReassignmentIsRecordedOnSync(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	if err := s.UpsertMemberIdentity(ctx, &domain.MemberIdentity{ID: "mi_1", MemberID: "me", Provider: "plane", ExternalID: "u1", Login: "jo"}); err != nil {
		t.Fatal(err)
	}
	work := domain.WorkRef{Provider: "plane", Instance: "p", Type: "issue", ID: "9"}
	task, err := s.EnsureTask(ctx, work, domain.Snapshot{Title: "t"})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := s.EnsureTask(ctx, work, domain.Snapshot{Title: "t", Assignee: "jo"}); err != nil {
			t.Fatal(err)
		}
	}
	got := assigneeEvents(t, s, task.ID)
	if len(got) != 1 {
		t.Fatalf("assignments = %d, want 1", len(got))
	}
	p := got[0].Payload
	if p["assignee"] != "jo" || p["memberId"] != "me" || p["via"] != AssignedByPlatform || p["provider"] != "plane" {
		t.Fatalf("payload = %v", p)
	}
}
