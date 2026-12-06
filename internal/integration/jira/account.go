package jira

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// CurrentAccount implements integration.AccountReader for a site token.
func (a *Adapter) CurrentAccount(ctx context.Context, cred integration.Credential) (integration.Account, error) {
	base := strings.TrimRight(cred.BaseURL, "/")
	if base == "" {
		base = strings.TrimRight(cred.Fields["instance"], "/")
	}
	if base == "" {
		return integration.Account{}, fmt.Errorf("jira: site URL is required")
	}
	resp, err := a.do(ctx, http.MethodGet, base+"/rest/api/3/myself", cred, nil)
	if err != nil {
		return integration.Account{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return integration.Account{}, fmt.Errorf("jira: current user: status %d", resp.StatusCode)
	}
	var user struct {
		AccountID    string `json:"accountId"`
		DisplayName  string `json:"displayName"`
		EmailAddress string `json:"emailAddress"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&user); err != nil {
		return integration.Account{}, fmt.Errorf("jira: decode current user: %w", err)
	}
	return integration.Account{ID: user.AccountID, Login: user.DisplayName, Email: user.EmailAddress}, nil
}
