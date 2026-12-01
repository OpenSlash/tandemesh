package jira

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/OpenSlash/tandemesh/internal/integration"
)

// ListWorkspaces implements integration.CatalogReader. Jira binds a whole
// site: tasks are keyed by the site URL, which every Jira call is made
// against, so the site is the only bindable item.
func (a *Adapter) ListWorkspaces(_ context.Context, cred integration.Credential) ([]integration.CatalogItem, error) {
	base := strings.TrimRight(cred.BaseURL, "/")
	if base == "" {
		return nil, fmt.Errorf("jira: base URL is required")
	}
	name := base
	if u, err := url.Parse(base); err == nil && u.Host != "" {
		name = u.Host + strings.TrimRight(u.Path, "/")
	}
	return []integration.CatalogItem{{ID: base, Name: name, Slug: base, Instance: base}}, nil
}

// ListProjects implements integration.CatalogReader. A site has no smaller
// bindable unit, so there are no projects to pick.
func (a *Adapter) ListProjects(context.Context, integration.Credential, string) ([]integration.CatalogItem, error) {
	return []integration.CatalogItem{}, nil
}
