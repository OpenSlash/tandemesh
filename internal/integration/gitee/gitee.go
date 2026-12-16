// Package gitee integrates Gitee issues through its v5 REST API.
package gitee

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// Adapter is the Gitee implementation of the task slots.
type Adapter struct {
	Secret     string
	HTTPClient *http.Client
	BaseURL    string
}

// New builds the Gitee integration. secret verifies webhooks that have no
// per-connection secret; empty accepts them unchecked.
func New(secret string) *integration.Integration {
	a := &Adapter{Secret: secret, HTTPClient: &http.Client{Timeout: 20 * time.Second}}
	return &integration.Integration{
		Manifest: integration.Manifest{
			ID:             "gitee",
			Name:           "Gitee",
			Kind:           integration.KindTask,
			BindingOptions: []string{integration.BindingBacklink, integration.BindingTrusted},
			BindingKind:    "repo",
			Auth:           integration.AuthToken,
			Capabilities:   []integration.Capability{integration.CapWebhook, integration.CapComment, integration.CapTransition},
			ConfigFields: []integration.ConfigField{
				{Key: "token", LabelKey: "providers.token", HelpKey: "providers.giteeTokenHelp", Type: "password", Required: true, Secret: true},
				{Key: "instance", LabelKey: "providers.repo", Type: "text", Required: true, Placeholder: "owner/repo"},
				{Key: "baseUrl", LabelKey: "providers.baseUrl", Type: "url", Placeholder: "https://gitee.com", Advanced: true},
				{Key: "webhookSecret", LabelKey: "providers.webhookSecret", Type: "password", Secret: true},
			},
		},
		Webhook:   a,
		Registrar: a,
		Probe:     a,
		Reader:    a,
		Work:      a,
		States:    a,
	}
}

func (a *Adapter) api(cred integration.Credential) string {
	base := cred.BaseURL
	if base == "" {
		base = a.BaseURL
	}
	if base == "" {
		base = "https://gitee.com"
	}
	return strings.TrimRight(base, "/") + "/api/v5"
}

func (a *Adapter) client() *http.Client {
	if a.HTTPClient != nil {
		return a.HTTPClient
	}
	return http.DefaultClient
}

type statusError int

func (e statusError) Error() string { return fmt.Sprintf("gitee: status %d", int(e)) }

// call sends a request and decodes a JSON reply into out when out is not nil.
// Gitee takes the token as the access_token parameter.
func (a *Adapter) call(ctx context.Context, method, endpoint string, cred integration.Credential, body, out any) error {
	u, err := url.Parse(endpoint)
	if err != nil {
		return err
	}
	q := u.Query()
	q.Set("access_token", cred.AccessToken)
	u.RawQuery = q.Encode()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := a.client().Do(req)
	if err != nil {
		// The token is in the URL, which transport errors repeat.
		var ue *url.Error
		if errors.As(err, &ue) {
			ue.URL = u.Scheme + "://" + u.Host + u.Path
		}
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return statusError(resp.StatusCode)
	}
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("gitee: decode %s: %w", u.Path, err)
	}
	return nil
}

func splitRepo(repo string) (string, string) {
	owner, name, _ := strings.Cut(strings.Trim(repo, "/"), "/")
	return url.PathEscape(owner), url.PathEscape(name)
}

func repoEndpoint(api, repo string) string {
	owner, name := splitRepo(repo)
	return api + "/repos/" + owner + "/" + name
}

func issueEndpoint(api string, work domain.WorkRef) string {
	return repoEndpoint(api, work.Instance) + "/issues/" + url.PathEscape(work.ID)
}

// Probe implements integration.Probe.
func (a *Adapter) Probe(ctx context.Context, cred integration.Credential) error {
	if err := a.call(ctx, http.MethodGet, a.api(cred)+"/user", cred, nil, nil); err != nil {
		return fmt.Errorf("gitee probe: %w", err)
	}
	return nil
}

