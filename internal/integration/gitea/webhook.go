package gitea

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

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

// VerifyWithSecret implements integration.SecretVerifier: the hex HMAC-SHA256
// of the body. Forgejo sends it under its own header name as well.
func (a *Adapter) VerifyWithSecret(r *http.Request, body []byte, secret string) error {
	sig := r.Header.Get("X-Gitea-Signature")
	if sig == "" {
		sig = r.Header.Get("X-Forgejo-Signature")
	}
	got, err := hex.DecodeString(sig)
	if sig == "" || err != nil {
		return errors.New("gitea: missing webhook signature")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	if !hmac.Equal(got, mac.Sum(nil)) {
		return errors.New("gitea: invalid webhook signature")
	}
	return nil
}

func (a *Adapter) HasWebhookSecret() bool { return a.Secret != "" }

type event struct {
	Action string    `json:"action"`
	Issue  *issueRow `json:"issue"`
	// Comment is set on issue_comment deliveries.
	Comment *struct {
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

// Parse implements integration.Webhook. The body alone tells the event
// apart: issue_comment carries a comment, issues an issue.
func (a *Adapter) Parse(body []byte) (integration.Event, error) {
	var p event
	if err := json.Unmarshal(body, &p); err != nil {
		return integration.Event{}, fmt.Errorf("gitea: decode payload: %w", err)
	}
	// Pull requests and repository events are not synced.
	if p.Issue == nil || p.Issue.PullRequest != nil {
		return integration.Event{Kind: "skip"}, nil
	}
	if p.Repository.FullName == "" {
		return integration.Event{}, errors.New("gitea: missing repository")
	}
	ev := integration.Event{
		Delivery: p.Issue.HTMLURL + ":" + p.Issue.UpdatedAt,
		Kind:     p.Action,
		Actor:    p.Sender.Login,
		Labels:   []string{},
		Raw:      body,
	}
	for _, l := range p.Issue.Labels {
		ev.Labels = append(ev.Labels, l.Name)
	}
	var raw struct {
		Issue map[string]json.RawMessage `json:"issue"`
	}
	_ = json.Unmarshal(body, &raw)
	_, assigneeKnown := raw.Issue["assignees"]
	ev.AssigneeKnown = assigneeKnown
	if len(p.Issue.Assignees) > 0 {
		ev.Assignee = p.Issue.Assignees[0].Login
	}
	if p.Comment != nil {
		if p.Action != "created" {
			return integration.Event{Kind: "skip"}, nil
		}
		ev.Kind = "comment"
		ev.Text = p.Comment.Body
		if p.Comment.ID != 0 {
			ev.CommentID = strconv.FormatInt(p.Comment.ID, 10)
		}
		ev.Delivery = p.Issue.HTMLURL + "#comment-" + strconv.FormatInt(p.Comment.ID, 10)
	}
	return ev, nil
}

// Normalize implements integration.Webhook.
func (a *Adapter) Normalize(ev integration.Event) (domain.WorkRef, domain.Snapshot, string, string, error) {
	var p event
	if err := json.Unmarshal(ev.Raw, &p); err != nil {
		return domain.WorkRef{}, domain.Snapshot{}, "", "", err
	}
	if p.Issue == nil || p.Issue.Number == 0 {
		return domain.WorkRef{}, domain.Snapshot{}, "", "SKIP_EVENT_ACTION", nil
	}
	item := p.Issue.item(p.Repository.FullName)
	snap := domain.Snapshot{
		Title: item.Title, Body: item.Body, Labels: ev.Labels,
		Author: item.Author, Assignee: ev.Assignee, Status: item.Status, StatusGroup: item.StatusGroup,
	}
	if ev.Kind == "comment" {
		snap.BodyHash = hash(ev.Text)
		return item.Ref, snap, "Comment: " + ev.Text, "", nil
	}
	prompt := "Fix the following Gitea issue.\n\nNumber: " + item.Ref.ID + "\nTitle: " + item.Title + "\nURL: " + item.Ref.URL
	return item.Ref, snap, prompt, "", nil
}

func hash(value string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(value)))
	return fmt.Sprintf("%x", sum[:12])
}
