package plane

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// RegisterWebhook creates a workspace webhook, scoped to the configured
// project when the instance names one.
func (a *Adapter) RegisterWebhook(ctx context.Context, cred integration.Credential, instance, url, secret string) (string, error) {
	id, _, err := a.RegisterWebhookWithSecret(ctx, cred, instance, url, secret)
	return id, err
}

// RegisterWebhookWithSecret creates the webhook and returns Plane's generated
// signing secret. Plane returns secret_key only in the create response.
func (a *Adapter) RegisterWebhookWithSecret(ctx context.Context, cred integration.Credential, instance, url, secret string) (string, string, error) {
	slug, project, err := splitInstance(instance)
	if err != nil {
		return "", "", err
	}
	payload := map[string]any{"url": url, "is_active": true}
	if project != "" {
		payload["project"] = project
	}
	body, _ := json.Marshal(payload)
	endpoint := a.apiAt(cred, "/workspaces/"+slug+"/webhooks/")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("X-API-Key", cred.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client().Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("plane webhook: status %d", resp.StatusCode)
	}
	var out struct {
		ID        string `json:"id"`
		SecretKey string `json:"secret_key"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", "", err
	}
	if out.ID == "" {
		out.ID = strings.TrimSpace(project + ":webhook")
	}
	signingSecret := out.SecretKey
	if signingSecret == "" {
		signingSecret = secret
	}
	return out.ID, signingSecret, nil
}
