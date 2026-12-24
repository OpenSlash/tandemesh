package api

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/scheduler"
)

// pushChangesAction is the git job that commits what sent back work changed
// and pushes it to the branch that is already published.
const pushChangesAction = "push_changes"

// eventWorkspacePublished is a machine's word that a run's branch was on
// origin before the run, and whether the run left changes it lacks.
const eventWorkspacePublished = "workspace.published"

// pushSentBack brings what a person already has up to date after a run they
// sent back: a pull request that still shows the old code invites a wrong
// merge. It holds for one agent's work and a group's, on any platform, since
// it goes by the branch. Work that was never published stays where it is,
// except a group's that failed to: that is tried again.
func (s *Server) pushSentBack(ctx context.Context, run *domain.Run) {
	if domain.GuestIDOf(run.CreatedBy) != "" {
		return // the owner looks at a guest's work before it goes out
	}
	if run.TaskID == "" || run.Repo == "" || run.Role == domain.RoleReviewer || run.Role == "chat" ||
		s.inGroupRun(ctx, run) || !s.goesOnInSession(ctx, run) {
		return
	}
	if s.republishGroupWork(ctx, run) {
		return
	}
	events, err := s.store.ListEventsOfTypes(ctx, run.ID, eventWorkspacePublished)
	if err != nil {
		s.log.Warn("read published branch", "run", run.ID, "err", err)
		return
	}
	if len(events) == 0 {
		return
	}
	last := events[len(events)-1].Payload
	if unpushed, _ := last["unpushed"].(bool); !unpushed {
		// The agent pushed it itself, or changed nothing.
		s.closeUnpublished(ctx, run.TaskID)
		return
	}
	task, err := s.store.GetTask(ctx, run.TaskID)
	if err != nil || task == nil || task.WorkType == domain.WorkPullRequest && !pullRequestPushable(task) {
		return
	}
	wt, err := s.store.GetWorktreeByRun(ctx, run.ID)
	if err != nil || wt == nil {
		s.notifyUnpushed(ctx, task, "the worktree was not recorded")
		return
	}
	path, _ := last["path"].(string)
	branch, _ := last["branch"].(string)
	if _, err := s.store.CreateGitJob(ctx, &domain.GitJob{
		WorktreeID: wt.ID, MachineID: run.MachineID, Path: path, Branch: branch, Action: pushChangesAction,
		Message: publishMessage(task, reportOf(s.finalAgentMessage(ctx, run.ID))),
	}); err != nil {
		s.notifyUnpushed(ctx, task, err.Error())
	}
}

// goesOnInSession tells whether run continues earlier work on its task.
func (s *Server) goesOnInSession(ctx context.Context, run *domain.Run) bool {
	if run.SessionID == "" {
		return false
	}
	runs, err := s.store.ListRunsByTask(ctx, run.TaskID)
	return err == nil && slices.ContainsFunc(runs, func(r *domain.Run) bool {
		return r.ID != run.ID && r.SessionID == run.SessionID && r.CreatedAt.Before(run.CreatedAt)
	})
}

// republishGroupWork publishes again, with what run changed, when run went on
// in the worktree of a group whose work could not be published.
func (s *Server) republishGroupWork(ctx context.Context, run *domain.Run) bool {
	if path, _ := scheduler.GroupWorktree(ctx, s.store, run, run.MachineID); path == "" {
		return false
	}
	s.groupMu.Lock()
	defer s.groupMu.Unlock()
	groups, err := s.store.ListGroupRuns(ctx, run.TaskID, "")
	if err != nil || len(groups) == 0 {
		return false
	}
	gr := groups[0]
	if gr.PublishError == "" || gr.PullRequest != "" {
		return false
	}
	gr.PublishJobID, gr.PublishError = "", ""
	s.publishGroupWork(ctx, gr)
	if err := s.store.UpdateGroupRun(ctx, gr); err != nil {
		s.log.Warn("publish group work again", "groupRun", gr.ID, "err", err)
	}
	return true
}

// sentBackPushed tells the task what came of the push.
func (s *Server) sentBackPushed(ctx context.Context, job *domain.GitJob, status, result, errMsg string) {
	wt, err := s.store.GetWorktree(ctx, job.WorktreeID)
	if err != nil || wt == nil || wt.TaskID == "" {
		return
	}
	task, err := s.store.GetTask(ctx, wt.TaskID)
	if err != nil || task == nil {
		return
	}
	if status != "succeeded" {
		if errMsg == "" {
			errMsg = "the push failed"
		}
		s.notifyUnpushed(ctx, task, errMsg)
		return
	}
	var out struct {
		URL        string `json:"url"`
		LastCommit string `json:"lastCommit"`
	}
	_ = json.Unmarshal([]byte(result), &out) //nolint:errcheck // without a result the push is reported without details
	commit, _, _ := strings.Cut(out.LastCommit, " ")
	where := out.URL
	if where == "" {
		where = "branch " + wt.Branch
	}
	s.addTeamNote(ctx, task.ID, "Tandemesh", fmt.Sprintf("Pushed %s to %s. Review it and merge it when it is ready; Tandemesh never merges.", commit, where))
	s.closeUnpublished(ctx, task.ID)
}

// notifyUnpushed tells people that what they have is behind the work.
func (s *Server) notifyUnpushed(ctx context.Context, task *domain.Task, reason string) {
	link := "/tasks/" + task.ID
	s.addTeamNote(ctx, task.ID, "Tandemesh", "The new changes were not pushed: "+reason)
	s.openAttention(ctx, &domain.Notification{
		WorkspaceID: task.WorkspaceID, Type: noticeGroupUnpublished,
		Title: task.Title, Body: reason, Link: link, DedupeKey: groupFailedKey(task.ID),
	}, fmt.Sprintf("New changes were not pushed: %s\n%s\n%s", task.Title, truncate(reason, 300), s.cfg.ExternalURL()+link))
}

func (s *Server) closeUnpublished(ctx context.Context, taskID string) {
	if err := s.store.CloseNotification(ctx, groupFailedKey(taskID)); err != nil {
		s.log.Warn("close unpublished notification", "task", taskID, "err", err)
	}
}
