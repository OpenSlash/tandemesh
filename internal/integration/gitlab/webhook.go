package gitlab

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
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

// VerifyWithSecret checks the X-Gitlab-Token header.
func (a *Adapter) VerifyWithSecret(r *http.Request, body []byte, secret string) error {
	token := r.Header.Get("X-Gitlab-Token")
	if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(secret)) != 1 {
		return errors.New("gitlab: invalid webhook token")
	}
	return nil
}

func (a *Adapter) HasWebhookSecret() bool { return a.Secret != "" }

type gitlabEvent struct {
	ObjectKind string `json:"object_kind"`
	User       struct {
		Name string `json:"name"`
	} `json:"user"`
	Project struct {
		PathWithNamespace string `json:"path_with_namespace"`
		WebURL            string `json:"web_url"`
	} `json:"project"`
	ObjectAttributes struct {
		ID           int    `json:"id"`
		IID          int    `json:"iid"`
		Title        string `json:"title"`
		Description  string `json:"description"`
		State        string `json:"state"`
		URL          string `json:"url"`
		UpdatedAt    string `json:"updated_at"`
		Action       string `json:"action"`
		Note         string `json:"note"`
		NoteableType string `json:"noteable_type"`
		NoteableIID  int    `json:"noteable_iid"`
		SourceBranch string `json:"source_branch"`
		Ref          string `json:"ref"`
		Status       string `json:"status"`
		SHA          string `json:"sha"`
	} `json:"object_attributes"`
	Issue *struct {
		IID         int    `json:"iid"`
		Title       string `json:"title"`
		Description string `json:"description"`
		State       string `json:"state"`
		URL         string `json:"url"`
		UpdatedAt   string `json:"updated_at"`
		Author      struct {
			Name string `json:"name"`
		} `json:"author"`
		Labels []gitlabLabel `json:"labels"`
	} `json:"issue"`
	Commit struct {
		ID      string `json:"id"`
		Message string `json:"message"`
		Title   string `json:"title"`
	} `json:"commit"`
	MergeRequest *struct {
		IID          int    `json:"iid"`
		SourceBranch string `json:"source_branch"`
	} `json:"merge_request"`
	Labels    []gitlabLabel `json:"labels"`
	Assignees []struct {
		Name string `json:"name"`
	} `json:"assignees"`
	Changes map[string]json.RawMessage `json:"changes"`
}

// gitlabLabel is a label in an event; the REST API lists plain names instead.
type gitlabLabel struct {
	Title string `json:"title"`
}

func labelTitles(labels []gitlabLabel) []string {
	titles := make([]string, 0, len(labels))
	for _, l := range labels {
		titles = append(titles, l.Title)
	}
	return titles
}

// Parse implements integration.Webhook.
func (a *Adapter) Parse(body []byte) (integration.Event, error) {
	var head struct {
		ObjectKind string `json:"object_kind"`
	}
	if err := json.Unmarshal(body, &head); err == nil && head.ObjectKind == "merge_request" {
		return parseMergeRequest(body)
	}
	var p gitlabEvent
	if err := json.Unmarshal(body, &p); err != nil {
		return integration.Event{}, fmt.Errorf("gitlab: decode payload: %w", err)
	}
	if p.Project.PathWithNamespace == "" {
		return integration.Event{}, errors.New("gitlab: missing project")
	}
	kind := p.ObjectKind
	text := ""
	commentID := ""
	if kind == "note" {
		if p.ObjectAttributes.NoteableType != "Issue" {
			return integration.Event{Kind: "skip"}, nil
		}
		kind = "comment"
		text = p.ObjectAttributes.Note
		if p.ObjectAttributes.ID != 0 {
			commentID = strconv.Itoa(p.ObjectAttributes.ID)
		}
	}
	if kind == "pipeline" {
		return integration.Event{
			Delivery: p.ObjectAttributes.URL + ":" + p.ObjectAttributes.SHA,
			Kind:     "pipeline",
			Actor:    p.User.Name,
			Raw:      body,
			Pipeline: &integration.PipelineEvent{
				ID:            strconv.Itoa(p.ObjectAttributes.ID),
				Project:       p.Project.PathWithNamespace,
				Ref:           p.ObjectAttributes.Ref,
				SHA:           p.ObjectAttributes.SHA,
				Status:        p.ObjectAttributes.Status,
				URL:           p.ObjectAttributes.URL,
				CommitMessage: p.Commit.Message,
				CommitTitle:   p.Commit.Title,
			},
		}, nil
	}
	if kind != "issue" && kind != "comment" {
		return integration.Event{Kind: "skip"}, nil
	}
	if kind == "issue" && p.ObjectAttributes.Action != "" {
		kind = p.ObjectAttributes.Action
	}
	if kind == "update" {
		for _, field := range []string{"assignees", "assignee_id", "assignee_ids"} {
			if _, ok := p.Changes[field]; ok {
				kind = "assigned"
				break
			}
		}
	}
	labels := labelTitles(p.Labels)
	if p.Issue != nil {
		// A comment carries its issue, and the labels with it.
		labels = labelTitles(p.Issue.Labels)
	}
	assignee := ""
	if len(p.Assignees) > 0 {
		assignee = p.Assignees[0].Name
	}
	var raw map[string]json.RawMessage
	_ = json.Unmarshal(body, &raw)
	_, assigneeKnown := raw["assignees"]
	description := p.ObjectAttributes.Description
	if p.Issue != nil {
		description = p.Issue.Description
	}
	return integration.Event{
		Delivery:      p.ObjectAttributes.URL + ":" + p.ObjectAttributes.UpdatedAt,
		Kind:          kind,
		CommentID:     commentID,
		Actor:         p.User.Name,
		Labels:        labels,
		Assignee:      assignee,
		AssigneeKnown: assigneeKnown,
		Attachments:   attachmentsFromDescription(description, p.Project.WebURL),
		Text:          text,
		Raw:           body,
	}, nil
}

