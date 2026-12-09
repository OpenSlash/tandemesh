package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// ListAssigned implements integration.Reader: open issues assigned to the
// token's user, or every issue, open or closed, of the repository a binding names.
func (a *Adapter) ListAssigned(ctx context.Context, cred integration.Credential, opts integration.ListOptions) ([]integration.WorkItem, error) {
	if cred.AccessToken == "" {
		return nil, fmt.Errorf("github: missing token")
	}
	limit := opts.Limit
	if limit <= 0 {
		limit = 30
	}
	pages := 1
	endpoint := fmt.Sprintf("%s/issues?filter=assigned&state=open&per_page=%d", a.baseURLFor(cred), min(limit, 100))
	if instance := strings.Trim(opts.Instance, "/"); instance != "" {
		// A binding syncs the whole repository, not one person's share: the
		// connection may be a GitHub App, which has no user. Closed issues
		// come too, so a task follows its issue when it closes. Oldest
		// changes first, so a large repository arrives over a few syncs.
		pages = min((limit+99)/100, 10)
		endpoint = fmt.Sprintf("%s/repos/%s/issues?state=all&sort=updated&direction=asc&per_page=%d",
			a.baseURLFor(cred), instance, min(limit, 100))
	}
	if !opts.Since.IsZero() {
		endpoint += "&since=" + url.QueryEscape(opts.Since.UTC().Format(time.RFC3339))
	}
	type issueRow struct {
		Number        int             `json:"number"`
		Title         string          `json:"title"`
		Body          string          `json:"body"`
		HTMLURL       string          `json:"html_url"`
		RepositoryURL string          `json:"repository_url"`
		UpdatedAt     string          `json:"updated_at"`
		State         string          `json:"state"`
		StateReason   string          `json:"state_reason"`
		PullRequest   json.RawMessage `json:"pull_request"`
		Labels        []struct {
			Name string `json:"name"`
		} `json:"labels"`
		Assignee *struct {
			Login string `json:"login"`
		} `json:"assignee"`
		User *struct {
			Login string `json:"login"`
		} `json:"user"`
	}
	var rows []issueRow
	for page := 1; page <= pages; page++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"&page="+strconv.Itoa(page), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+cred.AccessToken)
		req.Header.Set("Accept", "application/vnd.github+json")
		resp, err := a.client().Do(req)
		if err != nil {
			return nil, err
		}
		var batch []issueRow
		if resp.StatusCode >= 300 {
			resp.Body.Close()
			return nil, fmt.Errorf("github inbox: status %d", resp.StatusCode)
		}
		err = json.NewDecoder(resp.Body).Decode(&batch)
		resp.Body.Close()
		if err != nil {
			return nil, err
		}
		rows = append(rows, batch...)
		if len(batch) < min(limit, 100) {
			break
		}
	}
	out := make([]integration.WorkItem, 0, len(rows))
	for _, row := range rows {
		if len(row.PullRequest) > 0 && string(row.PullRequest) != "null" {
			continue
		}
		labels := make([]string, 0, len(row.Labels))
		for _, l := range row.Labels {
			labels = append(labels, l.Name)
		}
		updated, _ := time.Parse(time.RFC3339, row.UpdatedAt)
		assignee := ""
		if row.Assignee != nil {
			assignee = row.Assignee.Login
		}
		author := ""
		if row.User != nil {
			author = row.User.Login
		}
		out = append(out, integration.WorkItem{
			Ref: domain.WorkRef{
				Provider: "github", Instance: repoFromURL(row.RepositoryURL), Type: "issue",
				ID: strconv.Itoa(row.Number), URL: row.HTMLURL, Revision: row.UpdatedAt,
			},
			Title: row.Title, Body: row.Body, Labels: labels, Author: author, Assignee: assignee, Updated: updated, Attachments: attachmentsFromText(row.Body),
			Status: row.State, StatusGroup: issueGroup(row.State, row.StateReason),
		})
	}
	return out, nil
}

func repoFromURL(raw string) string {
	if i := strings.Index(raw, "/repos/"); i >= 0 {
		return strings.Trim(raw[i+len("/repos/"):], "/")
	}
	return raw
}

// issueGroup maps an issue's state onto the shared status groups; an issue
// closed as "not planned" was cancelled rather than completed.
func issueGroup(state, reason string) string {
	switch {
	case state == "open":
		return "unstarted"
	case state == "closed" && reason == "not_planned":
		return "cancelled"
	case state == "closed":
		return "completed"
	}
	return ""
}
