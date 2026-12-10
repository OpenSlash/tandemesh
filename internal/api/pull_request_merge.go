package api

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// mergeCheckPrompt asks an agent whether a pull request is ready; its first
// line marks the run, so the latest check can be found again.
const mergeCheckPrompt = `Check whether this pull request is ready to merge. A person decides and merges.
Change, push, comment on and merge nothing.
Read the change against its description: is it correct and complete, and does
it do anything it does not say? Run the tests. The person already sees the
platform's checks, reviews and conflicts: leave those out of your verdict.
End with a line starting with ` + "`REPORT:`" + ` and, after it, what you found in a
few sentences, problems first. Then exactly one line:
VERDICT: READY
or
VERDICT: NOT READY`

// mergeCheck is an agent's latest answer to mergeCheckPrompt.
type mergeCheck struct {
	RunID   string           `json:"runId"`
	AgentID string           `json:"agentId"`
	Status  domain.RunStatus `json:"status"`
	// Ready is nil until the agent has given a verdict.
	Ready  *bool  `json:"ready"`
	Report string `json:"report,omitempty"`
	// Stale means the pull request has changed since.
	Stale bool `json:"stale"`
}

type mergeView struct {
	integration.MergeStatus
	// Automations that the merge starts, such as a deployment.
	Automations []string    `json:"automations"`
	Check       *mergeCheck `json:"check"`
}

// mergeTarget is a pull request's task with what it takes to act on it.
type mergeTarget struct {
	task    *domain.Task
	binding *domain.ResourceBinding
	merger  integration.PullRequestMerger
	cred    integration.Credential
	number  int
}

// mergeTask loads the pull request a request is about. write is for
// changing it, which takes a person and a binding that may be written to.
func (s *Server) mergeTask(w http.ResponseWriter, r *http.Request, write bool) (mergeTarget, bool) {
	var m mergeTarget
	// An agent could otherwise merge through the plane's tools.
	if _, assistant := assistantClaims(r.Context()); write && (assistant || r.Header.Get("X-Tandemesh-Via") != "") {
		writeErr(w, http.StatusForbidden, "E_FORBIDDEN", "merging takes a person")
		return m, false
	}
	var err error
	if m.task, err = s.store.GetTask(r.Context(), chi.URLParam(r, "id")); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return m, false
	}
	if !s.requireTask(w, r, m.task) {
		return m, false
	}
	if m.number, err = strconv.Atoi(m.task.WorkID); err != nil || m.task.WorkType != domain.WorkPullRequest {
		writeErr(w, http.StatusBadRequest, "E_PULL_REQUEST", "the task is not a pull request")
		return m, false
	}
	ad, ok := s.integrations.Get(m.task.Provider)
	if ok {
		m.merger, ok = integration.As[integration.PullRequestMerger](ad.Work)
	}
	if !ok {
		writeErr(w, http.StatusBadRequest, "E_UNSUPPORTED", "merging is not supported on "+m.task.Provider)
		return m, false
	}
	m.binding, _ = s.store.FindBinding(r.Context(), m.task.Provider, m.task.Instance)
	if m.binding == nil {
		writeErr(w, http.StatusConflict, "E_BINDING", m.task.Instance+" is not bound to a workspace")
		return m, false
	}
	if write && m.binding.Direction == "read" {
		writeErr(w, http.StatusConflict, "E_READ_ONLY", "binding is read-only")
		return m, false
	}
	// On their own account, when they connected one, the platform shows
	// who merged.
	m.cred = s.providerCredential(r.Context(), m.task.Provider, m.binding.ConnectionID)
	m.cred = s.accountCredential(r.Context(), m.task.Provider, m.binding.AccountID, m.cred)
	if personal, ok := s.memberCredential(r.Context(), m.task); ok {
		m.cred = personal
	}
	return m, true
}

// getMergeStatus says whether a pull request can be merged, and what
// merging it sets off.
func (s *Server) getMergeStatus(w http.ResponseWriter, r *http.Request) {
	m, ok := s.mergeTask(w, r, false)
	if !ok {
		return
	}
	status, err := m.merger.MergeStatus(r.Context(), m.cred, m.task.Instance, m.number)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "E_PROVIDER", err.Error())
		return
	}
	view := mergeView{MergeStatus: status, Automations: []string{}, Check: s.lastMergeCheck(r.Context(), m.task, status.HeadSHA)}
	if view.State == "draft" || view.State == "open" {
		for _, a := range s.pullRequestAutomations(r.Context(), m.binding.WorkspaceID, m.task.Provider, m.binding.ConnectionID, m.task.Instance) {
			if a.Enabled && a.AgentID != "" && pullRequestMatches(a.TriggerValue, integration.PullRequest{Title: m.task.Title, Labels: m.task.Labels}) {
				view.Automations = append(view.Automations, a.Name)
			}
		}
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) lastMergeCheck(ctx context.Context, task *domain.Task, head string) *mergeCheck {
	runs, err := s.store.ListRunsByTask(ctx, task.ID)
	if err != nil {
		return nil
	}
	marker, _, _ := strings.Cut(mergeCheckPrompt, "\n")
	for _, run := range slices.Backward(runs) {
		if !strings.Contains(run.Prompt, marker) {
			continue
		}
		check := &mergeCheck{RunID: run.ID, AgentID: run.AgentID, Status: run.Status, Stale: run.Work.Revision != head}
		if run.Status == domain.RunSucceeded {
			text := s.finalAgentMessage(ctx, run.ID)
			if verdict := verdictLine.FindAllStringSubmatch(text, -1); len(verdict) > 0 {
				ready := strings.EqualFold(verdict[len(verdict)-1][1], "READY")
				check.Ready = &ready
			}
			check.Report = strings.TrimSpace(verdictLineWhole.ReplaceAllString(reportOf(text), ""))
		}
		return check
	}
	return nil
}

