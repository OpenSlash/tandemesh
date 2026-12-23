package api

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/OpenSlash/tandemesh/internal/brand"
	"github.com/OpenSlash/tandemesh/internal/domain"
)

// publishAction is the git job that commits what a group left in its shared
// worktree, pushes the branch and opens a draft pull request.
const publishAction = "publish"

// updateAction is the git job for work on an existing pull request: commit
// and push its branch, open nothing. Machines run it as "ship".
const updateAction = "update"

// readsOnly tells whether the group works on a pull request it may not push
// to, so its report is all there is.
func (s *Server) readsOnly(ctx context.Context, gr *domain.GroupRun) bool {
	task, err := s.store.GetTask(ctx, gr.TaskID)
	return err == nil && task != nil && task.WorkType == domain.WorkPullRequest && !pullRequestPushable(task)
}

// publishGroupWork queues that job once a flow ends with work in a
// repository. Tandemesh stops at the draft: a person reviews and merges.
// An investigation changes no code, so it publishes nothing.
func (s *Server) publishGroupWork(ctx context.Context, gr *domain.GroupRun) {
	if gr.Status != domain.GroupRunSucceeded || gr.WorktreeRunID == "" || gr.PublishJobID != "" || gr.Kind == domain.GroupKindInvestigate {
		return
	}
	if !flowOf(gr).OpensPullRequest() {
		// Called once, as the run ends: a finished run is not stepped again.
		s.addTeamNote(ctx, gr.TaskID, "Tandemesh", "The changes were not pushed: they stay in the worktree for a person to check and push.")
		return
	}
	task, err := s.store.GetTask(ctx, gr.TaskID)
	if err == nil && task != nil && task.WorkType == domain.WorkPullRequest && !pullRequestPushable(task) {
		return
	}
	fail := func(reason string) {
		gr.PublishError = reason
		s.notifyGroupUnpublished(ctx, gr)
		s.addTeamNote(ctx, gr.TaskID, "Tandemesh", "The work was not published: "+reason)
	}
	run, err := s.store.GetRun(ctx, gr.WorktreeRunID)
	if err != nil || run == nil || run.MachineID == "" {
		fail("the shared worktree has no execution machine")
		return
	}
	wt, err := s.store.GetWorktreeByRun(ctx, run.ID)
	if err != nil || wt == nil || wt.Path == "" {
		fail("the shared worktree was not recorded")
		return
	}
	if task == nil {
		fail("the task is gone")
		return
	}
	summary := s.groupSummary(ctx, gr)
	action, message := publishAction, publishMessage(task, summary)
	if task.WorkType == domain.WorkPullRequest {
		action, message = updateAction, updateMessage(task, summary)
	}
	job, err := s.store.CreateGitJob(ctx, &domain.GitJob{
		WorktreeID: wt.ID,
		MachineID:  run.MachineID,
		Path:       wt.Path,
		Action:     action,
		Message:    message,
	})
	if err != nil {
		fail(err.Error())
		return
	}
	gr.PublishJobID = job.ID
}

// publishMessage is the commit message and the pull request: the task's
// title, then the group's summary, which says what changed and why.
func publishMessage(task *domain.Task, summary string) string {
	title := strings.TrimSpace(task.Title)
	if title == "" {
		title = "Work on " + task.ID
	}
	msg := title
	if summary != "" {
		msg += "\n\n" + summary
	}
	if task.URL != "" {
		msg += "\n\nRefs: " + task.URL
	}
	return msg
}

// updateMessage commits work on an existing pull request: what changed this
// time. The pull request's title already says what it is about.
func updateMessage(task *domain.Task, summary string) string {
	subject, _, _ := strings.Cut(strings.TrimSpace(summary), "\n")
	subject = strings.TrimSpace(strings.TrimLeft(subject, "#*- "))
	if subject == "" {
		return publishMessage(task, summary)
	}
	if runes := []rune(subject); len(runes) > 72 {
		subject = string(runes[:71]) + "…"
	}
	return subject + "\n\n" + strings.TrimSpace(summary)
}

// groupSummary describes the work for the pull request: the summary step's
// reply, or with one part done and so no summary, that part's own report.
// Its machine-readable block is dropped.
func (s *Server) groupSummary(ctx context.Context, gr *domain.GroupRun) string {
	runID := gr.SummaryRunID
	if runID == "" {
		parts := doneParts(gr)
		if len(parts) == 0 {
			return ""
		}
		runID = parts[len(parts)-1].RunID
	}
	if _, done, err := s.runResult(ctx, runID, "summary"); !done || err != nil {
		return ""
	}
	// The final message is the agent's report; earlier ones narrate the
	// steps it was taking and do not belong in a pull request.
	return reportOf(jsonBlock.ReplaceAllString(trimOutput(s.finalAgentMessage(ctx, runID)), ""))
}

// reportLine marks the report. It is not anchored to a line: codex joins
// the messages of a turn without a newline, so the marker can follow the
// last sentence of the narration directly.
var reportLine = regexp.MustCompile(`\**REPORT:\**[ \t]*`)

// reportOf is the part of a reply after its last REPORT: line, without
// MEMORY: lessons; a reply with no such line is kept whole. Some runtimes
// send a whole run as one message, so the marker is what separates the
// report from the narration before it.
func reportOf(text string) string {
	if locs := reportLine.FindAllStringIndex(text, -1); len(locs) > 0 {
		text = text[locs[len(locs)-1][1]:]
	}
	text = memoryLine.ReplaceAllString(text, "")
	return strings.TrimSpace(text)
}

