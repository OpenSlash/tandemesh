// Package gitea integrates Gitea and Forgejo, which share the /api/v1 REST
// API and webhook format.
package gitea

import (
	"bytes"
	"context"
	"encoding/json"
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

// Adapter is the Gitea implementation of the task slots.
type Adapter struct {
	Secret     string
	HTTPClient *http.Client
}

// New builds the Gitea integration. secret verifies webhooks that have no
// per-connection secret; empty accepts them unsigned.
func New(secret string) *integration.Integration {
	a := &Adapter{Secret: secret, HTTPClient: &http.Client{Timeout: 20 * time.Second}}
	fields := []integration.ConfigField{
		{Key: "token", LabelKey: "providers.token", Type: "password", Required: true, Secret: true},
		{Key: "baseUrl", LabelKey: "providers.baseUrl", Type: "url", Required: true, Placeholder: "https://codeberg.org"},
		{Key: "instance", LabelKey: "providers.repo", Type: "text", Required: true, Placeholder: "owner/repo"},
		{Key: "webhookSecret", LabelKey: "providers.webhookSecret", Type: "password", Secret: true},
	}
	return &integration.Integration{
		Manifest: integration.Manifest{
			ID:             "gitea",
			Name:           "Gitea / Forgejo",
			Kind:           integration.KindTask,
			BindingOptions: []string{integration.BindingBacklink, integration.BindingTrusted},
			BindingKind:    "repo",
			Auth:           integration.AuthToken,
			Capabilities:   []integration.Capability{integration.CapWebhook, integration.CapComment, integration.CapTransition},
			ConfigFields:   fields,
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
	return strings.TrimRight(cred.BaseURL, "/") + "/api/v1"
}

func (a *Adapter) client() *http.Client {
	if a.HTTPClient != nil {
		return a.HTTPClient
	}
	return http.DefaultClient
}

// call sends a request and decodes a JSON reply into out when out is not nil.
func (a *Adapter) call(ctx context.Context, method, endpoint string, cred integration.Credential, body, out any) error {
	if cred.BaseURL == "" {
		return fmt.Errorf("gitea: the server address is required")
	}
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "token "+cred.AccessToken)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := a.client().Do(req)
	if err != nil {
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
		return fmt.Errorf("gitea: decode %s: %w", req.URL.Path, err)
	}
	return nil
}

type statusError int

func (e statusError) Error() string { return fmt.Sprintf("gitea: status %d", int(e)) }

func repoEndpoint(api, repo string) string {
	owner, name, _ := strings.Cut(strings.Trim(repo, "/"), "/")
	return api + "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(name)
}

func issueEndpoint(api string, work domain.WorkRef) string {
	return repoEndpoint(api, work.Instance) + "/issues/" + url.PathEscape(work.ID)
}

// Probe implements integration.Probe.
func (a *Adapter) Probe(ctx context.Context, cred integration.Credential) error {
	if err := a.call(ctx, http.MethodGet, a.api(cred)+"/user", cred, nil, nil); err != nil {
		return fmt.Errorf("gitea probe: %w", err)
	}
	return nil
}

type issueRow struct {
	Number    int    `json:"number"`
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
	Assignees []struct {
		Login string `json:"login"`
	} `json:"assignees"`
	Repository struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
	PullRequest *struct{} `json:"pull_request"`
}

func (row issueRow) item(repo string) integration.WorkItem {
	labels := make([]string, 0, len(row.Labels))
	for _, l := range row.Labels {
		labels = append(labels, l.Name)
	}
	assignee := ""
	if len(row.Assignees) > 0 {
		assignee = row.Assignees[0].Login
	}
	updated, _ := time.Parse(time.RFC3339, row.UpdatedAt)
	return integration.WorkItem{
		Ref: domain.WorkRef{
			Provider: "gitea", Instance: repo, Type: "issue",
			ID: strconv.Itoa(row.Number), URL: row.HTMLURL, Revision: row.UpdatedAt,
		},
		Title: row.Title, Body: row.Body, Labels: labels, Author: row.User.Login,
		Assignee: assignee, Status: row.State, StatusGroup: issueGroup(row.State), Updated: updated,
	}
}

func issueGroup(state string) string {
	switch strings.ToLower(state) {
	case "closed":
		return "completed"
	case "open":
		return "started"
	}
	return ""
}

// ListAssigned implements integration.Reader: open issues assigned to the
// token's user, or every issue, open or closed, of the repository a binding names.
func (a *Adapter) ListAssigned(ctx context.Context, cred integration.Credential, opts integration.ListOptions) ([]integration.WorkItem, error) {
	limit := opts.Limit
	if limit <= 0 || limit > 50 {
		limit = 30
	}
	api := a.api(cred)
	repo := strings.Trim(opts.Instance, "/")
	endpoint := fmt.Sprintf("%s/repos/issues/search?type=issues&state=open&assigned=true&limit=%d", api, limit)
	if repo != "" {
		// A binding syncs every issue of its repository, open or closed, so a
		// task follows its issue when it closes.
		endpoint = fmt.Sprintf("%s/issues?type=issues&state=all&limit=%d", repoEndpoint(api, repo), limit)
	}
	var rows []issueRow
	if err := a.call(ctx, http.MethodGet, endpoint, cred, nil, &rows); err != nil {
		return nil, fmt.Errorf("gitea inbox: %w", err)
	}
	out := make([]integration.WorkItem, 0, len(rows))
	for _, row := range rows {
		if row.PullRequest != nil {
			continue
		}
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
	// Gitea's renderer drops HTML comments, so it stays hidden.
	if !strings.Contains(markdown, integration.OutboundCommentMarker) {
		markdown += "\n\n" + integration.OutboundCommentMarker
	}
	var out struct {
		HTMLURL string `json:"html_url"`
	}
	if err := a.call(ctx, http.MethodPost, issueEndpoint(a.api(cred), work)+"/comments", cred, map[string]string{"body": markdown}, &out); err != nil {
		return "", fmt.Errorf("gitea comment: %w", err)
	}
	return out.HTMLURL, nil
}

// Attach implements integration.WorkWriter.
func (a *Adapter) Attach(ctx context.Context, work domain.WorkRef, cred integration.Credential, kind, link string) error {
	_, err := a.Comment(ctx, work, cred, fmt.Sprintf("%s: %s", kind, link))
	return err
}

// Transition implements integration.WorkWriter.
func (a *Adapter) Transition(ctx context.Context, work domain.WorkRef, cred integration.Credential, to string) error {
	state := ""
	switch strings.ToLower(to) {
	case "closed", "close", "done", "completed":
		state = "closed"
	case "open", "opened", "reopen", "todo", "in_progress":
		state = "open"
	default:
		return integration.ErrUnsupported
	}
	if err := a.call(ctx, http.MethodPatch, issueEndpoint(a.api(cred), work), cred, map[string]string{"state": state}, nil); err != nil {
		return fmt.Errorf("gitea transition: %w", err)
	}
	return nil
}

// ListStates implements integration.StateLister: an issue is open or closed.
func (a *Adapter) ListStates(context.Context, integration.Credential, string) ([]integration.State, error) {
	return []integration.State{
		{ID: "open", Name: "Open", Group: "started"},
		{ID: "closed", Name: "Closed", Group: "completed"},
	}, nil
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
		endpoint := issueEndpoint(a.api(cred), work) + "/comments?limit=50&page=" + strconv.Itoa(page)
		err := a.call(ctx, http.MethodGet, endpoint, cred, nil, &rows)
		if status, ok := err.(statusError); ok && status == http.StatusNotFound {
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("gitea comments: %w", err)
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
		// Some Gitea versions ignore page/limit and return every comment each
		// time; no new IDs means the endpoint did not paginate.
		if len(rows) < 50 || added == 0 {
			return out, nil
		}
	}
}

type hook struct {
	ID     int64 `json:"id"`
	Config struct {
		URL string `json:"url"`
	} `json:"config"`
}

// RegisterWebhook implements integration.WebhookRegistrar.
func (a *Adapter) RegisterWebhook(ctx context.Context, cred integration.Credential, instance, hookURL, secret string) (string, error) {
	body := map[string]any{
		"type":   "gitea", // Forgejo accepts it too
		"active": true,
		"events": []string{"issues", "issue_comment"},
		"config": map[string]string{"url": hookURL, "content_type": "json", "secret": secret},
	}
	var out hook
	if err := a.call(ctx, http.MethodPost, repoEndpoint(a.api(cred), instance)+"/hooks", cred, body, &out); err != nil {
		return "", fmt.Errorf("gitea register webhook: %w", err)
	}
	return strconv.FormatInt(out.ID, 10), nil
}

// UnregisterWebhook implements integration.WebhookUnregistrar.
func (a *Adapter) UnregisterWebhook(ctx context.Context, cred integration.Credential, instance, hookURL string) error {
	base := repoEndpoint(a.api(cred), instance) + "/hooks"
	var hooks []hook
	if err := a.call(ctx, http.MethodGet, base, cred, nil, &hooks); err != nil {
		return fmt.Errorf("gitea list webhooks: %w", err)
	}
	for _, h := range hooks {
		if h.Config.URL != hookURL {
			continue
		}
		if err := a.call(ctx, http.MethodDelete, base+"/"+strconv.FormatInt(h.ID, 10), cred, nil, nil); err != nil {
			return fmt.Errorf("gitea delete webhook: %w", err)
		}
	}
	return nil
}
