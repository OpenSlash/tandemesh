package api

import (
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func TestCanonicalEventKind(t *testing.T) {
	cases := []struct{ provider, raw, want string }{
		{"jira", "jira:issue_created", "created"},
		{"jira", "jira:issue_updated", "updated"},
		{"linear", "create", "created"},
		{"linear", "update", "updated"},
		{"gitlab", "open", "created"},
		{"gitlab", "update", "updated"},
		{"plane", "create", "created"},
		{"plane", "update", "updated"},
		{"github", "opened", "created"},
		{"github", "edited", "updated"},
		{"gitea", "created", "created"},
		{"gitea", "edited", "updated"},
		{"gitee", "opened", "created"},
		{"gitee", "edited", "updated"},
		{"jira", "jira:issue_deleted", "jira:issue_deleted"},
	}
	for _, c := range cases {
		if got := canonicalEventKind(c.provider, c.raw); got != c.want {
			t.Errorf("%s/%s = %q, want %q", c.provider, c.raw, got, c.want)
		}
	}
}

func TestAutomationTriggerUsesCanonicalKind(t *testing.T) {
	cases := []struct {
		name     string
		provider string
		kind     string
		trigger  string
		assignee string
		wantSkip string
	}{
		{"jira created", "jira", "jira:issue_created", domain.TriggerCreated, "", ""},
		{"jira updated", "jira", "jira:issue_updated", domain.TriggerUpdated, "", ""},
		{"linear created", "linear", "create", domain.TriggerCreated, "", ""},
		{"linear updated", "linear", "update", domain.TriggerUpdated, "", ""},
		{"gitlab created", "gitlab", "open", domain.TriggerCreated, "", ""},
		{"gitlab updated", "gitlab", "update", domain.TriggerUpdated, "", ""},
		{"plane created", "plane", "create", domain.TriggerCreated, "", ""},
		{"plane updated", "plane", "update", domain.TriggerUpdated, "", ""},
		{"github opened", "github", "opened", domain.TriggerCreated, "", ""},
		{"github edited", "github", "edited", domain.TriggerUpdated, "", ""},
		{"created rejects update", "jira", "jira:issue_updated", domain.TriggerCreated, "", "SKIP_CREATED_ONLY"},
		{"assign explicit", "github", "assigned", domain.TriggerAssign, "alice", ""},
		{"assign ignores plain update", "jira", "jira:issue_updated", domain.TriggerAssign, "alice", "SKIP_TRIGGER"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			auto := &domain.Automation{TriggerKind: c.trigger, AgentID: "agent", Enabled: true}
			in := inboundEvent{
				ev:   integration.Event{Kind: c.kind, Assignee: c.assignee, Text: "/tandemesh"},
				work: domain.WorkRef{Provider: c.provider, Instance: "acme/api", Type: "issue", ID: "1"},
			}
			if got := automationSkip(auto, in); got != c.wantSkip {
				t.Fatalf("skip = %q, want %q", got, c.wantSkip)
			}
		})
	}
}
