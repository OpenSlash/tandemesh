package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/OpenSlash/tandemesh/internal/integration"
)

// catalogPages caps repository listing at 500 repositories.
const catalogPages = 5

type catalogRepo struct {
	FullName string `json:"full_name"`
	Name     string `json:"name"`
	Owner    struct {
		Login string `json:"login"`
	} `json:"owner"`
}

// ListWorkspaces implements integration.CatalogReader: the owners (user and
// organizations) of the repositories the token can reach. An owner groups
// repositories and is not bound itself.
func (a *Adapter) ListWorkspaces(ctx context.Context, cred integration.Credential) ([]integration.CatalogItem, error) {
	repos, err := a.catalogRepos(ctx, cred)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := []integration.CatalogItem{}
	for _, repo := range repos {
		owner := repo.Owner.Login
		if owner == "" || seen[strings.ToLower(owner)] {
			continue
		}
		seen[strings.ToLower(owner)] = true
		out = append(out, integration.CatalogItem{ID: owner, Name: owner, Slug: owner})
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

// ListProjects implements integration.CatalogReader: the owner's repositories.
func (a *Adapter) ListProjects(ctx context.Context, cred integration.Credential, owner string) ([]integration.CatalogItem, error) {
	if owner == "" {
		return nil, fmt.Errorf("github: owner is required")
	}
	repos, err := a.catalogRepos(ctx, cred)
	if err != nil {
		return nil, err
	}
	out := []integration.CatalogItem{}
	for _, repo := range repos {
		if strings.EqualFold(repo.Owner.Login, owner) {
			out = append(out, integration.CatalogItem{ID: repo.FullName, Name: repo.Name, Slug: repo.Name, Instance: repo.FullName})
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

// catalogRepos lists repositories for a user token, or for a GitHub App
// installation token, which cannot call /user/repos.
func (a *Adapter) catalogRepos(ctx context.Context, cred integration.Credential) ([]catalogRepo, error) {
	if cred.AccessToken == "" {
		return nil, fmt.Errorf("github: missing token")
	}
	base := a.baseURLFor(cred)
	repos, status, err := a.repoPages(ctx, cred, base+"/user/repos?affiliation=owner,collaborator,organization_member&sort=full_name", false)
	if status == http.StatusForbidden || status == http.StatusUnauthorized {
		return a.installationRepos(ctx, cred, base)
	}
	return repos, err
}

func (a *Adapter) installationRepos(ctx context.Context, cred integration.Credential, base string) ([]catalogRepo, error) {
	repos, _, err := a.repoPages(ctx, cred, base+"/installation/repositories?", true)
	return repos, err
}

func (a *Adapter) repoPages(ctx context.Context, cred integration.Credential, endpoint string, wrapped bool) ([]catalogRepo, int, error) {
	sep := "&"
	if strings.HasSuffix(endpoint, "?") {
		sep = ""
	}
	var all []catalogRepo
	for page := 1; page <= catalogPages; page++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s%sper_page=100&page=%d", endpoint, sep, page), nil)
		if err != nil {
			return nil, 0, err
		}
		req.Header.Set("Authorization", "Bearer "+cred.AccessToken)
		req.Header.Set("Accept", "application/vnd.github+json")
		resp, err := a.client().Do(req)
		if err != nil {
			return nil, 0, err
		}
		var rows []catalogRepo
		if resp.StatusCode >= 300 {
			resp.Body.Close()
			return nil, resp.StatusCode, fmt.Errorf("github: status %d: list repositories", resp.StatusCode)
		}
		if wrapped {
			var body struct {
				Repositories []catalogRepo `json:"repositories"`
			}
			err = json.NewDecoder(resp.Body).Decode(&body)
			rows = body.Repositories
		} else {
			err = json.NewDecoder(resp.Body).Decode(&rows)
		}
		resp.Body.Close()
		if err != nil {
			return nil, 0, fmt.Errorf("github: decode repositories: %w", err)
		}
		all = append(all, rows...)
		if len(rows) < 100 {
			break
		}
	}
	return all, http.StatusOK, nil
}
