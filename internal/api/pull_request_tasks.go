package api

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/store"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// pullRequestGroups maps a pull request's state to the groups issues use.
var pullRequestGroups = map[string]string{
	"draft": "unstarted", "open": "unstarted", "merged": "completed", "closed": "cancelled",
}

// syncPullRequestTask mirrors a pull request as a task of its repository's
// workspace. One closed before the repository was bound is not imported; one
// opened and merged between two polls is, and so is any that started an
// automation. Nothing else starts an agent on it: see applyAssignmentRules.
func (s *Server) syncPullRequestTask(ctx context.Context, binding *domain.ResourceBinding, repo string, pr integration.PullRequest, started bool) {
	ref := domain.WorkRef{
		Provider: binding.Provider, Instance: repo, Type: domain.WorkPullRequest,
		ID: strconv.Itoa(pr.Number), URL: pr.URL, Revision: pr.HeadSHA,
	}
	state := pr.Status()
	old, err := s.store.GetTask(ctx, store.TaskID(ref))
	if err != nil {
		s.log.Warn("pull request task", "repo", repo, "number", pr.Number, "err", err)
		return
	}
	if old == nil && (!started && closedBeforeBinding(binding, pr) || !trustedPullRequest(binding, pr)) {
		return
	}
	labels := pr.Labels
	if labels == nil {
		labels = []string{}
	}
	if old != nil && (old.HeadBranch != pr.Branch || old.HeadRepo != pr.HeadRepo || old.BaseBranch != pr.Base) {
		if err := s.store.SetTaskBranches(ctx, old.ID, pr.Branch, pr.HeadRepo, pr.Base); err != nil {
			s.log.Warn("pull request branches", "task", old.ID, "err", err)
		}
	}
	// Polls come every minute; writing an unchanged task would put it on
	// top of every list.
	if old != nil && old.Title == pr.Title && old.Body == pr.Body && old.URL == pr.URL && old.Revision == pr.HeadSHA &&
		old.Assignee == pr.Assignee && old.PlatformState == state && slices.Equal(old.Labels, labels) {
		return
	}
	group := pullRequestGroups[state]
	author := pr.Author
	if old != nil && old.Author != "" {
		author = old.Author // GitLab's webhook names who acted instead
	}
	task, err := s.store.EnsureTaskIn(ctx, binding.WorkspaceID, ref, domain.Snapshot{
		Title: pr.Title, Body: pr.Body, Labels: labels, Author: author, Assignee: pr.Assignee,
		Status: state, StatusGroup: group,
	})
	if err != nil || task == nil {
		s.log.Warn("pull request task", "repo", repo, "number", pr.Number, "err", err)
		return
	}
	if old == nil {
		if err := s.store.SetTaskBranches(ctx, task.ID, pr.Branch, pr.HeadRepo, pr.Base); err != nil {
			s.log.Warn("pull request branches", "task", task.ID, "err", err)
		}
	}
	// Only a change on the platform moves the task: a push must not undo
	// "in progress". State maps are about issues and do not apply.
	if old == nil || old.PlatformState != state {
		local := mapPlatformStatus(group, state)
		_ = s.store.SetTaskPlatformState(ctx, task.ID, state, group, local)
		if domain.TaskClosed(local) {
			_ = s.store.SetTaskExecutionState(ctx, task.ID, domain.TaskExecutionCompleted)
			_, _ = s.store.PromoteDependents(ctx, task.ID)
		}
		if old != nil {
			s.recordTaskEvent(ctx, task.ID, "task.pull_request", map[string]any{
				"provider": binding.Provider, "number": pr.Number, "state": state, "url": pr.URL,
			})
		}
	}
	if old == nil {
		if parent := s.pullRequestParent(ctx, binding, repo, pr); parent != "" && parent != task.ID {
			_ = s.store.SetTaskParent(ctx, task.ID, parent)
		}
	}
}

// closedBeforeBinding reports whether a pull request is history the binding
// does not bring in. One closed at an unknown time counts as history.
func closedBeforeBinding(binding *domain.ResourceBinding, pr integration.PullRequest) bool {
	switch pr.Status() {
	case "merged", "closed":
		return pr.ClosedAt.IsZero() || pr.ClosedAt.Before(binding.CreatedAt)
	}
	return false
}

// pullRequestParent is the task a pull request is for: the one whose run
// made its branch, otherwise the only one it mentions.
func (s *Server) pullRequestParent(ctx context.Context, binding *domain.ResourceBinding, repo string, pr integration.PullRequest) string {
	if pr.Branch != "" && strings.EqualFold(pr.HeadRepo, repo) { // a fork can reuse any name
		if id, err := s.store.TaskOfBranch(ctx, binding.WorkspaceID, repo, pr.Branch); err == nil && id != "" {
			return id
		}
	}
	tasks, err := s.store.AllTasks(ctx, store.TaskFilter{Workspace: binding.WorkspaceID, Provider: binding.Provider, Instance: repo})
	if err != nil {
		return ""
	}
	parent := ""
	for _, task := range tasks {
		if !taskKeyMatches(task, pr) {
			continue
		}
		if parent != "" {
			return ""
		}
		parent = task.ID
	}
	return parent
}

// linkPullRequest records a pull request on the tasks it mentions, out of
// tasks, or of all the repository's when nil. It returns how many.
func (s *Server) linkPullRequest(ctx context.Context, binding *domain.ResourceBinding, repo string, pr integration.PullRequest, tasks []*domain.Task) int {
	if !trustedPullRequest(binding, pr) {
		return 0
	}
	if tasks == nil {
		var err error
		if tasks, err = s.store.AllTasks(ctx, store.TaskFilter{
			Workspace: binding.WorkspaceID, Provider: binding.Provider, Instance: repo,
		}); err != nil {
			return 0
		}
	}
	linked := 0
	for _, task := range tasks {
		if !taskKeyMatches(task, pr) {
			continue
		}
		link := &domain.TaskPullRequest{
			ID: "pr_" + ulid.Make().String(), TaskID: task.ID, WorkspaceID: task.WorkspaceID,
			Provider: binding.Provider, Repo: repo, Number: pr.Number,
			URL: pr.URL, Title: pr.Title, State: pr.Status(), Branch: pr.Branch, Author: pr.Author,
		}
		previous := ""
		links, _ := s.store.ListTaskPullRequests(ctx, task.ID)
		for _, l := range links {
			if l.Repo == repo && l.Number == pr.Number {
				previous = l.State
			}
		}
		if err := s.store.UpsertTaskPullRequest(ctx, link); err == nil {
			if previous != link.State {
				s.recordTaskEvent(ctx, task.ID, "task.pull_request", map[string]any{
					"provider": binding.Provider, "number": pr.Number, "state": link.State, "url": pr.URL,
				})
			}
			s.backlinkTaskPullRequest(ctx, task, link)
			linked++
		}
		if pr.Author != "" {
			_, _ = s.store.EnsureExternalIdentity(ctx, task.WorkspaceID, binding.Provider, pr.Author, pr.Author, "")
		}
	}
	return linked
}