type issueRow struct {
	Number    string `json:"number"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	State     string `json:"state"`
	HTMLURL   string `json:"html_url"`
	UpdatedAt string `json:"updated_at"`
	Labels    []struct {
		Name string `json:"name"`
	} `json:"labels"`
	User struct {
		Login string `json:"login"`
	} `json:"user"`
	Assignee *struct {
		Login string `json:"login"`
	} `json:"assignee"`
	Repository struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
}

func (row issueRow) item(repo string) integration.WorkItem {
	labels := make([]string, 0, len(row.Labels))
	for _, l := range row.Labels {
		labels = append(labels, l.Name)
	}
	assignee := ""
	if row.Assignee != nil {
		assignee = row.Assignee.Login
	}
	updated, _ := time.Parse(time.RFC3339, row.UpdatedAt)
	return integration.WorkItem{
		Ref: domain.WorkRef{
			Provider: "gitee", Instance: repo, Type: "issue",
			ID: row.Number, URL: row.HTMLURL, Revision: row.UpdatedAt,
		},
		Title: row.Title, Body: row.Body, Labels: labels, Author: row.User.Login,
		Assignee: assignee, Status: row.State, StatusGroup: stateGroup(row.State), Updated: updated,
	}
}

// Gitee issues have four fixed states.
var states = []integration.State{
	{ID: "open", Name: "Open", Group: "unstarted"},
	{ID: "progressing", Name: "Progressing", Group: "started"},
	{ID: "closed", Name: "Closed", Group: "completed"},
	{ID: "rejected", Name: "Rejected", Group: "cancelled"},
}

func stateGroup(state string) string {
	for _, s := range states {
		if s.ID == strings.ToLower(state) {
			return s.Group
		}
	}
	return ""
}

// ListAssigned implements integration.Reader: open issues assigned to the
// token's user, in one repository when a binding names it.
func (a *Adapter) ListAssigned(ctx context.Context, cred integration.Credential, opts integration.ListOptions) ([]integration.WorkItem, error) {
	limit := opts.Limit
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	api := a.api(cred)
	repo := strings.Trim(opts.Instance, "/")
	endpoint := fmt.Sprintf("%s/user/issues?filter=assigned&state=open&per_page=%d", api, limit)
	if repo != "" {
		account, err := a.CurrentAccount(ctx, cred)
		if err != nil {
			return nil, err
		}
		endpoint = fmt.Sprintf("%s/issues?state=open&assignee=%s&per_page=%d", repoEndpoint(api, repo), url.QueryEscape(account.Login), limit)
	}
	var rows []issueRow
	if err := a.call(ctx, http.MethodGet, endpoint, cred, nil, &rows); err != nil {
		return nil, fmt.Errorf("gitee inbox: %w", err)
	}
	out := make([]integration.WorkItem, 0, len(rows))
	for _, row := range rows {
		in := repo
		if in == "" {
			in = row.Repository.FullName
		}
		out = append(out, row.item(in))
	}
	return out, nil
}

// Comment implements integration.WorkWriter.
func (a *Adapter) Comment(ctx context.Context, work domain.WorkRef, cred integration.Credential, markdown string) (string, error) {
	// Sync reads comments back; the marker keeps this one from echoing.
	// Gitee's renderer drops HTML comments, so it stays hidden.
	if !strings.Contains(markdown, integration.OutboundCommentMarker) {
		markdown += "\n\n" + integration.OutboundCommentMarker
	}
	var out struct {
		ID int64 `json:"id"`
	}
	if err := a.call(ctx, http.MethodPost, issueEndpoint(a.api(cred), work)+"/comments", cred, map[string]string{"body": markdown}, &out); err != nil {
		return "", fmt.Errorf("gitee comment: %w", err)
	}
	if work.URL == "" {
		return "", nil
	}
	return fmt.Sprintf("%s#note_%d", work.URL, out.ID), nil
}

// Attach implements integration.WorkWriter.
func (a *Adapter) Attach(ctx context.Context, work domain.WorkRef, cred integration.Credential, kind, link string) error {
	_, err := a.Comment(ctx, work, cred, fmt.Sprintf("%s: %s", kind, link))
	return err
}

// Transition implements integration.WorkWriter. Gitee updates an issue at
// /repos/{owner}/issues/{number} and names the repository in the body.
func (a *Adapter) Transition(ctx context.Context, work domain.WorkRef, cred integration.Credential, to string) error {
	state := ""
	switch strings.ToLower(to) {
	case "open", "opened", "reopen", "todo":
		state = "open"
	case "progressing", "in_progress", "started":
		state = "progressing"
	case "closed", "close", "done", "completed":
		state = "closed"
	case "rejected", "cancelled", "canceled":
		state = "rejected"
	default:
		return integration.ErrUnsupported
	}
	owner, repo := splitRepo(work.Instance)
	endpoint := a.api(cred) + "/repos/" + owner + "/issues/" + url.PathEscape(work.ID)
	if err := a.call(ctx, http.MethodPatch, endpoint, cred, map[string]string{"repo": repo, "state": state}, nil); err != nil {
		return fmt.Errorf("gitee transition: %w", err)
	}
	return nil
}

// ListStates implements integration.StateLister.
func (a *Adapter) ListStates(context.Context, integration.Credential, string) ([]integration.State, error) {
	return states, nil
}

// ListComments implements integration.CommentReader.
func (a *Adapter) ListComments(ctx context.Context, cred integration.Credential, work domain.WorkRef) ([]integration.Comment, error) {
	out := make([]integration.Comment, 0)
	seen := map[int64]bool{}
	for page := 1; ; page++ {
		var rows []struct {
			ID   int64  `json:"id"`
			Body string `json:"body"`
			User struct {
				Login string `json:"login"`
			} `json:"user"`
			CreatedAt string `json:"created_at"`
		}
		endpoint := issueEndpoint(a.api(cred), work) + "/comments?per_page=100&page=" + strconv.Itoa(page)
		err := a.call(ctx, http.MethodGet, endpoint, cred, nil, &rows)
		if status, ok := err.(statusError); ok && status == http.StatusNotFound {
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("gitee comments: %w", err)
		}
		added := 0
		for _, row := range rows {
			if seen[row.ID] {
				continue
			}
			seen[row.ID] = true
			added++
			created, _ := time.Parse(time.RFC3339, row.CreatedAt)
			out = append(out, integration.Comment{ID: strconv.FormatInt(row.ID, 10), Author: row.User.Login, Body: row.Body, CreatedAt: created})
		}
		if len(rows) < 100 || added == 0 {
			return out, nil
		}
	}
}

type hook struct {
	ID  int64  `json:"id"`
	URL string `json:"url"`
}

// RegisterWebhook implements integration.WebhookRegistrar. encryption_type 1
// makes Gitee sign deliveries instead of sending the secret itself.
func (a *Adapter) RegisterWebhook(ctx context.Context, cred integration.Credential, instance, hookURL, secret string) (string, error) {
	body := map[string]any{
		"url": hookURL, "password": secret, "encryption_type": 1,
		"issues_events": true, "note_events": true, "push_events": false,
	}
	var out hook
	if err := a.call(ctx, http.MethodPost, repoEndpoint(a.api(cred), instance)+"/hooks", cred, body, &out); err != nil {
		return "", fmt.Errorf("gitee register webhook: %w", err)
	}
	return strconv.FormatInt(out.ID, 10), nil
}

// UnregisterWebhook implements integration.WebhookUnregistrar.
func (a *Adapter) UnregisterWebhook(ctx context.Context, cred integration.Credential, instance, hookURL string) error {
	base := repoEndpoint(a.api(cred), instance) + "/hooks"
	var hooks []hook
	if err := a.call(ctx, http.MethodGet, base+"?per_page=100", cred, nil, &hooks); err != nil {
		return fmt.Errorf("gitee list webhooks: %w", err)
	}
	for _, h := range hooks {
		if h.URL != hookURL {
			continue
		}
		if err := a.call(ctx, http.MethodDelete, base+"/"+strconv.FormatInt(h.ID, 10), cred, nil, nil); err != nil {
			return fmt.Errorf("gitee delete webhook: %w", err)
		}
	}
	return nil
}
