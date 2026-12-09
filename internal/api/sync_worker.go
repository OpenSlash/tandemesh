package api

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// syncOwner identifies this control-plane process for shared leases.
func syncOwner() string {
	host, _ := os.Hostname()
	return fmt.Sprintf("%s:%d", host, os.Getpid())
}

// SyncLoop periodically pulls connected task sources as a webhook fallback.
func (s *Server) SyncLoop(ctx context.Context) {
	interval := max(s.cfg.SyncInterval, 30*time.Second)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.SyncConnections(ctx)
		}
	}
}

// SyncConnections refreshes tasks from every enabled connection.
func (s *Server) SyncConnections(ctx context.Context) int {
	owner := syncOwner()
	locked, err := s.store.AcquireSyncLock(ctx, "sync:connections", owner, 30*time.Minute)
	if err != nil || !locked {
		return 0
	}
	defer s.store.ReleaseSyncLock(ctx, "sync:connections", owner)
	_, _ = s.store.CleanupOAuthNonces(ctx)
	conns, err := s.store.ListAllConnections(ctx)
	if err != nil {
		return 0
	}
	synced := 0
	for _, conn := range conns {
		if !conn.Enabled || conn.Status == domain.ConnectionRevoked {
			continue
		}
		ad, ok := s.integrations.Get(conn.Provider)
		if !ok || ad.Reader == nil {
			continue
		}
		cred := s.providerCredential(ctx, conn.Provider, conn.ID)
		if cred.AccessToken == "" {
			continue
		}
		var own []*domain.ResourceBinding
		if all, err := s.store.ListAllBindings(ctx); err == nil {
			for _, binding := range all {
				if binding.ConnectionID == conn.ID {
					own = append(own, binding)
				}
			}
		}
		// A GitHub App token belongs to the app, not to a person.
		if !s.isPublicProfile() && conn.AuthMethod != "github_app" {
			// A local install has one person; connections made before accounts
			// were recorded on connect get theirs here, once per workspace.
			member := s.cfg.User
			if member == "" {
				member = "me"
			}
			for _, binding := range own {
				s.rememberMyAccount(ctx, ad, binding.WorkspaceID, member, cred)
			}
		}
		// Bindings decide what is synced and into which workspace; a
		// connection without bindings syncs nothing.
		for _, binding := range own {
			synced += s.syncBinding(ctx, conn, ad, cred, binding)
		}
	}
	if synced > 0 {
		s.log.Info("task sync", "items", synced, "connections", len(conns), "interval", s.cfg.SyncInterval)
	}
	return synced
}

func (s *Server) syncBinding(ctx context.Context, conn *domain.Connection, ad *integration.Integration, cred integration.Credential, binding *domain.ResourceBinding) int {
	cred = s.accountCredential(ctx, conn.Provider, binding.AccountID, cred)
	workspaceID := binding.WorkspaceID
	cursor, _ := s.store.GetBindingSyncCursor(ctx, conn.ID, binding.ID)
	syncLimit := 100
	if conn.Provider == "plane" || conn.Provider == "github" {
		syncLimit = 500
	}
	opts := integration.ListOptions{Instance: binding.ExternalID, Limit: syncLimit}
	// A binding that never finished a full pass (or predates one: cursors
	// written when only open issues synced) reads from the start once.
	if cursor.LastFullAt.IsZero() {
		cursor.Cursor = time.Time{}
	}
	if !cursor.Cursor.IsZero() {
		opts.Since = cursor.Cursor
	}
	items, err := ad.Reader.ListAssigned(ctx, cred, opts)
	if err != nil {
		cursor.LastError = err.Error()
		cursor.LastSyncedAt = time.Now().UTC()
		_ = s.store.SaveBindingSyncCursor(ctx, cursor)
		_ = s.store.SetBindingSyncState(ctx, binding.ID, cursor.LastSyncedAt, err.Error())
		s.log.Warn("binding sync", "connection", conn.ID, "binding", binding.ID, "err", err)
		return 0
	}
	stateMap := map[string]string{}
	conflict := "platform"
	if automations, err := s.store.ListAutomations(ctx, workspaceID); err == nil {
		fallback := false
		for _, automation := range automations {
			if automation.ConnectionID != conn.ID {
				continue
			}
			if automation.Instance == binding.ExternalID {
				stateMap = automation.StateMap
				conflict = conflictPolicy(automation)
				fallback = false
				break
			}
			if !fallback {
				stateMap = automation.StateMap
				conflict = conflictPolicy(automation)
				fallback = true
			}
		}
	}
	synced := 0
	latest := cursor.Cursor
	scope := strings.TrimRight(binding.ExternalID, "/")
	for _, item := range items {
		if !cursor.Cursor.IsZero() && !item.Updated.After(cursor.Cursor) {
			continue
		}
		// One resource belongs to one workspace: never sync an item the
		// binding does not cover, even if the platform returned it.
		if !domain.InstanceCovers(scope, item.Ref.Instance) {
			continue
		}
		snap := domain.Snapshot{
			Title: item.Title, Body: item.Body, Labels: item.Labels,
			Author: item.Author, Assignee: item.Assignee,
			Status: item.Status, StatusGroup: item.StatusGroup, StatusID: item.StatusID,
		}
		task, err := s.store.EnsureTaskIn(ctx, workspaceID, item.Ref, snap)
		if err != nil {
			continue
		}
		s.applyPlatformState(ctx, task, snap, stateMap, conflict)
		attachments := make([]*domain.TaskAttachment, 0, len(item.Attachments))
		for _, attachment := range item.Attachments {
			attachments = append(attachments, &domain.TaskAttachment{
				ID: "att_" + task.ID + "_" + attachment.ID, TaskID: task.ID, Provider: conn.Provider,
				ExternalID: attachment.ID, Name: attachment.Name, URL: attachment.URL,
				Mime: attachment.Mime, Size: attachment.Size, Author: attachment.Author,
				CreatedAt: attachment.CreatedAt, Source: "issue",
			})
		}
		_ = s.store.ReplaceTaskAttachments(ctx, task.ID, conn.Provider, "issue", attachments)
		_ = s.store.ReplaceTaskFields(ctx, task.ID, conn.Provider, item.Fields)
		s.syncPlatformComments(ctx, ad, cred, conn.Provider, task.ID, item.Ref)
		_ = s.store.TouchTaskComments(ctx, task.ID)
		s.applyAssignmentRules(ctx, task)
		if item.Updated.After(latest) {
			latest = item.Updated
		}
		synced++
	}
	cursor.Cursor = latest
	cursor.LastSyncedAt = time.Now().UTC()
	if cursor.LastFullAt.IsZero() {
		cursor.LastFullAt = cursor.LastSyncedAt
	}
	cursor.LastError = ""
	_ = s.store.SaveBindingSyncCursor(ctx, cursor)
	_ = s.store.SetBindingSyncState(ctx, binding.ID, cursor.LastSyncedAt, "")
	return synced
}

