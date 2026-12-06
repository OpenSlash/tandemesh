// Command webhook-plugin is an example out-of-process integration plugin:
// a chat platform that posts approval cards and reminders as JSON to any
// HTTP endpoint. It uses only the public packages, as a plugin built
// outside this repository would.
//
//	go build -o ~/.tandemesh/plugins/webhook ./examples/webhook-plugin
//
// The plane starts every executable in its plugin directory at start-up.
package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"

	"github.com/OpenSlash/tandemesh/pkg/integration"
	"github.com/OpenSlash/tandemesh/pkg/integration/remote"
	"github.com/OpenSlash/tandemesh/pkg/integration/sendonly"
)

func main() {
	plugin := sendonly.New(sendonly.Service{
		ID: "webhook", Name: "Generic webhook", Auth: integration.AuthNone,
		Fields: []integration.ConfigField{{
			Key: "webhookUrl", Label: "Endpoint URL", Type: "password", Required: true, Secret: true,
			Placeholder: "https://example.com/hooks/tandemesh",
			Help:        `Receives POST requests with {"text": "...", "approval": {...}}.`,
		}},
		Ready: func(cred integration.Credential) bool { return endpoint(cred) != "" },
		Check: func(_ context.Context, _ *http.Client, cred integration.Credential) error {
			u, err := url.Parse(endpoint(cred))
			if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
				return fmt.Errorf("webhook: an http(s) endpoint URL is required")
			}
			return nil
		},
		Post: func(ctx context.Context, c *http.Client, cred integration.Credential, m sendonly.Message) (string, error) {
			body := map[string]any{"text": m.Text}
			if m.Approval != nil {
				body["approval"] = m.Approval
			}
			return "", sendonly.JSON(ctx, c, http.MethodPost, endpoint(cred), body, nil)
		},
	}, nil)
	if err := remote.Serve(plugin); err != nil {
		log.Fatal(err)
	}
}

func endpoint(cred integration.Credential) string {
	return strings.TrimSpace(cred.Fields["webhookUrl"])
}
