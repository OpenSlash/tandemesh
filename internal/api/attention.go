package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/agent"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/store"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// listAttention returns the open items that wait on a person, oldest first.
// mine=1 keeps items owned by the caller or by no one.
func (s *Server) listAttention(w http.ResponseWriter, r *http.Request) {
	workspaceID := r.URL.Query().Get("workspace")
	if workspaceID == "" {
		workspaceID = "all"
	}
	scope, ok := s.scopeOf(w, r, workspaceID)
	if !ok {
		return
	}
	items, err := s.store.ListAttention(r.Context(), scope)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	names := guestNames{store: s.store}
	for _, item := range items {
		if guest := domain.GuestIDOf(item.Owner); guest != "" {
			item.Owner, item.GuestName = "", names.of(r.Context(), item.WorkspaceID, guest)
		}
	}
	if r.URL.Query().Get("mine") == "1" {
		user := s.actingUser(r)
		mine := items[:0]
		for _, item := range items {
			if item.Owner == "" || item.Owner == user {
				mine = append(mine, item)
			}
		}
		items = mine
	}
	if items == nil {
		items = []*domain.AttentionItem{}
	}
	if r.URL.Query().Get("direct") == "1" {
		snapshot, err := s.workSnapshot(r.Context(), scope, items)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, snapshot)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// ownerOf is who a run answers to: the person who started it, else the
// creator of the automation that did. Empty means anyone in the workspace.
func (s *Server) ownerOf(ctx context.Context, run *domain.Run) string {
	if run == nil || domain.GuestIDOf(run.CreatedBy) != "" {
		return "" // a guest answers for nothing here: it is up to the workspace
	}
	if run.CreatedBy != "" || run.AutomationID == "" {
		return run.CreatedBy
	}
	automation, err := s.store.GetAutomation(ctx, run.AutomationID)
	if err != nil || automation == nil {
		return ""
	}
	return automation.CreatedBy
}

// openAttention records an attention notification and, the first time a
// person needs telling, posts text to every connected chat channel. A
// repeat folds into the unread notification and posts nothing, which also
// holds across plane restarts because the key is stored.
func (s *Server) openAttention(ctx context.Context, n *domain.Notification, chatText string) {
	if n.WorkspaceID == "" {
		return
	}
	n.ID = "ntf_" + ulid.Make().String()
	fresh, err := s.store.OpenNotification(ctx, n)
	if err != nil {
		s.log.Warn("open attention notification", "key", n.DedupeKey, "err", err)
		return
	}
	if fresh && chatText != "" {
		s.sendChat(ctx, chatText, n.DedupeKey)
	}
}

// sendChat posts text to the default channel of every chat integration and
// reports whether any accepted it.
func (s *Server) sendChat(ctx context.Context, text, logKey string) bool {
	sent := false
	for _, n := range s.notifiers(ctx, integration.CapSend) {
		_, err := n.ad.Chat.Send(ctx, n.cred, integration.ChatMessage{Text: text})
		if errors.Is(err, integration.ErrNotConfigured) {
			continue
		}
		if err != nil {
			s.log.Warn("chat notification", "provider", n.id(), "key", logKey, "err", err)
			continue
		}
		sent = true
	}
	return sent
}

// notifyQuestion tells the run's owner that an agent asked something.
func (s *Server) notifyQuestion(ctx context.Context, run *domain.Run, q *domain.AgentQuestion) {
	if run == nil || q == nil {
		return
	}
	link := "/sessions?scope=all&session=" + q.SessionID
	s.openAttention(ctx, &domain.Notification{
		WorkspaceID: run.WorkspaceID, Type: "question.asked", UserID: s.ownerOf(ctx, run),
		Title: truncate(q.Question, 80), Body: q.Question, Link: link,
		DedupeKey: "question:" + q.ID,
	}, fmt.Sprintf("An agent is waiting for an answer:\n> %s\nAnswer: %s", truncate(q.Question, 300), s.cfg.ExternalURL()+link))
}

// notifyRunFailed records a failure. Failures of one automation fold into
// a single item that counts them; manual runs get one item each.
func (s *Server) notifyRunFailed(ctx context.Context, run *domain.Run, message string) {
	if s.inGroupRun(ctx, run) {
		// The group stops on it and raises one item on the task instead.
		return
	}
	key := "failed:run:" + run.ID
	title := run.Snapshot.Title
	chat := fmt.Sprintf("Run failed: %s\n%s", run.Snapshot.Title, truncate(message, 300))
	if run.AutomationID != "" {
		key = "failed:automation:" + run.AutomationID
		if n, err := s.store.FailStreak(ctx, run.AutomationID); err == nil && n > 1 {
			// A count reads the same in every language.
			title = fmt.Sprintf("%s ×%d", run.Snapshot.Title, n)
		}
	}
	link := "/runs/" + run.ID
	s.openAttention(ctx, &domain.Notification{
		WorkspaceID: run.WorkspaceID, Type: "run.failed", UserID: s.ownerOf(ctx, run),
		Title: title, Body: message, Link: link, DedupeKey: key,
	}, chat+"\n"+s.cfg.ExternalURL()+link)
}

// notifyGroupFailed tells the workspace a group stopped without finishing,
// such as a review that still asks for changes after its last round.
func (s *Server) notifyGroupFailed(ctx context.Context, gr *domain.GroupRun) {
	title := s.taskTitle(ctx, gr.TaskID)
	link := "/tasks/" + gr.TaskID
	s.openAttention(ctx, &domain.Notification{
		WorkspaceID: gr.WorkspaceID, Type: "group.failed",
		Title: title, Body: gr.Error, Link: link,
		DedupeKey: groupFailedKey(gr.TaskID),
	}, fmt.Sprintf("A group stopped without finishing: %s\n%s\n%s", title, truncate(gr.Error, 300), s.cfg.ExternalURL()+link))
}

// notifyGroupUnpublished tells the workspace a group finished but its work
// is still on the machine.
func (s *Server) notifyGroupUnpublished(ctx context.Context, gr *domain.GroupRun) {
	link := "/tasks/" + gr.TaskID
	title := s.taskTitle(ctx, gr.TaskID)
	s.openAttention(ctx, &domain.Notification{
		WorkspaceID: gr.WorkspaceID, Type: noticeGroupUnpublished,
		Title: title, Body: gr.PublishError, Link: link,
		DedupeKey: groupFailedKey(gr.TaskID),
	}, fmt.Sprintf("A group finished, but its work was not published: %s\n%s\n%s", title, truncate(gr.PublishError, 300), s.cfg.ExternalURL()+link))
}

func (s *Server) taskTitle(ctx context.Context, taskID string) string {
	if task, err := s.store.GetTask(ctx, taskID); err == nil && task != nil && task.Title != "" {
		return task.Title
	}
	return taskID
}

func groupFailedKey(taskID string) string { return "failed:group:" + taskID }

// noticeGroupUnpublished is a group that finished but could not push its
// work; Needs you lists it with the groups that failed.
const noticeGroupUnpublished = "group.unpublished"

// inGroupRun reports whether run is a member's run in a group working on
// its task.
func (s *Server) inGroupRun(ctx context.Context, run *domain.Run) bool {
	if run.TaskID == "" {
		return false
	}
	groups, err := s.store.ListGroupRuns(ctx, run.TaskID, domain.GroupRunRunning)
	return err == nil && len(groups) > 0
}

// AnnounceRequeued tells people about runs that lost their machine: a run
// out of attempts failed, and one with no session to continue starts over.
// A run that will resume where it stopped needs no one.
func (s *Server) AnnounceRequeued(ctx context.Context, runs []store.Requeued) {
	for _, q := range runs {
		switch {
		case q.Failed:
			why := "Its machine went away on every attempt (E_ATTEMPTS)."
			if q.Run.ErrorCode == agent.CodeIsolation || q.Run.ErrorCode == domain.CodeGuest {
				why = q.Run.ErrorMessage
				s.recordSessionFailure(ctx, q.Run.ID, q.Run.ErrorCode, why)
				s.finishDispatch(ctx, q.Run, domain.RunFailed, why)
			}
			s.notifyRunFailed(ctx, q.Run, why)
			s.settleRunMessages(ctx, q.Run)
		case !q.Resumable:
			link := "/runs/" + q.Run.ID
			s.openAttention(ctx, &domain.Notification{
				WorkspaceID: q.Run.WorkspaceID, Type: "run.interrupted", UserID: s.ownerOf(ctx, q.Run),
				Title: q.Run.Snapshot.Title, Body: "Its machine went away with no session to continue; it starts over on the next free machine.",
				Link: link, DedupeKey: interruptedKey(q.Run.ID),
			}, fmt.Sprintf("Run interrupted: %s\nIts machine went away with no session to continue; it starts over on the next free machine.\n%s",
				q.Run.Snapshot.Title, s.cfg.ExternalURL()+link))
		}
	}
}

func interruptedKey(runID string) string { return "interrupted:run:" + runID }

// runStarted closes the run's interrupted item: it is going again.
func (s *Server) runStarted(ctx context.Context, runID string) {
	if err := s.store.CloseNotification(ctx, interruptedKey(runID)); err != nil {
		s.log.Warn("close interrupted notification", "run", runID, "err", err)
	}
}

// runFinished tells people about a failure, or closes the automation's
// folded failure item on success.
func (s *Server) runFinished(ctx context.Context, run *domain.Run, status domain.RunStatus, message string) {
	s.settleRunMessages(ctx, run)
	if status == domain.RunFailed {
		s.notifyRunFailed(ctx, run, message)
	} else {
		s.noticeRunDone(ctx, run)
		s.runSucceeded(ctx, run)
		s.pushSentBack(ctx, run)
	}
}

// runSucceeded closes the folded failure item of the run's automation.
func (s *Server) runSucceeded(ctx context.Context, run *domain.Run) {
	if run.AutomationID == "" {
		return
	}
	if err := s.store.CloseNotification(ctx, "failed:automation:"+run.AutomationID); err != nil {
		s.log.Warn("close automation failure", "automation", run.AutomationID, "err", err)
	}
}

func truncate(text string, max int) string {
	text = strings.TrimSpace(text)
	if r := []rune(text); len(r) > max {
		return string(r[:max]) + "…"
	}
	return text
}
