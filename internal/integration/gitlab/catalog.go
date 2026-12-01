package gitlab

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"github.com/OpenSlash/tandemesh/internal/integration"
)

// catalogPages caps listing at 500 entries.
const catalogPages = 5

// ListWorkspaces implements integration.CatalogReader: the user's namespace
// and groups. A namespace groups projects and is not bound itself.
func (a *Adapter) ListWorkspaces(ctx context.Context, cred integration.Credential) ([]integration.CatalogItem, error) {
	var rows []struct {
		Name     string `json:"name"`
		FullPath string `json:"full_path"`
	}
	if err := a.pages(ctx, cred, a.base(cred)+"/api/v4/namespaces?", &rows); err != nil {
		return nil, err
	}
	out := make([]integration.CatalogItem, 0, len(rows))
	for _, row := range rows {
		out = append(out, integration.CatalogItem{ID: row.FullPath, Name: row.FullPath, Slug: row.FullPath})
	}
	return out, nil
}

// ListProjects implements integration.CatalogReader: projects in a group
// (with subgroups) or a user namespace.
func (a *Adapter) ListProjects(ctx context.Context, cred integration.Credential, namespace string) ([]integration.CatalogItem, error) {
	if namespace == "" {
		return nil, fmt.Errorf("gitlab: namespace is required")
	}
	var rows []struct {
		Name              string `json:"name"`
		PathWithNamespace string `json:"path_with_namespace"`
	}
	base := a.base(cred) + "/api/v4"
	err := a.pages(ctx, cred, base+"/groups/"+url.PathEscape(namespace)+"/projects?include_subgroups=true&", &rows)
	if status, ok := err.(statusError); ok && status == http.StatusNotFound {
		rows = nil
		err = a.pages(ctx, cred, base+"/users/"+url.PathEscape(namespace)+"/projects?", &rows)
	}
	if err != nil {
		return nil, err
	}
	out := make([]integration.CatalogItem, 0, len(rows))
	for _, row := range rows {
		out = append(out, integration.CatalogItem{
			ID: row.PathWithNamespace, Name: row.PathWithNamespace, Slug: row.Name, Instance: row.PathWithNamespace,
		})
	}
	return out, nil
}

type statusError int

func (e statusError) Error() string { return fmt.Sprintf("gitlab: status %d: catalog", int(e)) }

// pages appends every page of a JSON array endpoint into out (a *[]T).
func (a *Adapter) pages(ctx context.Context, cred integration.Credential, endpoint string, out any) error {
	var all []json.RawMessage
	for page := 1; page <= catalogPages; page++ {
		resp, err := a.do(ctx, http.MethodGet, fmt.Sprintf("%sper_page=100&page=%d", endpoint, page), cred, nil)
		if err != nil {
			return err
		}
		if resp.StatusCode >= 300 {
			resp.Body.Close()
			return statusError(resp.StatusCode)
		}
		var rows []json.RawMessage
		err = json.NewDecoder(resp.Body).Decode(&rows)
		resp.Body.Close()
		if err != nil {
			return fmt.Errorf("gitlab: decode catalog: %w", err)
		}
		all = append(all, rows...)
		if len(rows) < 100 {
			break
		}
	}
	raw, err := json.Marshal(all)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}
