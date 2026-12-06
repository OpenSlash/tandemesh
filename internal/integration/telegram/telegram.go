// Package telegram posts to a Telegram chat through a bot.
package telegram

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/OpenSlash/tandemesh/pkg/integration"
	"github.com/OpenSlash/tandemesh/pkg/integration/sendonly"
)

// New builds the Telegram integration against api (the Bot API address;
// empty means api.telegram.org). client may be nil.
func New(api string, client *http.Client) *integration.Integration {
	if api == "" {
		api = "https://api.telegram.org"
	}
	b := bot{api: strings.TrimRight(api, "/")}
	return sendonly.New(sendonly.Service{
		ID: "telegram", Name: "Telegram", Auth: integration.AuthBot,
		Fields: []integration.ConfigField{
			{Key: "token", LabelKey: "providers.token", HelpKey: "providers.telegramTokenHelp", Type: "password", Required: true, Secret: true, Placeholder: "123456:ABC-..."},
			{Key: "channel", LabelKey: "providers.chatId", HelpKey: "providers.telegramChatHelp", Type: "text", Placeholder: "-1001234567890", Edit: true},
		},
		Ready: func(cred integration.Credential) bool { return chat(cred) != "" },
		Check: b.check,
		Post:  b.post,
		Edit:  b.edit,
	}, client)
}

type bot struct{ api string }

func chat(cred integration.Credential) string {
	return strings.TrimSpace(cred.Fields["channel"])
}

// reply is the Bot API envelope.
type reply struct {
	OK          bool   `json:"ok"`
	Description string `json:"description"`
	Result      struct {
		MessageID int64 `json:"message_id"`
	} `json:"result"`
}

func (b bot) call(ctx context.Context, c *http.Client, cred integration.Credential, method string, body any) (reply, error) {
	var out reply
	err := sendonly.JSON(ctx, c, http.MethodPost, b.api+"/bot"+cred.AccessToken+"/"+method, body, &out)
	if err == nil && !out.OK {
		err = fmt.Errorf("%s", out.Description)
	}
	return out, err
}

func (b bot) check(ctx context.Context, c *http.Client, cred integration.Credential) error {
	if cred.AccessToken == "" {
		return fmt.Errorf("telegram: bot token is required")
	}
	if _, err := b.call(ctx, c, cred, "getMe", struct{}{}); err != nil {
		return fmt.Errorf("telegram getMe: %w", err)
	}
	return nil
}

type button struct {
	Text string `json:"text"`
	URL  string `json:"url"`
}

func (b bot) post(ctx context.Context, c *http.Client, cred integration.Credential, m sendonly.Message) (string, error) {
	body := map[string]any{"chat_id": chat(cred), "text": m.Text, "link_preview_options": map[string]bool{"is_disabled": true}}
	if card := m.Approval; card != nil {
		// Telegram refuses button links to localhost or private addresses;
		// those go in the text, where they open on this computer.
		if sendonly.PublicURL(card.ApproveURL) && sendonly.PublicURL(card.DenyURL) {
			body["reply_markup"] = map[string]any{"inline_keyboard": [][]button{{{"Approve", card.ApproveURL}, {"Deny", card.DenyURL}}}}
		} else {
			body["text"] = m.Text + "\n\nApprove: " + card.ApproveURL + "\nDeny: " + card.DenyURL
		}
	}
	body["text"] = sendonly.Clip(body["text"].(string), 4096)
	out, err := b.call(ctx, c, cred, "sendMessage", body)
	if err != nil {
		return "", fmt.Errorf("telegram send: %w", err)
	}
	return chat(cred) + ":" + strconv.FormatInt(out.Result.MessageID, 10), nil
}

// edit replaces the card's text, which also drops its buttons.
func (b bot) edit(ctx context.Context, c *http.Client, cred integration.Credential, ref, text string) error {
	chatID, id, ok := strings.Cut(ref, ":")
	if !ok {
		return fmt.Errorf("telegram edit: bad message reference %q", ref)
	}
	message, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return fmt.Errorf("telegram edit: bad message reference %q", ref)
	}
	if _, err := b.call(ctx, c, cred, "editMessageText", map[string]any{"chat_id": chatID, "message_id": message, "text": sendonly.Clip(text, 4096)}); err != nil {
		return fmt.Errorf("telegram edit: %w", err)
	}
	return nil
}
