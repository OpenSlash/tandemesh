// Package teams posts Adaptive Cards to a Microsoft Teams channel through a
// Workflows webhook ("Post to a channel when a webhook request is
// received").
package teams

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/OpenSlash/tandemesh/pkg/integration"
	"github.com/OpenSlash/tandemesh/pkg/integration/sendonly"
)

// New builds the Teams integration. client may be nil.
func New(client *http.Client) *integration.Integration {
	return sendonly.New(sendonly.Service{
		ID: "teams", Name: "Microsoft Teams", Auth: integration.AuthNone,
		Fields: []integration.ConfigField{
			{Key: "webhookUrl", LabelKey: "providers.webhookUrl", HelpKey: "providers.teamsWebhookHelp", Type: "password", Required: true, Secret: true, Placeholder: "https://...logic.azure.com/workflows/..."},
		},
		Ready: func(cred integration.Credential) bool { return hook(cred) != "" },
		Check: check,
		Post:  post,
	}, client)
}

func hook(cred integration.Credential) string {
	return strings.TrimSpace(cred.Fields["webhookUrl"])
}

// check only validates the address: a Workflows webhook has no read
// endpoint, and posting to check it would leave a message in the channel.
func check(_ context.Context, _ *http.Client, cred integration.Credential) error {
	u, err := url.Parse(hook(cred))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return fmt.Errorf("teams: a webhook URL is required")
	}
	return nil
}

type element = map[string]any

func post(ctx context.Context, c *http.Client, cred integration.Credential, m sendonly.Message) (string, error) {
	body := []element{{"type": "TextBlock", "text": sendonly.Clip(m.Text, 4000), "wrap": true}}
	var actions []element
	if card := m.Approval; card != nil {
		body = []element{
			{"type": "TextBlock", "text": "Approval needed: " + sendonly.Clip(card.Tool, 200), "weight": "Bolder", "wrap": true},
			{"type": "TextBlock", "text": sendonly.Clip(card.Command, 3000), "fontType": "Monospace", "wrap": true},
		}
		if card.Risk != "" {
			body = append(body, element{"type": "TextBlock", "text": "Risk: " + card.Risk, "isSubtle": true})
		}
		actions = []element{
			{"type": "Action.OpenUrl", "title": "Approve", "url": card.ApproveURL},
			{"type": "Action.OpenUrl", "title": "Deny", "url": card.DenyURL},
		}
	}
	content := element{
		"$schema": "http://adaptivecards.io/schemas/adaptive-card.json",
		"type":    "AdaptiveCard", "version": "1.4", "body": body,
	}
	if actions != nil {
		content["actions"] = actions
	}
	payload := element{
		"type":        "message",
		"attachments": []element{{"contentType": "application/vnd.microsoft.card.adaptive", "content": content}},
	}
	if err := sendonly.JSON(ctx, c, http.MethodPost, hook(cred), payload, nil); err != nil {
		return "", fmt.Errorf("teams send: %w", err)
	}
	return "", nil
}