func (s *Server) syncPlatformComments(ctx context.Context, ad *integration.Integration, cred integration.Credential, provider, taskID string, ref domain.WorkRef) {
	reader, ok := integration.As[integration.CommentReader](ad.Reader)
	if !ok {
		return
	}
	comments, err := reader.ListComments(ctx, cred, ref)
	if err != nil {
		return
	}
	workspaceID := ""
	if task, err := s.store.GetTask(ctx, taskID); err == nil && task != nil {
		workspaceID = task.WorkspaceID
	}
	thread, _ := s.store.EnsureCommentThread(ctx, &domain.CommentThread{
		ID: "ct_" + taskID + "_" + provider, WorkspaceID: workspaceID, TaskID: taskID,
		Provider: provider, ExternalID: provider + ":" + ref.Instance + ":" + ref.Type + ":" + ref.ID,
		Source: provider,
	})
	threadID := ""
	if thread != nil {
		threadID = thread.ID
	}
	commentAttachments := make([]*domain.TaskAttachment, 0)
	for _, comment := range comments {
		if strings.Contains(comment.Body, integration.OutboundCommentMarker) {
			continue
		}
		if workspaceID != "" && comment.Author != "" {
			_, _ = s.store.EnsureExternalIdentity(ctx, workspaceID, provider, comment.Author, comment.Author, "")
		}
		_ = s.store.UpsertExternalComment(ctx, &domain.ExternalComment{
			ID:               "pc_" + taskID + "_" + comment.ID,
			TaskID:           taskID,
			Provider:         provider,
			ExternalID:       comment.ID,
			Author:           comment.Author,
			Body:             comment.Body,
			ThreadID:         threadID,
			AuthorExternalID: comment.Author,
			Direction:        "inbound",
			CreatedAt:        comment.CreatedAt,
		})
		for _, attachment := range comment.Attachments {
			commentAttachments = append(commentAttachments, &domain.TaskAttachment{
				ID: "att_" + taskID + "_" + attachment.ID, TaskID: taskID, Provider: provider,
				ExternalID: attachment.ID, Name: attachment.Name, URL: attachment.URL,
				Mime: attachment.Mime, Size: attachment.Size, Author: attachment.Author,
				Source: "comment",
			})
		}
	}
	_ = s.store.ReplaceTaskAttachments(ctx, taskID, provider, "comment", commentAttachments)
}

func parseCustomFields(raw string) map[string]string {
	out := map[string]string{}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		key, name, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		name = strings.TrimSpace(name)
		if key != "" && name != "" {
			out[key] = name
		}
	}
	return out
}
