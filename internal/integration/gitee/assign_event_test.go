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
