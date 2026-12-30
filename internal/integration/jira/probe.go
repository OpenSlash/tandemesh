package jira

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// Probe checks the Jira site and credentials with the current-user endpoint.
func (a *Adapter) Probe(ctx context.Context, cred integration.Credential) error {
	base := strings.TrimRight(cred.BaseURL, "/")
	if base == "" && cred.Fields != nil {
		base = strings.TrimRight(cred.Fields["instance"], "/")
	}
	if base == "" {
		return fmt.Errorf("jira: site URL is required")
	}
	resp, err := a.do(ctx, http.MethodGet, base+"/rest/api/3/myself", cred, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("jira probe: status %d", resp.StatusCode)
	}
	return nil
}
