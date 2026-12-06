// Package wecom posts to a WeCom (WeChat Work) group through a group robot.
package wecom

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/OpenSlash/tandemesh/pkg/integration"
	"github.com/OpenSlash/tandemesh/pkg/integration/sendonly"
)

// New builds the WeCom integration. client may be nil.
func New(client *http.Client) *integration.Integration {
	return sendonly.New(sendonly.Service{
		ID: "wecom", Name: "WeCom", Auth: integration.AuthNone,
		Fields: []integration.ConfigField{
			{Key: "webhookUrl", LabelKey: "providers.webhookUrl", HelpKey: "providers.wecomWebhookHelp", Type: "password", Required: true, Secret: true, Placeholder: "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=..."},
		},
		Ready: func(cred integration.Credential) bool { return hook(cred) != "" },
		Check: check,
		Post:  post,
	}, client)
}

func hook(cred integration.Credential) string {
	return strings.TrimSpace(cred.Fields["webhookUrl"])
}

// check only validates the address: a robot has no read endpoint, and
// posting to check it would leave a message in the group.
func check(_ context.Context, _ *http.Client, cred integration.Credential) error {
	u, err := url.Parse(hook(cred))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.Query().Get("key") == "" {
		return fmt.Errorf("wecom: a group robot webhook URL with key is required")
	}
	return nil
}

func post(ctx context.Context, c *http.Client, cred integration.Credential, m sendonly.Message) (string, error) {
	body := map[string]any{"msgtype": "text", "text": map[string]string{"content": clipBytes(m.Text, 2048)}}
	if card := m.Approval; card != nil {
		// Group robots cannot receive button presses; markdown links open the
		// approval in the browser.
		text := fmt.Sprintf("**Approval needed: %s**\n`%s`", card.Tool, sendonly.Clip(card.Command, 1000))
		if card.Risk != "" {
			text += "\n> Risk: " + card.Risk
		}
		text += fmt.Sprintf("\n[Approve](%s)    [Deny](%s)", card.ApproveURL, card.DenyURL)
		body = map[string]any{"msgtype": "markdown", "markdown": map[string]string{"content": clipBytes(text, 4096)}}
	}
	var out struct {
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	if err := sendonly.JSON(ctx, c, http.MethodPost, hook(cred), body, &out); err != nil {
		return "", fmt.Errorf("wecom send: %w", err)
	}
	if out.ErrCode != 0 {
		return "", fmt.Errorf("wecom send: %d %s", out.ErrCode, out.ErrMsg)
	}
	return "", nil
}

// clipBytes keeps s within n bytes, the unit WeCom limits content by.
func clipBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	size := 0
	for i, r := range s {
		if size+utf8.RuneLen(r) > n-len("…") {
			return s[:i] + "…"
		}
		size += utf8.RuneLen(r)
	}
	return s
}
