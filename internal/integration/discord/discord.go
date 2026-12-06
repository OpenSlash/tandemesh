// Package discord posts to a Discord channel through a channel webhook.
package discord

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/OpenSlash/tandemesh/pkg/integration"
	"github.com/OpenSlash/tandemesh/pkg/integration/sendonly"
)

// New builds the Discord integration. client may be nil.
func New(client *http.Client) *integration.Integration {
	return sendonly.New(sendonly.Service{
		ID: "discord", Name: "Discord", Auth: integration.AuthNone,
		Fields: []integration.ConfigField{
			{Key: "webhookUrl", LabelKey: "providers.webhookUrl", HelpKey: "providers.discordWebhookHelp", Type: "password", Required: true, Secret: true, Placeholder: "https://discord.com/api/webhooks/..."},
		},
		Ready: func(cred integration.Credential) bool { return hook(cred) != "" },
		Check: check,
		Post:  post,
		Edit:  edit,
	}, client)
}

func hook(cred integration.Credential) string {
	return strings.TrimSpace(cred.Fields["webhookUrl"])
}

// check reads the webhook, which Discord serves without posting.
func check(ctx context.Context, c *http.Client, cred integration.Credential) error {
	if hook(cred) == "" {
		return fmt.Errorf("discord: webhook URL is required")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, hook(cred), nil)
	if err != nil {
		return fmt.Errorf("discord: %w", err)
	}
	if _, err := sendonly.Do(c, req); err != nil {
		return fmt.Errorf("discord webhook: %w", err)
	}
	return nil
}

type embed struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Color       int    `json:"color"`
}

type payload struct {
	Content string  `json:"content"`
	Embeds  []embed `json:"embeds"`
	// Commands may contain @everyone; nothing posted should ping.
	AllowedMentions struct {
		Parse []string `json:"parse"`
	} `json:"allowed_mentions"`
}

func newPayload() payload {
	p := payload{Embeds: []embed{}}
	p.AllowedMentions.Parse = []string{}
	return p
}

func post(ctx context.Context, c *http.Client, cred integration.Credential, m sendonly.Message) (string, error) {
	p := newPayload()
	if card := m.Approval; card != nil {
		desc := "```\n" + sendonly.Clip(card.Command, 3000) + "\n```"
		if card.Risk != "" {
			desc += "\nRisk: " + card.Risk
		}
		desc += fmt.Sprintf("\n[Approve](%s) · [Deny](%s)", card.ApproveURL, card.DenyURL)
		p.Embeds = append(p.Embeds, embed{Title: "Approval needed: " + sendonly.Clip(card.Tool, 200), Description: desc, Color: 0xE8A33D})
	} else {
		p.Content = sendonly.Clip(m.Text, 2000)
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := sendonly.JSON(ctx, c, http.MethodPost, hook(cred)+"?wait=true", p, &out); err != nil {
		return "", fmt.Errorf("discord send: %w", err)
	}
	return out.ID, nil
}

// edit replaces the card with the decision.
func edit(ctx context.Context, c *http.Client, cred integration.Credential, ref, text string) error {
	p := newPayload()
	p.Content = sendonly.Clip(text, 2000)
	if err := sendonly.JSON(ctx, c, http.MethodPatch, hook(cred)+"/messages/"+ref, p, nil); err != nil {
		return fmt.Errorf("discord edit: %w", err)
	}
	return nil
}
