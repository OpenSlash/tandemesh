package linear

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// ListWorkspaces implements integration.CatalogReader: the token's
// organization, which groups teams and is not bound itself.
func (a *Adapter) ListWorkspaces(ctx context.Context, cred integration.Credential) ([]integration.CatalogItem, error) {
	var out struct {
		Organization struct {
			Name   string `json:"name"`
			URLKey string `json:"urlKey"`
		} `json:"organization"`
	}
	if err := a.graphql(ctx, cred, `query { organization { name urlKey } }`, nil, &out); err != nil {
		return nil, err
	}
	org := out.Organization
	return []integration.CatalogItem{{ID: org.URLKey, Name: org.Name, Slug: org.URLKey}}, nil
}

// ListProjects implements integration.CatalogReader: teams, bound by key.
func (a *Adapter) ListProjects(ctx context.Context, cred integration.Credential, _ string) ([]integration.CatalogItem, error) {
	var out struct {
		Teams struct {
			Nodes []struct {
				Key  string `json:"key"`
				Name string `json:"name"`
			} `json:"nodes"`
		} `json:"teams"`
	}
	if err := a.graphql(ctx, cred, `query { teams(first: 250) { nodes { key name } } }`, nil, &out); err != nil {
		return nil, err
	}
	items := make([]integration.CatalogItem, 0, len(out.Teams.Nodes))
	for _, team := range out.Teams.Nodes {
		items = append(items, integration.CatalogItem{ID: team.Key, Name: fmt.Sprintf("%s · %s", team.Key, team.Name), Slug: team.Key, Instance: team.Key})
	}
	return items, nil
}

// graphql posts a query and decodes its data into out.
func (a *Adapter) graphql(ctx context.Context, cred integration.Credential, query string, variables map[string]any, out any) error {
	if cred.AccessToken == "" {
		return fmt.Errorf("linear: missing token")
	}
	body, err := json.Marshal(map[string]any{"query": query, "variables": variables})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL(), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", authorization(cred.AccessToken))
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("linear: status %d: graphql", resp.StatusCode)
	}
	var envelope struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		return fmt.Errorf("linear: decode: %w", err)
	}
	if len(envelope.Errors) > 0 {
		return fmt.Errorf("linear: %s", envelope.Errors[0].Message)
	}
	return json.Unmarshal(envelope.Data, out)
}
