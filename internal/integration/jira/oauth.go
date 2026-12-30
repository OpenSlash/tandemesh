package jira

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// atlassianAPI is where OAuth tokens are accepted. The site itself, such as
// https://acme.atlassian.net, takes only API tokens.
const atlassianAPI = "https://api.atlassian.com"

func isOAuth(cred integration.Credential) bool { return cred.Fields["auth"] == "oauth" }

// oauthEndpoint moves a request for a site to the address that accepts OAuth
// tokens for it. Any other address is refused: it must not see the token.
func (a *Adapter) oauthEndpoint(ctx context.Context, cred integration.Credential, endpoint string) (string, error) {
	if strings.HasPrefix(endpoint, atlassianAPI+"/ex/jira/") {
		return endpoint, nil
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", fmt.Errorf("jira: %w", err)
	}
	site := strings.ToLower(u.Scheme + "://" + u.Host)
	id, known := a.cloudIDs.Load(site)
	if !known {
		if id, err = a.findCloudID(ctx, cred, site); err != nil {
			return "", err
		}
		a.cloudIDs.Store(site, id)
	}
	return atlassianAPI + "/ex/jira/" + url.PathEscape(id.(string)) + u.RequestURI(), nil
}

// findCloudID asks which sites the token was granted and returns the ID of site.
func (a *Adapter) findCloudID(ctx context.Context, cred integration.Credential, site string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, atlassianAPI+"/oauth/token/accessible-resources", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+cred.AccessToken)
	req.Header.Set("Accept", "application/json")
	resp, err := a.client().Do(req)
	if err != nil {
		return "", fmt.Errorf("jira sites: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("jira sites: status %d", resp.StatusCode)
	}
	var sites []struct {
		ID  string `json:"id"`
		URL string `json:"url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&sites); err != nil {
		return "", fmt.Errorf("jira sites: %w", err)
	}
	granted := make([]string, 0, len(sites))
	for _, s := range sites {
		if strings.EqualFold(strings.TrimRight(s.URL, "/"), site) {
			return s.ID, nil
		}
		granted = append(granted, s.URL)
	}
	return "", fmt.Errorf("jira: this sign-in has no access to %s, only to: %s", site, strings.Join(granted, ", "))
}
