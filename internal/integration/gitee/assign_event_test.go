package gitee

import "testing"

func TestParseAssignActionIsAssigned(t *testing.T) {
	body := []byte(`{"hook_name":"issue_hooks","action":"assign","issue":{"number":"I7","title":"Fix it","assignee":{"login":"alice"},"state":"open","html_url":"https://gitee.com/acme/api/issues/I7","updated_at":"2026-12-01T00:00:00+08:00"},"repository":{"full_name":"acme/api"},"sender":{"login":"bob"}}`)
	ev, err := (&Adapter{}).Parse(body)
	if err != nil {
		t.Fatal(err)
	}
	if ev.Kind != "assigned" {
		t.Fatalf("kind = %q, want assigned", ev.Kind)
	}
}

func TestParseUnassignmentPresence(t *testing.T) {
	body := []byte(`{"hook_name":"issue_hooks","action":"update","issue":{"number":"I7","title":"Fix it","assignee":null,"state":"open","html_url":"https://gitee.com/acme/api/issues/I7","updated_at":"2026-12-01T00:00:00+08:00"},"repository":{"full_name":"acme/api"},"sender":{"login":"bob"}}`)
	ev, err := (&Adapter{}).Parse(body)
	if err != nil {
		t.Fatal(err)
	}
	if !ev.AssigneeKnown || ev.Assignee != "" {
		t.Fatalf("assignee = %q known=%v", ev.Assignee, ev.AssigneeKnown)
	}
	without := []byte(`{"hook_name":"issue_hooks","action":"update","issue":{"number":"I7","title":"Fix it","state":"open","html_url":"https://gitee.com/acme/api/issues/I7","updated_at":"2026-12-01T00:00:00+08:00"},"repository":{"full_name":"acme/api"},"sender":{"login":"bob"}}`)
	ev, err = (&Adapter{}).Parse(without)
	if err != nil {
		t.Fatal(err)
	}
	if ev.AssigneeKnown {
		t.Fatal("omitted assignee marked known")
	}
}
