package api

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/brand"
	"github.com/OpenSlash/tandemesh/internal/domain"
)

// commentGroupResult posts what a finished group concluded on its tracker
// issue, once per group run: the conclusion of an investigation, or the
// draft pull request and its report. People who only read the issue would
// otherwise not learn the group finished. It posts nothing when the
// binding is read-only or opted out, or when an automation already writes
// results back for the task.
func (s *Server) commentGroupResult(ctx context.Context, gr *domain.GroupRun, body string) {
	body = strings.TrimSpace(body)
	if body == "" || !flowOf(gr).Comments() {
		return
	}
	runID := gr.PlanRunID
	if first := s.firstGroupRun(ctx, gr); runID == "" && first != nil {
		runID = first.ID
	}
	task, err := s.store.GetTask(ctx, gr.TaskID)
	if err != nil || task == nil || task.Provider == "" || task.Provider == "local" {
		return
	}
	binding, _ := s.store.FindBinding(ctx, task.Provider, task.Instance)
	if binding == nil || binding.Direction == "read" || binding.Settings["groupComment"] == "false" {
		return
	}
	if b := s.taskAutomation(ctx, task.WorkspaceID, task.Provider, task.Instance); b != nil {
		return
	}
	if ad, ok := s.integrations.Get(task.Provider); !ok || ad.Work == nil {
		return
	}
	if link := s.publicTaskURL(task.ID); link != "" {
		body += "\n\n[View in " + brand.Name + "](" + link + ")"
	}
	item := &domain.Writeback{
		// One comment per group run, however often the group is stepped.
		ID:       "wb_group_" + gr.ID,
		RunID:    runID,
		Provider: task.Provider, ConnectionID: binding.ConnectionID, AccountID: binding.AccountID,
		Action: "comment",
		Work: domain.WorkRef{
			Provider: task.Provider, Instance: task.Instance, Type: task.WorkType, ID: task.WorkID, URL: task.URL,
		},
		Markdown: body + "\n\n" + runMarker(runID),
		NextAt:   time.Now().UTC(),
	}
	if err := s.store.EnqueueWriteback(ctx, item); err != nil {
		s.log.Warn("enqueue group comment", "groupRun", gr.ID, "err", err)
	}
}

// groupConclusion is the comment for a group that changed no code: the
// lead's own investigation, or the summary of the members' parts.
func (s *Server) groupConclusion(ctx context.Context, gr *domain.GroupRun, t *team) string {
	report := s.groupSummary(ctx, gr)
	if len(gr.Assignments) == 0 && gr.PlanRunID != "" {
		report = reportOf(jsonBlock.ReplaceAllString(trimOutput(s.finalAgentMessage(ctx, gr.PlanRunID)), ""))
	}
	if report == "" {
		return ""
	}
	head := "**" + brand.Name + " group result**"
	if gr.Kind == domain.GroupKindInvestigate {
		head = "**" + brand.Name + " group findings**"
	}
	if t != nil && t.lead != "" {
		head += " (" + t.name(t.lead) + ")"
	}
	return head + "\n\n" + report
}

// taskAutomation is the enabled event automation that writes results back
// for tasks from this source, if any.
func (s *Server) taskAutomation(ctx context.Context, workspaceID, provider, instance string) *domain.Automation {
	automations, err := s.store.ListAutomations(ctx, workspaceID)
	if err != nil {
		return nil
	}
	for _, candidate := range automations {
		if candidate.Schedule != "" || candidate.Provider != provider || !candidate.Enabled || pullRequestTrigger(candidate) {
			continue
		}
		if candidate.Instance == "" || domain.InstanceCovers(candidate.Instance, instance) {
			return candidate
		}
	}
	return nil
}

// publicTaskURL links to the task only when the plane has an address the
// tracker's readers can open.
func (s *Server) publicTaskURL(taskID string) string {
	base := s.cfg.WebURL()
	u, err := url.Parse(base)
	if err != nil || u.Host == "" {
		return ""
	}
	switch host := u.Hostname(); {
	case host == "localhost", strings.HasPrefix(host, "127."), host == "::1", host == "0.0.0.0":
		return ""
	}
	return strings.TrimRight(base, "/") + "/tasks/" + taskID
}
