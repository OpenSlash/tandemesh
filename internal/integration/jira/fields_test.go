package jira

import "testing"

func TestProjectFields(t *testing.T) {
	got := projectFields([]string{"bug"}, "High", []string{"API"}, []string{"1.2"})
	want := []string{"bug", "priority:High", "component:API", "fixVersion:1.2"}
	if len(got) != len(want) {
		t.Fatalf("got = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got = %v, want = %v", got, want)
		}
	}
}

func TestParseProjectsJiraFields(t *testing.T) {
	body := []byte(`{"webhookEvent":"jira:issue_updated","issue":{"key":"ENG-1","self":"https://acme.atlassian.net/rest/api/2/issue/1","fields":{"summary":"Fix","updated":"2026-01-01T00:00:00.000+0000","labels":["bug"],"priority":{"name":"High"},"components":[{"name":"API"}],"fixVersions":[{"name":"1.2"}]}},"user":{"displayName":"Alice"}}`)
	ev, err := (&Adapter{}).Parse(body)
	if err != nil {
		t.Fatal(err)
	}
	if len(ev.Labels) != 4 || ev.Labels[1] != "priority:High" {
		t.Fatalf("labels = %v", ev.Labels)
	}
	if got := ev.Fields; got["priority"][0] != "High" || got["components"][0] != "API" || got["fixVersions"][0] != "1.2" {
		t.Fatalf("fields = %v", got)
	}
}

func TestParseAttachments(t *testing.T) {
	body := []byte(`{"webhookEvent":"jira:issue_updated","issue":{"key":"ENG-1","self":"https://acme.atlassian.net/rest/api/2/issue/1","fields":{"summary":"Fix","updated":"2026-01-01T00:00:00.000+0000","attachment":[{"id":"10001","filename":"spec.pdf","content":"https://example.test/spec.pdf","mimeType":"application/pdf","size":42,"author":{"displayName":"Alice"}}]}}}`)
	ev, err := (&Adapter{}).Parse(body)
	if err != nil {
		t.Fatal(err)
	}
	if len(ev.Attachments) != 1 || ev.Attachments[0].Name != "spec.pdf" || ev.Attachments[0].Size != 42 {
		t.Fatalf("attachments = %+v", ev.Attachments)
	}
}

func TestParseAssigneeChangeIsAssigned(t *testing.T) {
	body := []byte(`{"webhookEvent":"jira:issue_updated","issue":{"key":"ENG-1","self":"https://acme.atlassian.net/rest/api/2/issue/1","fields":{"summary":"Fix","updated":"2026-01-01T00:00:00.000+0000"}},"user":{"displayName":"Alice"},"changelog":{"items":[{"field":"assignee"}]}}`)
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

func TestParseExplicitlyClearedFields(t *testing.T) {
	body := []byte(`{"webhookEvent":"jira:issue_updated","issue":{"key":"ENG-1","self":"https://acme.atlassian.net/rest/api/2/issue/1","fields":{"summary":"Fix","updated":"2026-01-01T00:00:00.000+0000","priority":null,"components":[],"fixVersions":[],"assignee":null,"attachment":[]}},"user":{"displayName":"Alice"}}`)
	ev, err := (&Adapter{}).Parse(body)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"priority", "components", "fixVersions"} {
		values, ok := ev.Fields[key]
		if !ok || len(values) != 0 {
			t.Fatalf("field %s = %#v (present=%v), want explicit empty list", key, values, ok)
		}
	}
	if !ev.AssigneeKnown || !ev.AttachmentsKnown {
		t.Fatalf("known flags: assignee=%v attachments=%v", ev.AssigneeKnown, ev.AttachmentsKnown)
	}
}

func TestSparseCommentDoesNotClaimAttachmentsOrAssignee(t *testing.T) {
	body := []byte(`{"webhookEvent":"comment_created","issue":{"key":"ENG-1","self":"https://acme.atlassian.net/rest/api/2/issue/1","fields":{"summary":"Fix","updated":"2026-01-01T00:00:00.000+0000"}},"user":{"displayName":"Alice"},"comment":{"id":"c1","body":"retry","author":{"displayName":"Alice"}}}`)
	ev, err := (&Adapter{}).Parse(body)
	if err != nil {
		t.Fatal(err)
	}
	if ev.Kind != "comment" || ev.AttachmentsKnown || ev.AssigneeKnown {
		t.Fatalf("event = %+v", ev)
	}
	if len(ev.Fields) != 0 {
		t.Fatalf("fields = %v, want none", ev.Fields)
	}
}
