package jira

import (
	"context"
	"fmt"
	"strings"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// SearchIssues implements integration.ImportReader.
func (a *Adapter) SearchIssues(ctx context.Context, cred integration.Credential, instance, jql string, limit int) ([]integration.WorkItem, error) {
	return a.SearchIssuesPage(ctx, cred, instance, jql, 0, limit)
}

// SearchIssuesPage implements integration.ImportPager.
func (a *Adapter) SearchIssuesPage(ctx context.Context, cred integration.Credential, instance, jql string, startAt, limit int) ([]integration.WorkItem, error) {
	instance = strings.TrimRight(instance, "/")
	if instance == "" {
		return nil, fmt.Errorf("jira: instance is required")
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if strings.TrimSpace(jql) == "" {
		return nil, fmt.Errorf("jira: jql is required")
	}
	items, err := a.searchIssues(ctx, cred, instance, jql, nil, startAt, limit)
	if err != nil {
		return nil, fmt.Errorf("jira import: %w", err)
	}
	return items, nil
}
