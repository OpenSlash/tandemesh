package api

import (
	"context"
	"slices"
	"strings"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/store"
)

// noticeRunDone tells the run's owner that work they are not watching
// finished. Chats are watched, a group tells once for all its members, a
// workflow goes on after a step, and a schedule would tell too often, so it
// tells only when it works again.
func (s *Server) noticeRunDone(ctx context.Context, run *domain.Run) {
	if run.TaskID == "" && run.AutomationID == "" || run.Role == "chat" || run.Role == "review" ||
		s.groupMemberRun(ctx, run) || s.workflowStepRun(ctx, run) {
		return
	}
	title := run.Snapshot.Title
	if title == "" {
		title = s.taskTitle(ctx, run.TaskID)
	}
	title = "已完成：" + title
	if run.AutomationID != "" {
		a, err := s.store.GetAutomation(ctx, run.AutomationID)
		if err != nil || a == nil {
			return
		}
		if a.Schedule != "" {
			if recovered, err := s.store.Recovered(ctx, run); err != nil || !recovered {
				return
			}
			title = "已恢复正常：" + a.Name
		}
	}
	link := "/runs/" + run.ID
	if run.TaskID != "" {
		link = "/tasks/" + run.TaskID
	}
	s.openAttention(ctx, &domain.Notification{
		WorkspaceID: run.WorkspaceID, Type: noticeRunDone, UserID: s.ownerOf(ctx, run),
		Title: title, Body: gist(s.finalAgentMessage(ctx, run.ID)), Link: link, DedupeKey: "done:run:" + run.ID,
	}, "")
}

// groupMemberRun reports whether run is a member's part in a group's work,
// which may have ended with it.
func (s *Server) groupMemberRun(ctx context.Context, run *domain.Run) bool {
	if run.TaskID == "" {
		return false
	}
	groups, err := s.store.ListGroupRuns(ctx, run.TaskID, "")
	if err != nil {
		return false
	}
	return slices.ContainsFunc(groups, func(gr *domain.GroupRun) bool {
		return gr.Status == domain.GroupRunRunning ||
			run.ID == gr.PlanRunID || run.ID == gr.ReviewRunID || run.ID == gr.SummaryRunID ||
			slices.ContainsFunc(gr.Assignments, func(a domain.GroupAssignment) bool { return a.RunID == run.ID })
	})
}

// workflowStepRun reports whether run is a step of a workflow.
func (s *Server) workflowStepRun(ctx context.Context, run *domain.Run) bool {
	if run.TaskID == "" {
		return false
	}
	flows, _, err := s.store.ListWorkflowRuns(ctx, run.WorkspaceID, run.TaskID, store.Page{})
	if err != nil {
		return false
	}
	return slices.ContainsFunc(flows, func(flow *domain.WorkflowRun) bool {
		return slices.ContainsFunc(flow.Nodes, func(n domain.WorkflowNodeRun) bool {
			return n.RunID == run.ID || slices.Contains(n.ChildRunIDs, run.ID)
		})
	})
}

// reportGroupResult tells people, here and on the tracker, what a finished
// group concluded: a headline and its report.
func (s *Server) reportGroupResult(ctx context.Context, gr *domain.GroupRun, body string) {
	head, report, _ := strings.Cut(body, "\n\n")
	s.openAttention(ctx, &domain.Notification{
		WorkspaceID: gr.WorkspaceID, Type: noticeGroupDone, Title: "小组已完成：" + s.taskTitle(ctx, gr.TaskID),
		Body: strings.TrimSpace(strings.ReplaceAll(head, "**", "") + "\n" + gist(report)),
		Link: "/tasks/" + gr.TaskID, DedupeKey: "done:group:" + gr.ID,
	}, "")
	s.commentGroupResult(ctx, gr, body)
}

// gist is the part of an agent's reply that says how it went: its report,
// or the end of what it wrote, since the beginning says what it will do.
func gist(text string) string {
	const limit = 400
	paragraphs := strings.Split(reportOf(jsonBlock.ReplaceAllString(verdictLineWhole.ReplaceAllString(text, ""), "")), "\n\n")
	var out string
	for _, p := range slices.Backward(paragraphs) {
		next := strings.TrimSpace(p + "\n\n" + out)
		if out != "" && len([]rune(next)) > limit {
			break
		}
		out = next
	}
	return truncate(out, limit)
}