// finalAgentMessage is the last complete message the agent wrote in a run.
func (s *Server) finalAgentMessage(ctx context.Context, runID string) string {
	events, err := s.store.ListEventsTail(ctx, runID, 500)
	if err != nil {
		return ""
	}
	for i := len(events) - 1; i >= 0; i-- {
		ev := events[i]
		if ev.Type != "agent.message.complete" {
			continue
		}
		if role, _ := ev.Payload["role"].(string); role != "assistant" {
			continue
		}
		if text, _ := ev.Payload["text"].(string); strings.TrimSpace(text) != "" {
			return text
		}
	}
	return ""
}

// groupPublished records what the publish job did on its group run and
// tells the task where the draft is.
func (s *Server) groupPublished(ctx context.Context, job *domain.GitJob, status, result, errMsg string) {
	wt, err := s.store.GetWorktree(ctx, job.WorktreeID)
	if err != nil || wt == nil {
		return
	}
	run, err := s.store.GetRun(ctx, wt.RunID)
	if err != nil || run == nil || run.TaskID == "" {
		return
	}
	s.groupMu.Lock()
	defer s.groupMu.Unlock()
	runs, err := s.store.ListGroupRuns(ctx, run.TaskID, "")
	if err != nil {
		return
	}
	for _, gr := range runs {
		if gr.PublishJobID != job.ID {
			continue
		}
		var out struct {
			URL string `json:"url"`
		}
		if result != "" {
			_ = json.Unmarshal([]byte(result), &out) //nolint:errcheck // a result without a URL counts as a failure below
		}
		if status == "succeeded" && job.Action == updateAction {
			s.pullRequestUpdated(ctx, gr, result)
		} else if status == "succeeded" && out.URL != "" {
			gr.PullRequest = out.URL
			s.addTeamNote(ctx, gr.TaskID, "Tandemesh", fmt.Sprintf("Draft pull request opened: %s\nReview it and merge it when it is ready; Tandemesh never merges.", out.URL))
			s.reportGroupResult(ctx, gr, "**"+brand.Name+" group opened a draft pull request**: "+out.URL+"\n\n"+s.groupSummary(ctx, gr))
		} else {
			if errMsg == "" {
				errMsg = "no pull request was opened"
				if job.Action == updateAction {
					errMsg = "the push failed"
				}
			}
			// GitHub refuses a pull request for a branch with nothing on it;
			// say what that means instead of passing its error on.
			if strings.Contains(errMsg, "No commits between") {
				errMsg = "the members changed no code, so there was nothing to open a pull request for"
			}
			gr.PublishError = errMsg
			s.addTeamNote(ctx, gr.TaskID, "Tandemesh", "The work stayed on its branch and was not published: "+errMsg)
			// No change is a result like any other; a failed push is for a
			// person to sort out.
			if strings.Contains(errMsg, "changed no code") {
				s.reportGroupResult(ctx, gr, "**"+brand.Name+" group result**: no code changed, so no pull request.\n\n"+s.groupSummary(ctx, gr))
			} else {
				s.notifyGroupUnpublished(ctx, gr)
			}
		}
		// An older group's push says nothing about a newer one's failure.
		if status == "succeeded" && gr.PublishError == "" && gr.ID == runs[0].ID {
			s.closeUnpublished(ctx, gr.TaskID)
		}
		if err := s.store.UpdateGroupRun(ctx, gr); err != nil {
			s.log.Warn("save published group run", "groupRun", gr.ID, "err", err)
		}
		return
	}
}

// pullRequestUpdated tells the task, and the pull request, what a group's
// work on it came to: new commits, or a review that changed nothing.
func (s *Server) pullRequestUpdated(ctx context.Context, gr *domain.GroupRun, result string) {
	task, err := s.store.GetTask(ctx, gr.TaskID)
	if err != nil || task == nil {
		return
	}
	gr.PullRequest = task.URL
	var out struct {
		LastCommit string `json:"lastCommit"`
	}
	_ = json.Unmarshal([]byte(result), &out) //nolint:errcheck // without a commit the push is reported as one
	commit, _, _ := strings.Cut(out.LastCommit, " ")
	// The task's own revision may already be the push: a poll sees it, and
	// work handed to another machine is pushed on the way.
	before := ""
	if first := s.firstGroupRun(ctx, gr); first != nil {
		before = first.Work.Revision
	}
	if commit != "" && strings.HasPrefix(before, commit) {
		s.addTeamNote(ctx, gr.TaskID, "Tandemesh", "The group changed no code on the pull request.")
		s.reportGroupResult(ctx, gr, "**"+brand.Name+" group result**: no code changed.\n\n"+s.groupSummary(ctx, gr))
		return
	}
	s.addTeamNote(ctx, gr.TaskID, "Tandemesh", fmt.Sprintf("Pushed %s to %s. Review it and merge it when it is ready; Tandemesh never merges.", commit, task.URL))
	s.reportGroupResult(ctx, gr, "**"+brand.Name+" group pushed its changes**: "+commit+"\n\n"+s.groupSummary(ctx, gr))
}