// Normalize implements integration.Webhook.
func (a *Adapter) Normalize(ev integration.Event) (domain.WorkRef, domain.Snapshot, string, string, error) {
	var p gitlabEvent
	if err := json.Unmarshal(ev.Raw, &p); err != nil {
		return domain.WorkRef{}, domain.Snapshot{}, "", "", err
	}
	issue := p.Issue
	iid := p.ObjectAttributes.IID
	title, body, state, url, updated := p.ObjectAttributes.Title, p.ObjectAttributes.Description,
		p.ObjectAttributes.State, p.ObjectAttributes.URL, p.ObjectAttributes.UpdatedAt
	if issue != nil {
		iid = issue.IID
		title, body, state, url, updated = issue.Title, issue.Description, issue.State, issue.URL, issue.UpdatedAt
	}
	if iid == 0 {
		return domain.WorkRef{}, domain.Snapshot{}, "", "SKIP_EVENT_ACTION", nil
	}
	work := domain.WorkRef{
		Provider: "gitlab", Instance: p.Project.PathWithNamespace, Type: "issue",
		ID: strconv.Itoa(iid), URL: url, Revision: normalizeRevision(updated),
	}
	snap := domain.Snapshot{
		Title: title, Body: body, Labels: ev.Labels,
		Author: ev.Actor, Assignee: ev.Assignee, Status: state,
		StatusGroup: issueGroup(state),
	}
	if ev.Kind == "comment" {
		snap.BodyHash = hash(ev.Text)
		return work, snap, "Comment: " + ev.Text, "", nil
	}
	if ev.Kind == "close" || ev.Kind == "closed" {
		snap.Status = "closed"
		snap.StatusGroup = "completed"
	}
	if ev.Kind == "reopen" || ev.Kind == "reopened" {
		snap.Status = "opened"
		snap.StatusGroup = "started"
	}
	prompt := "Fix the following GitLab issue.\n\nIID: " + work.ID + "\nTitle: " + title + "\nURL: " + url
	return work, snap, prompt, "", nil
}

func hash(value string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(value)))
	return fmt.Sprintf("%x", sum[:12])
}

// parseMergeRequest has its own payload type: merge request labels are
// objects, and its attributes are not an issue's.
func parseMergeRequest(body []byte) (integration.Event, error) {
	var p struct {
		User struct {
			Name string `json:"name"`
		} `json:"user"`
		Project struct {
			PathWithNamespace string `json:"path_with_namespace"`
		} `json:"project"`
		Labels           []gitlabLabel `json:"labels"`
		ObjectAttributes struct {
			IID             int    `json:"iid"`
			Title           string `json:"title"`
			Description     string `json:"description"`
			State           string `json:"state"`
			Action          string `json:"action"`
			URL             string `json:"url"`
			UpdatedAt       string `json:"updated_at"`
			SourceBranch    string `json:"source_branch"`
			TargetBranch    string `json:"target_branch"`
			SourceProjectID int    `json:"source_project_id"`
			TargetProjectID int    `json:"target_project_id"`
			MergeCommitSHA  string `json:"merge_commit_sha"`
			Draft           bool   `json:"draft"`
			LastCommit      struct {
				ID string `json:"id"`
			} `json:"last_commit"`
		} `json:"object_attributes"`
	}
	if err := json.Unmarshal(body, &p); err != nil {
		return integration.Event{}, fmt.Errorf("gitlab: decode merge request: %w", err)
	}
	if p.Project.PathWithNamespace == "" {
		return integration.Event{}, errors.New("gitlab: missing project")
	}
	mr := p.ObjectAttributes
	pr := integration.PullRequest{
		Number: mr.IID, URL: mr.URL, Title: mr.Title, Body: mr.Description, Author: p.User.Name,
		Branch: mr.SourceBranch, Base: mr.TargetBranch, HeadSHA: mr.LastCommit.ID, Draft: mr.Draft, Labels: labelTitles(p.Labels),
	}
	if mr.SourceProjectID == mr.TargetProjectID {
		pr.HeadRepo = p.Project.PathWithNamespace
	}
	// Any later edit moves updated_at too; only these say when it closed.
	if mr.Action == "merge" || mr.Action == "close" {
		pr.ClosedAt, _ = parseTime(mr.UpdatedAt)
	}
	return integration.Event{
		Delivery: mr.URL + ":" + mr.UpdatedAt, Kind: domain.WorkPullRequest, Actor: p.User.Name, Raw: body,
		PullRequest: &integration.PullRequestEvent{
			Repo:        p.Project.PathWithNamespace,
			PullRequest: mergeState(pr, mr.State, mr.UpdatedAt, mr.MergeCommitSHA),
			Changed:     slices.Contains([]string{"open", "reopen", "update", "merge", "close"}, mr.Action),
		},
	}, nil
}
