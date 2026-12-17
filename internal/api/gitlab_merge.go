package api

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/store"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// linkPipeline records pipeline status on tasks referenced by the ref or
// commit message.
func (s *Server) linkPipeline(ctx context.Context, provider string, payload *integration.PipelineEvent, workspaceID string) int {
	if payload == nil {
		return 0
	}
	project := payload.Project
	if project == "" {
		return 0
	}
	tasks, err := s.store.AllTasks(ctx, store.TaskFilter{
		Workspace: workspaceID, Provider: provider, Instance: project,
	})
	if err != nil {
		return 0
	}
	text := payload.Ref + " " + payload.CommitMessage + " " + payload.CommitTitle
	linked := 0
	for _, task := range tasks {
		if !taskKeyInText(task, text) {
			continue
		}
		s.recordTaskEvent(ctx, task.ID, "task.pipeline", map[string]any{
			"status": payload.Status, "ref": payload.Ref,
			"sha": payload.SHA, "url": payload.URL,
		})
		linked++
	}
	return linked
}

// enqueuePipelineFollowUp creates one repair run per matching task when a
// pipeline fails and the automation uses the pipeline trigger.
func (s *Server) enqueuePipelineFollowUp(ctx context.Context, provider string, payload *integration.PipelineEvent, automation *domain.Automation) int {
	if automation == nil || automation.TriggerKind != "pipeline" || !automation.Enabled {
		return 0
	}
	if payload == nil || payload.Status != "failed" {
		return 0
	}
	project := payload.Project
	if project == "" {
		return 0
	}
	tasks, err := s.store.AllTasks(ctx, store.TaskFilter{
		Workspace: automation.WorkspaceID, Provider: provider, Instance: project,
	})
	if err != nil {
		return 0
	}
	text := payload.Ref + " " + payload.CommitMessage
	queued := 0
	for _, task := range tasks {
		if !taskKeyInText(task, text) {
			continue
		}
		events, _ := s.store.ListTaskEvents(ctx, task.ID)
		if !pipelineFollowUpAllowed(events, automation, task, payload.Ref) {
			continue
		}
		key := provider + ":pipeline:" + project + ":" + payload.ID + ":" + payload.SHA + ":" + automation.ID + ":" + task.ID
		claimed, err := s.store.ClaimIdempotency(ctx, key, task.ID)
		if err != nil || !claimed {
			continue
		}
		agentID := automation.AgentID
		if agentID == "" {
			agentID = "claude"
		}
		prompt, err := s.taskPrompt(ctx, task, "Pipeline failed. Investigate and fix it.\n\nPipeline: "+
			payload.URL+"\nRef: "+payload.Ref+"\nSHA: "+payload.SHA)
		if err != nil {
			_ = s.store.ReleaseIdempotency(ctx, key)
			continue
		}
		repo := strings.TrimSpace(automation.Repo)
		if repo == "" {
			repo = task.Instance
		}
		base := strings.TrimSpace(automation.Base)
		if base == "" {
			base = "main"
		}
		run, err := s.newTaskRun(ctx, task, agentID, "", repo, base, "", "", prompt, taskRunOptions{
			AutomationID:         automation.ID,
			Priority:             automation.Priority,
			ExpectedConnectionID: automation.ConnectionID,
			CheckConnection:      automation.ConnectionID != "",
		})
		if err != nil {
			_ = s.store.ReleaseIdempotency(ctx, key)
			continue
		}
		s.recordTaskEvent(ctx, task.ID, "task.pipeline_followup", map[string]any{
			"runId": run.ID, "pipeline": payload.URL, "automationId": automation.ID,
		})
		queued++
	}
	return queued
}

func pipelineOptionInt(options map[string]any, key string, fallback int) int {
	if options == nil {
		return fallback
	}
	switch value := options[key].(type) {
	case int:
		return value
	case float64:
		return int(value)
	case string:
		if parsed, err := strconv.Atoi(value); err == nil {
			return parsed
		}
	}
	return fallback
}

func pipelineOptionString(options map[string]any, key string) string {
	if options == nil {
		return ""
	}
	value, _ := options[key].(string)
	return value
}

func pipelineFollowUpAllowed(events []*domain.TaskEvent, automation *domain.Automation, task *domain.Task, ref string) bool {
	maxRetries := pipelineOptionInt(automation.Writeback, "pipelineMaxRetries", 3)
	if maxRetries < 1 {
		maxRetries = 1
	}
	count := 0
	var last time.Time
	for _, event := range events {
		if event.Type != "task.pipeline_followup" {
			continue
		}
		if owner, _ := event.Payload["automationId"].(string); owner != "" && owner != automation.ID {
			continue
		}
		count++
		if event.CreatedAt.After(last) {
			last = event.CreatedAt
		}
	}
	if count >= maxRetries {
		return false
	}
	cooldown := pipelineOptionInt(automation.Writeback, "pipelineCooldownSeconds", 0)
	if cooldown > 0 && !last.IsZero() && time.Since(last) < time.Duration(cooldown)*time.Second {
		return false
	}
	branches := pipelineOptionString(automation.Writeback, "pipelineBranches")
	if branches != "" {
		matched := false
		for _, pattern := range strings.Split(branches, ",") {
			pattern = strings.TrimSpace(pattern)
			if pattern == "" {
				continue
			}
			if pattern == ref {
				matched = true
				break
			}
			if ok, _ := filepath.Match(pattern, ref); ok {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	labels := pipelineOptionString(automation.Writeback, "pipelineLabels")
	if labels != "" {
		matched := false
		for _, label := range strings.Split(labels, ",") {
			label = strings.TrimSpace(label)
			for _, have := range task.Labels {
				if label != "" && strings.EqualFold(label, have) {
					matched = true
				}
			}
		}
		if !matched {
			return false
		}
	}
	return true
}
