package gitlab

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

type mergeRow struct {
	Title               string `json:"title"`
	State               string `json:"state"`
	Draft               bool   `json:"draft"`
	SHA                 string `json:"sha"`
	TargetBranch        string `json:"target_branch"`
	HasConflicts        bool   `json:"has_conflicts"`
	DetailedMergeStatus string `json:"detailed_merge_status"`
	HeadPipeline        *struct {
		Status string `json:"status"`
	} `json:"head_pipeline"`
}

// mergeRequest reads or changes one merge request.
func (a *Adapter) mergeRequest(ctx context.Context, method string, cred integration.Credential, repo string, number int, suffix string, body any) (mergeRow, error) {
	var row mergeRow
	resp, err := a.do(ctx, method, projectEndpoint(a.base(cred), repo)+"/merge_requests/"+strconv.Itoa(number)+suffix, cred, body)
	if err != nil {
		return row, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		var refusal struct {
			Message any `json:"message"`
		}
		if json.NewDecoder(resp.Body).Decode(&refusal) == nil && refusal.Message != nil {
			return row, fmt.Errorf("gitlab: %v (status %d)", refusal.Message, resp.StatusCode)
		}
		return row, fmt.Errorf("gitlab: status %d", resp.StatusCode)
	}
	return row, json.NewDecoder(resp.Body).Decode(&row)
}

// MergeStatus implements integration.PullRequestMerger.
func (a *Adapter) MergeStatus(ctx context.Context, cred integration.Credential, repo string, number int) (integration.MergeStatus, error) {
	row, err := a.mergeRequest(ctx, http.MethodGet, cred, repo, number, "", nil)
	if err != nil {
		return integration.MergeStatus{}, err
	}
	status := integration.MergeStatus{
		State: row.State, HeadSHA: row.SHA, Base: row.TargetBranch, Checks: "none", FailedChecks: []string{},
		Methods: []string{integration.MergeCommit, integration.MergeSquash},
	}
	if row.State == "opened" {
		status.State = "open"
		if row.Draft {
			status.State = "draft"
		}
	}
	switch row.DetailedMergeStatus {
	case "mergeable", "draft_status":
		status.Merge = integration.MergeClean
	case "unchecked", "checking", "preparing", "approvals_syncing", "":
		status.Merge = integration.MergeUnknown
	case "conflict", "broken_status":
		status.Merge = integration.MergeConflict
	case "need_rebase":
		status.Merge = integration.MergeBehind
	default:
		status.Merge = integration.MergeBlocked
	}
	if row.HasConflicts {
		status.Merge = integration.MergeConflict
	}
	switch row.DetailedMergeStatus {
	case "not_approved":
		status.Review = "review_required"
	case "requested_changes":
		status.Review = "changes_requested"
	}
	if row.HeadPipeline != nil {
		switch row.HeadPipeline.Status {
		case "success":
			status.Checks = "passing"
		case "failed", "canceled":
			status.Checks = "failing"
		case "skipped":
		default:
			status.Checks = "pending"
		}
	}
	return status, nil
}

var draftPrefix = regexp.MustCompile(`(?i)^\s*(\[(draft|wip)\]|(draft|wip):|\(draft\))\s*`)

// MarkReady implements integration.PullRequestMerger: on GitLab the title
// says whether a merge request is a draft.
func (a *Adapter) MarkReady(ctx context.Context, cred integration.Credential, repo string, number int) error {
	row, err := a.mergeRequest(ctx, http.MethodGet, cred, repo, number, "", nil)
	if err != nil || !row.Draft {
		return err
	}
	_, err = a.mergeRequest(ctx, http.MethodPut, cred, repo, number, "", map[string]string{"title": draftPrefix.ReplaceAllString(row.Title, "")})
	return err
}

// Merge implements integration.PullRequestMerger.
func (a *Adapter) Merge(ctx context.Context, cred integration.Credential, repo string, number int, headSHA, method string) error {
	_, err := a.mergeRequest(ctx, http.MethodPut, cred, repo, number, "/merge", map[string]any{"sha": headSHA, "squash": method == integration.MergeSquash})
	return err
}
