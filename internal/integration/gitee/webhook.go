package gitee

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// Verify implements integration.Webhook.
func (a *Adapter) Verify(r *http.Request, body []byte) error {
	if a.Secret == "" {
		return nil
	}
	return a.VerifyWithSecret(r, body, a.Secret)
}

// maxSkew bounds how old a signed delivery may be, so a captured one cannot
// be replayed later; Gitee's signature does not cover the body.
const maxSkew = time.Hour

// VerifyWithSecret implements integration.SecretVerifier. A signing hook
// sends base64 HMAC-SHA256 of "timestamp\nsecret" in X-Gitee-Token with
// X-Gitee-Timestamp (milliseconds); a password hook sends the secret itself.
func (a *Adapter) VerifyWithSecret(r *http.Request, _ []byte, secret string) error {
	token := r.Header.Get("X-Gitee-Token")
	if token == "" {
		return errors.New("gitee: missing webhook token")
	}
	ts := r.Header.Get("X-Gitee-Timestamp")
	if ts == "" {
		if subtle.ConstantTimeCompare([]byte(token), []byte(secret)) != 1 {
			return errors.New("gitee: invalid webhook token")
		}
		return nil
	}
	ms, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || time.Since(time.UnixMilli(ms)).Abs() > maxSkew {
		return errors.New("gitee: webhook timestamp out of range")
	}
	if !hmac.Equal([]byte(token), []byte(sign(ts, secret))) {
		return errors.New("gitee: invalid webhook signature")
	}
	return nil
}

func (a *Adapter) HasWebhookSecret() bool { return a.Secret != "" }

func sign(ts, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "\n" + secret))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

type event struct {
	HookName     string    `json:"hook_name"`
	Action       string    `json:"action"`
	NoteableType string    `json:"noteable_type"`
	Issue        *issueRow `json:"issue"`
	Comment      *struct {
		ID   int64  `json:"id"`
		Body string `json:"body"`
	} `json:"comment"`
	Repository struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
	Sender struct {
		Login string `json:"login"`
	} `json:"sender"`
}

// issueKinds maps Gitee issue actions to the kinds automations match.
var issueKinds = map[string]string{"open": "opened", "close": "closed", "reopen": "reopened", "update": "edited", "state_change": "status", "assign": "assigned"}

// Parse implements integration.Webhook.
func (a *Adapter) Parse(body []byte) (integration.Event, error) {
	var p event
	if err := json.Unmarshal(body, &p); err != nil {
		return integration.Event{}, fmt.Errorf("gitee: decode payload: %w", err)
	}
	// Pull requests, pushes and comments on anything but an issue are not
	// synced.
	if p.Issue == nil || (p.HookName != "issue_hooks" && p.HookName != "note_hooks") {
		return integration.Event{Kind: "skip"}, nil
	}
	if p.Repository.FullName == "" {
		return integration.Event{}, errors.New("gitee: missing repository")
	}
	item := p.Issue.item(p.Repository.FullName)
	var raw struct {
		Issue map[string]json.RawMessage `json:"issue"`
	}
	_ = json.Unmarshal(body, &raw)
	_, assigneeKnown := raw.Issue["assignee"]
	ev := integration.Event{
		Delivery:      item.Ref.URL + ":" + item.Ref.Revision,
		Kind:          p.Action,
		Actor:         p.Sender.Login,
		Labels:        item.Labels,
		Assignee:      item.Assignee,
		AssigneeKnown: assigneeKnown,
		Raw:           body,
	}
	if kind, ok := issueKinds[p.Action]; ok {
		ev.Kind = kind
	}
	if p.HookName == "note_hooks" {
		if p.NoteableType != "Issue" || p.Comment == nil || p.Action != "comment" {
			return integration.Event{Kind: "skip"}, nil
		}
		ev.Kind = "comment"
		ev.Text = p.Comment.Body
		if p.Comment.ID != 0 {
			ev.CommentID = strconv.FormatInt(p.Comment.ID, 10)
		}
		ev.Delivery = item.Ref.URL + "#note_" + strconv.FormatInt(p.Comment.ID, 10)
	}
	return ev, nil
}

// Normalize implements integration.Webhook.
func (a *Adapter) Normalize(ev integration.Event) (domain.WorkRef, domain.Snapshot, string, string, error) {
	var p event
	if err := json.Unmarshal(ev.Raw, &p); err != nil {
		return domain.WorkRef{}, domain.Snapshot{}, "", "", err
	}
	if p.Issue == nil || p.Issue.Number == "" {
		return domain.WorkRef{}, domain.Snapshot{}, "", "SKIP_EVENT_ACTION", nil
	}
	item := p.Issue.item(p.Repository.FullName)
	snap := domain.Snapshot{
		Title: item.Title, Body: item.Body, Labels: item.Labels,
		Author: item.Author, Assignee: item.Assignee, Status: item.Status, StatusGroup: item.StatusGroup,
	}
	if ev.Kind == "comment" {
		snap.BodyHash = hash(ev.Text)
		return item.Ref, snap, "Comment: " + ev.Text, "", nil
	}
	prompt := "Fix the following Gitee issue.\n\nNumber: " + item.Ref.ID + "\nTitle: " + item.Title + "\nURL: " + item.Ref.URL
	return item.Ref, snap, prompt, "", nil
}

func hash(value string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(value)))
	return fmt.Sprintf("%x", sum[:12])
}
