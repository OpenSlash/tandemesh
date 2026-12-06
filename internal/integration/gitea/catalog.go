package gitea

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// Gitea caps a page at its MAX_RESPONSE_ITEMS (50 by default); catalogPages
// caps listing at 500 entries.
const (
	pageSize     = 50
	catalogPages = 10
)

// CurrentAccount implements integration.AccountReader.
func (a *Adapter) CurrentAccount(ctx context.Context, cred integration.Credential) (integration.Account, error) {
	var user struct {
		ID    int64  `json:"id"`
		Login string `json:"login"`
		Email string `json:"email"`
	}
	if err := a.call(ctx, http.MethodGet, a.api(cred)+"/user", cred, nil, &user); err != nil {
		return integration.Account{}, fmt.Errorf("gitea current user: %w", err)
	}
	return integration.Account{ID: strconv.FormatInt(user.ID, 10), Login: user.Login, Email: user.Email}, nil
}

// ListWorkspaces implements integration.CatalogReader: the user and their
// organizations, which group repositories and are not bound themselves.
func (a *Adapter) ListWorkspaces(ctx context.Context, cred integration.Credential) ([]integration.CatalogItem, error) {
	account, err := a.CurrentAccount(ctx, cred)
	if err != nil {
		return nil, err
	}
	var orgs []struct {
		Username string `json:"username"`
	}
	if err := a.pages(ctx, cred, a.api(cred)+"/user/orgs?", &orgs); err != nil {
		return nil, fmt.Errorf("gitea orgs: %w", err)
	}
	out := []integration.CatalogItem{{ID: account.Login, Name: account.Login, Slug: account.Login}}
	for _, org := range orgs {
		out = append(out, integration.CatalogItem{ID: org.Username, Name: org.Username, Slug: org.Username})
	}
	return out, nil
}

// ListProjects implements integration.CatalogReader: an organization's or
// user's repositories.
func (a *Adapter) ListProjects(ctx context.Context, cred integration.Credential, owner string) ([]integration.CatalogItem, error) {
	if owner == "" {
		return nil, fmt.Errorf("gitea: owner is required")
	}
	var rows []struct {
		Name     string `json:"name"`
		FullName string `json:"full_name"`
	}
	api := a.api(cred)
	err := a.pages(ctx, cred, api+"/orgs/"+url.PathEscape(owner)+"/repos?", &rows)
	if status, ok := err.(statusError); ok && status == http.StatusNotFound {
		rows = nil
		err = a.pages(ctx, cred, api+"/users/"+url.PathEscape(owner)+"/repos?", &rows)
	}
	if err != nil {
		return nil, fmt.Errorf("gitea repos of %s: %w", owner, err)
	}
	out := make([]integration.CatalogItem, 0, len(rows))
	for _, row := range rows {
		out = append(out, integration.CatalogItem{ID: row.FullName, Name: row.FullName, Slug: row.Name, Instance: row.FullName})
	}
	return out, nil
}

// pages appends every page of a JSON array endpoint into out (a *[]T).
func (a *Adapter) pages(ctx context.Context, cred integration.Credential, endpoint string, out any) error {
	var all []json.RawMessage
	for page := 1; page <= catalogPages; page++ {
		var rows []json.RawMessage
		if err := a.call(ctx, http.MethodGet, fmt.Sprintf("%slimit=%d&page=%d", endpoint, pageSize, page), cred, nil, &rows); err != nil {
			return err
		}
		all = append(all, rows...)
		if len(rows) < pageSize {
			break
		}
	}
	raw, err := json.Marshal(all)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}
