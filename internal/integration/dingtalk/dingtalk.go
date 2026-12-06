// Package dingtalk posts to a DingTalk group through a custom robot.
package dingtalk

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/pkg/integration"
	"github.com/OpenSlash/tandemesh/pkg/integration/sendonly"
)

// New builds the DingTalk integration. client may be nil.
func New(client *http.Client) *integration.Integration {
	return sendonly.New(sendonly.Service{
		ID: "dingtalk", Name: "DingTalk", Auth: integration.AuthNone,
		Fields: []integration.ConfigField{
			{Key: "webhookUrl", LabelKey: "providers.webhookUrl", HelpKey: "providers.dingtalkWebhookHelp", Type: "password", Required: true, Secret: true, Placeholder: "https://oapi.dingtalk.com/robot/send?access_token=..."},
			{Key: "secret", LabelKey: "providers.signingSecret", HelpKey: "providers.dingtalkSecretHelp", Type: "password", Secret: true, Placeholder: "SEC..."},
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
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.Query().Get("access_token") == "" {
		return fmt.Errorf("dingtalk: a robot webhook URL with access_token is required")
	}
	return nil
}

// signed adds the timestamp and signature a robot with signing enabled
// requires: base64 HMAC-SHA256 of "timestamp\nsecret", keyed by the secret.
func signed(endpoint, secret string, now time.Time) (string, error) {
	if secret == "" {
		return endpoint, nil
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	ts := strconv.FormatInt(now.UnixMilli(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "\n" + secret))
	q := u.Query()
	q.Set("timestamp", ts)
	q.Set("sign", base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// keyword is in every message, so a robot secured by a keyword can use it.
const keyword = "Tandemesh"

func post(ctx context.Context, c *http.Client, cred integration.Credential, m sendonly.Message) (string, error) {
	body := map[string]any{"msgtype": "text", "text": map[string]string{"content": sendonly.Clip(keyword+": "+m.Text, 5000)}}
	if card := m.Approval; card != nil {
		text := "### " + keyword + " approval: " + card.Tool + "\n\n```\n" + sendonly.Clip(card.Command, 3000) + "\n```"
		if card.Risk != "" {
			text += "\n\nRisk: " + card.Risk
		}
		body = map[string]any{"msgtype": "actionCard", "actionCard": map[string]any{
			"title": keyword + " approval: " + card.Tool, "text": text, "btnOrientation": "1",
			"btns": []map[string]string{{"title": "Approve", "actionURL": card.ApproveURL}, {"title": "Deny", "actionURL": card.DenyURL}},
		}}
	}
	endpoint, err := signed(hook(cred), strings.TrimSpace(cred.Fields["secret"]), time.Now())
	if err != nil {
		return "", fmt.Errorf("dingtalk: %w", err)
	}
	var out struct {
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	if err := sendonly.JSON(ctx, c, http.MethodPost, endpoint, body, &out); err != nil {
		return "", fmt.Errorf("dingtalk send: %w", err)
	}
	// DingTalk answers 200 and reports failures (a keyword or signature
	// mismatch) in errcode.
	if out.ErrCode != 0 {
		return "", fmt.Errorf("dingtalk send: %d %s", out.ErrCode, out.ErrMsg)
	}
	return "", nil
}
