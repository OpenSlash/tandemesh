package github

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// AddLabel implements integration.LabelWriter. GitHub creates a label that
// the repository does not have yet.
func (a *Adapter) AddLabel(ctx context.Context, work domain.WorkRef, cred integration.Credential, label string) error {
	if cred.AccessToken == "" {
		return fmt.Errorf("github: missing token")
	}
	body, _ := json.Marshal(map[string][]string{"labels": {label}})
	endpoint := fmt.Sprintf("%s/repos/%s/issues/%s/labels", a.baseURLFor(cred), work.Instance, work.ID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+cred.AccessToken)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("github label: status %d", resp.StatusCode)
	}
	return nil
}
