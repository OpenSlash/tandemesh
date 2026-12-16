package github

import "testing"

func TestPullRequestIssueCommentIsSkipped(t *testing.T) {
	body := []byte(`{"action":"created","issue":{"number":7,"title":"fix","html_url":"https://github.com/acme/api/pull/7","updated_at":"2026-01-01T00:00:00Z","pull_request":{}},"comment":{"id":3,"body":"retry","user":{"login":"alice"}},"repository":{"full_name":"acme/api","html_url":"https://github.com/acme/api"},"sender":{"login":"alice"}}`)
	ev, err := (&Adapter{}).Parse(body)
	if err != nil {
		t.Fatal(err)
	}
	if ev.Kind != "skip" {
		t.Fatalf("kind = %q, want skip", ev.Kind)
	}
}
