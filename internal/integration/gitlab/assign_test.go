package gitlab

import "testing"

func TestParseAssigneeChangeIsAssigned(t *testing.T) {
	body := []byte(`{"object_kind":"issue","project":{"path_with_namespace":"acme/api","web_url":"https://gitlab.test/acme/api"},"object_attributes":{"iid":7,"title":"Fix","state":"opened","url":"https://gitlab.test/acme/api/-/issues/7","updated_at":"2026-01-01T00:00:00Z","action":"update"},"assignees":[{"name":"Bob"}],"changes":{"assignees":{"previous":[],"current":[{"name":"Bob"}]}},"user":{"name":"Alice"}}`)
	ev, err := (&Adapter{}).Parse(body)
	if err != nil {
		t.Fatal(err)
	}
	if ev.Kind != "assigned" {
		t.Fatalf("kind = %q, want assigned", ev.Kind)
	}
	if _, _, _, skip, err := (&Adapter{}).Normalize(ev); err != nil || skip != "" {
		t.Fatalf("normalize: skip=%q err=%v", skip, err)
	}
}
