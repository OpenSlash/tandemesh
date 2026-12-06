// Package feishu implements the Feishu (Lark) chat integration using a custom
// bot webhook.
package feishu

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// Adapter sends messages to a Feishu custom-bot webhook.
type Adapter struct {
	BaseURL    string
	HTTPClient *http.Client
}

// New builds the Feishu integration. The webhook comes from the connection;
// without one it sends nothing.
func New() *integration.Integration {
	a := &Adapter{HTTPClient: &http.Client{Timeout: 20 * time.Second}}
	return &integration.Integration{
		Manifest: integration.Manifest{
			ID:   "feishu",
			Name: "Feishu",
			Kind: integration.KindChat,
			Auth: integration.AuthNone,
			AuthOptions: []integration.AuthOption{
				{Kind: integration.AuthBot, LabelKey: "providers.authFeishuApp", Default: true, Fields: []integration.ConfigField{
					{Key: "appId", LabelKey: "providers.appId", HelpKey: "providers.feishuAppHelp", Type: "text", Required: true, Placeholder: "cli_..."},
					{Key: "appSecret", LabelKey: "providers.appSecret", Type: "password", Required: true, Secret: true},
					{Key: "chatId", LabelKey: "providers.chatId", Type: "text", Required: true, Placeholder: "oc_..."},
				}},
				{Kind: integration.AuthNone, LabelKey: "providers.authWebhook", Fields: []integration.ConfigField{
					{Key: "webhookUrl", LabelKey: "providers.webhookUrl", Type: "url", Required: true, Placeholder: "https://open.feishu.cn/open-apis/bot/v2/hook/..."},
				}},
			},
			Capabilities: []integration.Capability{integration.CapSend, integration.CapApprove},
			ConfigFields: []integration.ConfigField{
				{Key: "webhookUrl", LabelKey: "providers.webhookUrl", Type: "url", Placeholder: "https://open.feishu.cn/open-apis/bot/v2/hook/..."},
				{Key: "appId", LabelKey: "providers.appId", Type: "text", Placeholder: "cli_..."},
				{Key: "appSecret", LabelKey: "providers.appSecret", Type: "password", Secret: true},
				{Key: "chatId", LabelKey: "providers.chatId", Type: "text", Placeholder: "oc_..."},
			},
		},
		Chat:     a,
		Approver: a,
		Listener: a,
		Probe:    a,
	}
}

// Send implements integration.Chat with a text message.
func (a *Adapter) Send(ctx context.Context, cred integration.Credential, msg integration.ChatMessage) (string, error) {
	if appID(cred) != "" {
		return a.sendApp(ctx, cred, "text", map[string]string{"text": msg.Text})
	}
	payload := map[string]any{
		"msg_type": "text",
		"content":  map[string]string{"text": msg.Text},
	}
	return a.post(ctx, webhookFor(cred), payload)
}

// Update implements integration.Chat. Only an app bot's cards can be
// edited; custom-bot webhook messages cannot.
func (a *Adapter) Update(ctx context.Context, cred integration.Credential, ref string, msg integration.ChatMessage) error {
	if appID(cred) == "" || ref == "" {
		return integration.ErrUnsupported
	}
	return a.patchCard(ctx, cred, ref, textCard(msg.Text))
}

// RequestApproval implements integration.Approver with an interactive card.
// An app bot's buttons call back over the long connection; a custom bot's
// open the signed links, which need the plane reachable from the browser.
func (a *Adapter) RequestApproval(ctx context.Context, cred integration.Credential, card integration.ApprovalCard) (string, error) {
	text := fmt.Sprintf("**Approval required** · `%s`\n```%s```\nRisk: **%s**", card.Tool, card.Command, card.Risk)
	listen := a.CanListen(cred)
	button := func(label, kind, action, link string) map[string]any {
		b := map[string]any{"tag": "button", "text": map[string]any{"tag": "plain_text", "content": label}, "type": kind}
		if listen {
			b["value"] = map[string]string{"action": action, "approval": card.ApprovalID}
		} else {
			b["url"] = link
		}
		return b
	}
	content := map[string]any{
		// Shared, so the outcome replaces the card for everyone in the chat.
		"config": map[string]any{"wide_screen_mode": true, "update_multi": true},
		"elements": []any{
			map[string]any{"tag": "div", "text": map[string]any{"tag": "lark_md", "content": text}},
			map[string]any{"tag": "action", "actions": []any{
				button("Approve", "primary", integration.ActionApprove, card.ApproveURL),
				button("Deny", "danger", integration.ActionDeny, card.DenyURL),
			}},
		},
	}
	if appID(cred) != "" {
		return a.sendApp(ctx, cred, "interactive", content)
	}
	return a.post(ctx, webhookFor(cred), map[string]any{"msg_type": "interactive", "card": content})
}

// textCard is a card holding only text, which replaces a decided approval.
func textCard(text string) map[string]any {
	return map[string]any{
		"config":   map[string]any{"wide_screen_mode": true, "update_multi": true},
		"elements": []any{map[string]any{"tag": "div", "text": map[string]any{"tag": "lark_md", "content": text}}},
	}
}

func webhookFor(cred integration.Credential) string {
	return strings.TrimSpace(cred.Fields["webhookUrl"])
}

func (a *Adapter) post(ctx context.Context, webhook string, payload map[string]any) (string, error) {
	if webhook == "" {
		return "", integration.ErrNotConfigured
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhook, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("feishu: status %d", resp.StatusCode)
	}
	var out struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	if out.Code != 0 {
		return "", fmt.Errorf("feishu: %d %s", out.Code, out.Msg)
	}
	return "", nil
}

func (a *Adapter) client() *http.Client {
	if a.HTTPClient != nil {
		return a.HTTPClient
	}
	return http.DefaultClient
}

// trim is kept for future endpoint normalisation.
func trim(v string) string { return strings.TrimRight(v, "/") }