// markPullRequestReady takes a pull request out of draft.
func (s *Server) markPullRequestReady(w http.ResponseWriter, r *http.Request) {
	m, ok := s.mergeTask(w, r, true)
	if !ok {
		return
	}
	if err := m.merger.MarkReady(r.Context(), m.cred, m.task.Instance, m.number); err != nil {
		writeErr(w, http.StatusBadGateway, "E_PROVIDER", err.Error())
		return
	}
	s.pullRequestChanged(r, m.task, "pull_request.ready", nil)
	w.WriteHeader(http.StatusNoContent)
}

// mergePullRequest merges the commit a person looked at.
func (s *Server) mergePullRequest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		HeadSHA string `json:"headSha"`
		Method  string `json:"method"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if req.HeadSHA == "" {
		writeErr(w, http.StatusBadRequest, "E_FIELDS", "headSha is required")
		return
	}
	m, ok := s.mergeTask(w, r, true)
	if !ok {
		return
	}
	status, err := m.merger.MergeStatus(r.Context(), m.cred, m.task.Instance, m.number)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "E_PROVIDER", err.Error())
		return
	}
	if req.Method == "" && len(status.Methods) > 0 {
		req.Method = status.Methods[0]
	}
	switch {
	case status.State != "open":
		writeErr(w, http.StatusConflict, "E_STATE", "the pull request is "+status.State)
	case status.HeadSHA != req.HeadSHA:
		writeErr(w, http.StatusConflict, "E_CHANGED", "the pull request changed since you looked at it")
	case status.Merge == integration.MergeConflict:
		writeErr(w, http.StatusConflict, "E_CONFLICT", "the pull request conflicts with "+status.Base)
	case !slices.Contains(status.Methods, req.Method):
		writeErr(w, http.StatusBadRequest, "E_METHOD", "the repository does not allow this way of merging")
	default:
		// The platform has the last word on required checks and reviews.
		if err := m.merger.Merge(r.Context(), m.cred, m.task.Instance, m.number, req.HeadSHA, req.Method); err != nil {
			writeErr(w, http.StatusConflict, "E_MERGE", err.Error())
			return
		}
		s.pullRequestChanged(r, m.task, "pull_request.merge", map[string]any{"head": req.HeadSHA, "method": req.Method})
		w.WriteHeader(http.StatusNoContent)
	}
}

// pullRequestChanged records a person's action and reads the result back
// now rather than at the next poll, which also starts what waits for it.
func (s *Server) pullRequestChanged(r *http.Request, task *domain.Task, action string, meta map[string]any) {
	_ = s.store.Audit(r.Context(), userOf(r), action, task.ID, r.RemoteAddr, meta)
	ctx := context.WithoutCancel(r.Context())
	go s.SyncPullRequestEvents(ctx)
}

// checkPullRequest has an agent look at whether a pull request is ready.
func (s *Server) checkPullRequest(w http.ResponseWriter, r *http.Request) {
	m, ok := s.mergeTask(w, r, false)
	if !ok {
		return
	}
	var req struct {
		AgentID string `json:"agentId"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	agentID := req.AgentID
	if agentID == "" {
		agentID = s.mergeChecker(r.Context(), m.task)
	}
	if agent, _ := s.store.GetAgent(r.Context(), agentID); agent == nil || !s.agentInWorkspace(agent, m.task.WorkspaceID) {
		writeErr(w, http.StatusBadRequest, "E_AGENT", "assign an agent or a group to the pull request first")
		return
	}
	if m.task.ActiveRuns > 0 {
		writeErr(w, http.StatusConflict, "E_ACTIVE", "task is already running")
		return
	}
	prompt, err := s.taskPrompt(r.Context(), m.task, mergeCheckPrompt)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	run, err := s.createTaskRun(r.Context(), m.task, agentID, domain.RoleReviewer, "", "", prompt)
	if err != nil {
		writeErr(w, http.StatusConflict, "E_RUN", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, run)
}

// mergeChecker is the assigned agent, or the assigned group's reviewer.
func (s *Server) mergeChecker(ctx context.Context, task *domain.Task) string {
	if task.AssigneeGroupID == "" {
		return task.AssigneeAgentID
	}
	t, err := s.loadTeam(ctx, task.AssigneeGroupID)
	if err != nil {
		return ""
	}
	if t.reviewer != "" {
		return t.reviewer
	}
	return t.lead
}
