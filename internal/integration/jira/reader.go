package jira

import (
	"context"
	"fmt"
	"strings"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// ListAssigned implements integration.Reader. Instance must be the Jira base
// URL, e.g. https://acme.atlassian.net.
func (a *Adapter) ListAssigned(ctx context.Context, cred integration.Credential, opts integration.ListOptions) ([]integration.WorkItem, error) {
	instance := strings.TrimRight(opts.Instance, "/")
	if instance == "" {
		instance = strings.TrimRight(cred.BaseURL, "/")
	}
	if instance == "" {
		return nil, fmt.Errorf("jira: instance is required")
	}
	limit := opts.Limit
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	items, err := a.searchIssues(ctx, cred, instance,
		"assignee = currentUser() AND resolution = Unresolved ORDER BY updated DESC", opts.Fields, 0, limit)
	if err != nil {
		return nil, fmt.Errorf("jira inbox: %w", err)
	}
	return items, nil
}
