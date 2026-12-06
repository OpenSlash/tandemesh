package gitee

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

const (
	pageSize     = 100
	catalogPages = 5
)

// CurrentAccount implements integration.AccountReader.
func (a *Adapter) CurrentAccount(ctx context.Context, cred integration.Credential) (integration.Account, error) {
	var user struct {
		ID    int64  `json:"id"`
		Login string `json:"login"`
		Email string `json:"email"`
	}
	if err := a.call(ctx, http.MethodGet, a.api(cred)+"/user", cred, nil, &user); err != nil {
		return integration.Account{}, fmt.Errorf("gitee current user: %w", err)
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
		Login string `json:"login"`
	}
	if err := a.pages(ctx, cred, a.api(cred)+"/user/orgs?", &orgs); err != nil {
		return nil, fmt.Errorf("gitee orgs: %w", err)
	}
	out := []integration.CatalogItem{{ID: account.Login, Name: account.Login, Slug: account.Login}}
	for _, org := range orgs {
		out = append(out, integration.CatalogItem{ID: org.Login, Name: org.Login, Slug: org.Login})
	}
	return out, nil
}

// ListProjects implements integration.CatalogReader: an organization's
// repositories, or the user's own (private ones included).
func (a *Adapter) ListProjects(ctx context.Context, cred integration.Credential, owner string) ([]integration.CatalogItem, error) {
	if owner == "" {
		return nil, fmt.Errorf("gitee: owner is required")
	}
	account, err := a.CurrentAccount(ctx, cred)
	if err != nil {
		return nil, err
	}
	endpoint := a.api(cred) + "/orgs/" + url.PathEscape(owner) + "/repos?type=all&"
	if owner == account.Login {
		endpoint = a.api(cred) + "/user/repos?type=personal&"
	}
	var rows []struct {
		Name     string `json:"name"`
		FullName string `json:"full_name"`
	}
	if err := a.pages(ctx, cred, endpoint, &rows); err != nil {
		return nil, fmt.Errorf("gitee repos of %s: %w", owner, err)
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
		if err := a.call(ctx, http.MethodGet, fmt.Sprintf("%sper_page=%d&page=%d", endpoint, pageSize, page), cred, nil, &rows); err != nil {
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
