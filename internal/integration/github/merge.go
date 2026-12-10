package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// graphqlURL is next to the REST base: api.github.com/graphql, or
// /api/graphql beside an Enterprise server's /api/v3.
func (a *Adapter) graphqlURL(cred integration.Credential) string {
	return strings.TrimSuffix(a.baseURLFor(cred), "/v3") + "/graphql"
}

// send makes a request and decodes its answer into out, if any. An error
// carries GitHub's own message, which says why a merge was refused.
func (a *Adapter) send(ctx context.Context, method, endpoint string, cred integration.Credential, body, out any) error {
	if cred.AccessToken == "" {
		return errors.New("github: access token is required")
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+cred.AccessToken)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		var refusal struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(answer, &refusal) == nil && refusal.Message != "" {
			return fmt.Errorf("github: %s (status %d)", refusal.Message, resp.StatusCode)
		}
		return fmt.Errorf("github: status %d", resp.StatusCode)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(answer, out)
}

const mergeQuery = `query($owner: String!, $name: String!, $number: Int!) {
  repository(owner: $owner, name: $name) {
    mergeCommitAllowed squashMergeAllowed rebaseMergeAllowed
    pullRequest(number: $number) {
      id state isDraft headRefOid baseRefName mergeable mergeStateStatus reviewDecision
      commits(last: 1) { nodes { commit { statusCheckRollup {
        state
        contexts(first: 100) { nodes {
          ... on CheckRun { name conclusion }
          ... on StatusContext { context state }
        } }
      } } } }
    }
  }
}`

type mergeRow struct {
	ID               string `json:"id"`
	State            string `json:"state"`
	IsDraft          bool   `json:"isDraft"`
	HeadRefOid       string `json:"headRefOid"`
	BaseRefName      string `json:"baseRefName"`
	Mergeable        string `json:"mergeable"`
	MergeStateStatus string `json:"mergeStateStatus"`
	ReviewDecision   string `json:"reviewDecision"`
	Commits          struct {
		Nodes []struct {
			Commit struct {
				Rollup *struct {
					State    string `json:"state"`
					Contexts struct {
						Nodes []struct {
							Name       string `json:"name"`
							Conclusion string `json:"conclusion"`
							Context    string `json:"context"`
							State      string `json:"state"`
						} `json:"nodes"`
					} `json:"contexts"`
				} `json:"statusCheckRollup"`
			} `json:"commit"`
		} `json:"nodes"`
	} `json:"commits"`
}

func (a *Adapter) mergeRow(ctx context.Context, cred integration.Credential, repo string, number int) (*mergeRow, []string, bool, error) {
	owner, name, _ := strings.Cut(strings.TrimSpace(repo), "/")
	var out struct {
		Data struct {
			Repository *struct {
				MergeCommitAllowed bool      `json:"mergeCommitAllowed"`
				SquashMergeAllowed bool      `json:"squashMergeAllowed"`
				RebaseMergeAllowed bool      `json:"rebaseMergeAllowed"`
				PullRequest        *mergeRow `json:"pullRequest"`
			} `json:"repository"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := a.send(ctx, http.MethodPost, a.graphqlURL(cred), cred, map[string]any{
		"query": mergeQuery, "variables": map[string]any{"owner": owner, "name": name, "number": number},
	}, &out); err != nil {
		return nil, nil, false, err
	}
	// A token that may not read checks gets the rest, with an error.
	if out.Data.Repository == nil || out.Data.Repository.PullRequest == nil {
		if len(out.Errors) > 0 {
			return nil, nil, false, fmt.Errorf("github: %s", out.Errors[0].Message)
		}
		return nil, nil, false, fmt.Errorf("github: no pull request #%d in %s", number, repo)
	}
	var methods []string
	for method, allowed := range map[string]bool{
		integration.MergeCommit: out.Data.Repository.MergeCommitAllowed,
		integration.MergeSquash: out.Data.Repository.SquashMergeAllowed,
		integration.MergeRebase: out.Data.Repository.RebaseMergeAllowed,
	} {
		if allowed {
			methods = append(methods, method)
		}
	}
	return out.Data.Repository.PullRequest, integration.SortMergeMethods(methods), len(out.Errors) > 0, nil
}

// MergeStatus implements integration.PullRequestMerger.
func (a *Adapter) MergeStatus(ctx context.Context, cred integration.Credential, repo string, number int) (integration.MergeStatus, error) {
	row, methods, partial, err := a.mergeRow(ctx, cred, repo, number)
	if err != nil {
		return integration.MergeStatus{}, err
	}
	status := integration.MergeStatus{
		State: strings.ToLower(row.State), HeadSHA: row.HeadRefOid, Base: row.BaseRefName, Methods: methods,
		Merge: integration.MergeUnknown, Checks: "none", FailedChecks: []string{},
	}
	if row.IsDraft && status.State == "open" {
		status.State = "draft"
	}
	switch {
	case row.Mergeable == "CONFLICTING":
		status.Merge = integration.MergeConflict
	case row.MergeStateStatus == "BLOCKED":
		status.Merge = integration.MergeBlocked
	case row.MergeStateStatus == "BEHIND":
		status.Merge = integration.MergeBehind
	case row.Mergeable == "MERGEABLE":
		status.Merge = integration.MergeClean
	}
	status.Review = strings.ToLower(row.ReviewDecision)
	if len(row.Commits.Nodes) == 0 || row.Commits.Nodes[0].Commit.Rollup == nil {
		if partial {
			status.Checks = "unknown"
		}
		return status, nil
	}
	rollup := row.Commits.Nodes[0].Commit.Rollup
	switch rollup.State {
	case "SUCCESS":
		status.Checks = "passing"
	case "FAILURE", "ERROR":
		status.Checks = "failing"
	default:
		status.Checks = "pending"
	}
	for _, c := range rollup.Contexts.Nodes {
		switch c.Conclusion + c.State {
		case "FAILURE", "TIMED_OUT", "CANCELLED", "ACTION_REQUIRED", "STARTUP_FAILURE", "ERROR":
			status.FailedChecks = append(status.FailedChecks, c.Name+c.Context)
		}
	}
	return status, nil
}

// MarkReady implements integration.PullRequestMerger. Only GraphQL can.
func (a *Adapter) MarkReady(ctx context.Context, cred integration.Credential, repo string, number int) error {
	row, _, _, err := a.mergeRow(ctx, cred, repo, number)
	if err != nil {
		return err
	}
	var out struct {
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := a.send(ctx, http.MethodPost, a.graphqlURL(cred), cred, map[string]any{
		"query":     `mutation($id: ID!) { markPullRequestReadyForReview(input: {pullRequestId: $id}) { clientMutationId } }`,
		"variables": map[string]any{"id": row.ID},
	}, &out); err != nil {
		return err
	}
	if len(out.Errors) > 0 {
		return fmt.Errorf("github: %s", out.Errors[0].Message)
	}
	return nil
}

// Merge implements integration.PullRequestMerger.
func (a *Adapter) Merge(ctx context.Context, cred integration.Credential, repo string, number int, headSHA, method string) error {
	return a.send(ctx, http.MethodPut, fmt.Sprintf("%s/repos/%s/pulls/%d/merge", a.baseURLFor(cred), strings.TrimSpace(repo), number), cred,
		map[string]string{"sha": headSHA, "merge_method": method}, nil)
}
