package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

type pullRow struct {
	Number            int       `json:"number"`
	HTMLURL           string    `json:"html_url"`
	Title             string    `json:"title"`
	State             string    `json:"state"`
	Body              string    `json:"body"`
	AuthorAssociation string    `json:"author_association"`
	Draft             bool      `json:"draft"`
	MergeCommitSHA    string    `json:"merge_commit_sha"`
	MergedAt          time.Time `json:"merged_at"`
	ClosedAt          time.Time `json:"closed_at"`
	Labels            []struct {
		Name string `json:"name"`
	} `json:"labels"`
	Head struct {
		Ref  string `json:"ref"`
		SHA  string `json:"sha"`
		Repo struct {
			FullName string `json:"full_name"`
		} `json:"repo"`
	} `json:"head"`
	Base struct {
		Ref string `json:"ref"`
	} `json:"base"`
	User struct {
		Login string `json:"login"`
	} `json:"user"`
	Assignee struct {
		Login string `json:"login"`
	} `json:"assignee"`
}

func (row pullRow) pullRequest() integration.PullRequest {
	labels := make([]string, 0, len(row.Labels))
	for _, l := range row.Labels {
		labels = append(labels, l.Name)
	}
	return integration.PullRequest{
		Number: row.Number, URL: row.HTMLURL, Title: row.Title, Body: row.Body,
		State: row.State, Branch: row.Head.Ref, Author: row.User.Login, AuthorAssociation: row.AuthorAssociation,
		HeadSHA: row.Head.SHA, HeadRepo: row.Head.Repo.FullName, Base: row.Base.Ref, Labels: labels,
		Draft: row.Draft, MergedAt: row.MergedAt, MergeSHA: row.MergeCommitSHA, Assignee: row.Assignee.Login,
		ClosedAt: row.ClosedAt,
	}
}

// pullRequestActions are the webhook actions that change a pull request.
var pullRequestActions = []string{"opened", "reopened", "synchronize", "labeled", "unlabeled", "edited", "ready_for_review", "converted_to_draft", "closed"}

// parsePullRequest returns the event of a pull request payload, or nil.
func parsePullRequest(body []byte) *integration.Event {
	var p struct {
		Action      string  `json:"action"`
		PullRequest pullRow `json:"pull_request"`
		Repository  struct {
			FullName string `json:"full_name"`
		} `json:"repository"`
		Sender struct {
			Login string `json:"login"`
		} `json:"sender"`
	}
	if err := json.Unmarshal(body, &p); err != nil || p.PullRequest.Number == 0 || p.Repository.FullName == "" {
		return nil
	}
	return &integration.Event{
		Delivery: p.PullRequest.HTMLURL, Kind: domain.WorkPullRequest, Actor: p.Sender.Login, Raw: body,
		PullRequest: &integration.PullRequestEvent{
			Repo: p.Repository.FullName, PullRequest: p.PullRequest.pullRequest(),
			Changed: slices.Contains(pullRequestActions, p.Action),
		},
	}
}

// ListPullRequests implements integration.PullRequestReader.
func (a *Adapter) ListPullRequests(ctx context.Context, cred integration.Credential, repo string) ([]integration.PullRequest, error) {
	if cred.AccessToken == "" {
		return nil, fmt.Errorf("github: access token is required")
	}
	endpoint := fmt.Sprintf("%s/repos/%s/pulls?state=all&sort=updated&direction=desc&per_page=100", a.baseURLFor(cred), strings.TrimSpace(repo))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+cred.AccessToken)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := a.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("github pulls: status %d", resp.StatusCode)
	}
	var rows []pullRow
	if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
		return nil, err
	}
	out := make([]integration.PullRequest, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.pullRequest())
	}
	return out, nil
}
