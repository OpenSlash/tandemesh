package api

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/store"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// syncOwner identifies this control-plane process for shared leases.
func syncOwner() string {
	host, _ := os.Hostname()
	return fmt.Sprintf("%s:%d", host, os.Getpid())
}

// While a connection's webhooks keep arriving, polling only catches what
// they missed (the computer asleep, a delivery Plane never retried), so it
// slows down; it speeds up again once deliveries stop.
const (
	webhookLiveFor  = time.Hour
	webhookFallback = 30 * time.Minute
)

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
			// A wake that found a sync already running is picked up here.
			s.syncConnections(ctx, func(ctx context.Context, conn *domain.Connection, now time.Time) bool {
				return s.takeSyncWanted(ctx, conn, now) || s.syncDue(ctx, conn, now)
			})
		case <-s.syncNow:
			s.syncConnections(ctx, s.takeSyncWanted)
		}
	}
}

// syncSoon records a delivery that only says something changed and wakes the
// sync loop for its connection. Deliveries arriving while a sync runs fold
// into the next one.
func (s *Server) syncSoon(ctx context.Context, provider, connectionID, target, delivery string, body []byte) {
	id := s.recordDelivery(ctx, provider, target, delivery, integration.KindSync, body)
	_ = s.store.UpdateWebhookDelivery(ctx, id, "accepted", "SYNC", "")
	s.syncWanted.Store(connectionID, true)
	select {
	case s.syncNow <- struct{}{}:
	default:
	}
}

func (s *Server) takeSyncWanted(_ context.Context, conn *domain.Connection, _ time.Time) bool {
	_, ok := s.syncWanted.LoadAndDelete(conn.ID)
	return ok
}

// syncInterval is how often a connection is polled: the configured interval,
// or the slower fallback while its webhooks are arriving.
func (s *Server) syncInterval(ctx context.Context, conn *domain.Connection, now time.Time) (time.Duration, bool) {
	interval := max(s.cfg.SyncInterval, 30*time.Second)
	delivery, err := s.store.LatestWebhookDelivery(ctx, conn.Provider, conn.ID)
	if err != nil || delivery == nil || now.Sub(delivery.CreatedAt) > webhookLiveFor {
		return interval, false
	}
	return max(interval, webhookFallback), true
}

func (s *Server) syncDue(ctx context.Context, conn *domain.Connection, now time.Time) bool {
	last, ok := s.syncedAt.Load(conn.ID)
	if !ok {
		return true
	}
	interval, _ := s.syncInterval(ctx, conn, now)
	// Ticks land a little after the interval; allow for that.
	return now.Sub(last.(time.Time)) >= interval-interval/10
}

// SyncConnections refreshes tasks from every enabled connection.
func (s *Server) SyncConnections(ctx context.Context) int {
	return s.syncConnections(ctx, nil)
}

// syncConnections refreshes the enabled connections want picks, or all.
func (s *Server) syncConnections(ctx context.Context, want func(context.Context, *domain.Connection, time.Time) bool) int {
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
		now := time.Now()
		if want != nil && !want(ctx, conn, now) {
			continue
		}
		s.syncedAt.Store(conn.ID, now)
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
	cursor, err := s.store.GetBindingSyncCursor(ctx, conn.ID, binding.ID)
	if err != nil {
		s.log.Warn("read binding sync cursor", "binding", binding.ID, "err", err)
		return 0
	}
	syncLimit := ad.Manifest.SyncLimit
	if syncLimit <= 0 {
		syncLimit = 100
	}
	opts := integration.ListOptions{Instance: binding.ExternalID, Limit: syncLimit}
	// A binding that never finished a full pass (or predates one: cursors
	// written when only open issues synced) reads from the start once.
	baseline := cursor.LastFullAt.IsZero()
	if baseline {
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
	var commentAutomations []*domain.Automation
	if automations, err := s.store.ListAutomations(ctx, workspaceID); err == nil {
		fallback := false
		for _, automation := range automations {
			if automation.ConnectionID != conn.ID {
				continue
			}
			if binding.Enabled && automation.Enabled &&
				automation.Schedule == "" && automation.TriggerKind == domain.TriggerComment &&
				(automation.Instance == "" || domain.InstanceCovers(automation.Instance, binding.ExternalID) ||
					domain.InstanceCovers(binding.ExternalID, automation.Instance)) {
				commentAutomations = append(commentAutomations, automation)
			}
		}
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
	if len(commentAutomations) > 0 && cursor.CommentAutomationSince.IsZero() {
		// An upgraded binding may have historical comments it never imported.
		cursor.CommentAutomationSince = time.Now().UTC()
		if err := s.store.SaveBindingSyncCursor(ctx, cursor); err != nil {
			s.log.Warn("initialize comment automation cutoff", "binding", binding.ID, "err", err)
			return 0
		}
	}
	synced := 0
	latest := cursor.Cursor
	dispatchFailed := false
	var pendingKindKeys []string
	scope := strings.TrimRight(binding.ExternalID, "/")
	for _, item := range items {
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
		if !cursor.Cursor.IsZero() && !item.Updated.After(cursor.Cursor) {
			// Plane comments can change independently of the parent work item.
			if len(commentAutomations) == 0 {
				continue
			}
			task, err := s.store.GetTask(ctx, store.TaskID(item.Ref))
			if err != nil {
				s.log.Warn("read task for comment sync", "work", item.Ref.ID, "err", err)
				continue
			}
			if task != nil {
				if err := s.syncBindingComments(ctx, ad, cred, task, item.Ref, snap, cursor.CommentAutomationSince, commentAutomations); err != nil {
					cursor.LastError = err.Error()
					cursor.LastSyncedAt = time.Now().UTC()
					_ = s.store.SaveBindingSyncCursor(ctx, cursor)
					_ = s.store.SetBindingSyncState(ctx, binding.ID, cursor.LastSyncedAt, cursor.LastError)
					s.log.Warn("sync binding comments", "binding", binding.ID, "task", task.ID, "err", err)
					dispatchFailed = true
					break
				}
				continue
			}
		}
		existing, _ := s.store.GetTask(ctx, store.TaskID(item.Ref))
		var oldFields []*domain.TaskField
		if existing != nil {
			oldFields, _ = s.store.ListTaskFields(ctx, existing.ID)
		}
		changed := existing == nil || workItemChanged(existing, oldFields, conn.Provider, s.fieldSchemaKeys(conn.Provider), snap, item.Fields)
		if changed && existing != nil && s.ownStateChange(ctx, existing, oldFields, conn.Provider, snap, item.Fields) {
			// The state Tandemesh wrote back is not someone's update: as one, it
			// would start the automations that watch for updates.
			changed = false
		}
		markerKey := ""
		if !baseline && existing == nil {
			markerKey = "poll-issue-kind:" + store.TaskID(item.Ref)
		}
		task, created, err := s.store.EnsureTaskInWithMarker(ctx, workspaceID, item.Ref, snap, markerKey)
		if err != nil {
			cursor.LastError = err.Error()
			cursor.LastSyncedAt = time.Now().UTC()
			_ = s.store.SaveBindingSyncCursor(ctx, cursor)
			_ = s.store.SetBindingSyncState(ctx, binding.ID, cursor.LastSyncedAt, cursor.LastError)
			s.log.Warn("ensure synced task", "binding", binding.ID, "err", err)
			dispatchFailed = true
			break
		}
		if markerKey != "" && created {
			pendingKindKeys = append(pendingKindKeys, markerKey)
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
		// Replace the provider's standard keys while keeping custom fields.
		_ = s.syncTaskFields(ctx, task.ID, conn.Provider, item.Fields)
		if err := s.syncBindingComments(ctx, ad, cred, task, item.Ref, snap, cursor.CommentAutomationSince, commentAutomations); err != nil {
			cursor.LastError = err.Error()
			cursor.LastSyncedAt = time.Now().UTC()
			_ = s.store.SaveBindingSyncCursor(ctx, cursor)
			_ = s.store.SetBindingSyncState(ctx, binding.ID, cursor.LastSyncedAt, cursor.LastError)
			s.log.Warn("sync binding comments", "binding", binding.ID, "task", task.ID, "err", err)
			dispatchFailed = true
			break
		}
		auto := s.applyAssignmentRules(ctx, task)
		if auto == nil && !baseline {
			kindKey, err := s.dispatchPolledIssueAutomations(ctx, conn, workspaceID, task, item, created, changed)
			if err != nil {
				// Leave the cursor before this item so the failed trigger is
				// retried; tasks already synced are idempotent to re-observe.
				cursor.LastError = err.Error()
				cursor.LastSyncedAt = time.Now().UTC()
				_ = s.store.SaveBindingSyncCursor(ctx, cursor)
				_ = s.store.SetBindingSyncState(ctx, binding.ID, cursor.LastSyncedAt, cursor.LastError)
				s.log.Warn("polled issue automation", "binding", binding.ID, "task", task.ID, "err", err)
				dispatchFailed = true
				break
			}
			if kindKey != "" {
				pendingKindKeys = append(pendingKindKeys, kindKey)
			}
		}
		if item.Updated.After(latest) {
			latest = item.Updated
		}
		synced++
	}
	if dispatchFailed {
		return synced
	}
	cursor.Cursor = latest
	cursor.LastSyncedAt = time.Now().UTC()
	if cursor.LastFullAt.IsZero() {
		cursor.LastFullAt = cursor.LastSyncedAt
	}
	cursor.LastError = ""
	_ = s.store.SaveBindingSyncCursor(ctx, cursor)
	_ = s.store.SetBindingSyncState(ctx, binding.ID, cursor.LastSyncedAt, "")
	// Event-kind markers are only released after the batch cursor commits; if
	// a later item failed, earlier created items keep their original kind.
	for _, key := range pendingKindKeys {
		if err := s.store.ReleaseIdempotency(ctx, key); err != nil {
			s.log.Warn("release polled issue kind", "key", key, "err", err)
		}
	}
	return synced
}

// dispatchPolledIssueAutomations runs issue automations for an item that sync
// observed change. The first pass only establishes a baseline; webhook and
// later poll deliveries dedupe on the task revision. changed says whether the
// item's content changed: a new revision alone (a comment, including the one
// Tandemesh writes back when a run ends) is no update, or every run would
// start the next.
func (s *Server) dispatchPolledIssueAutomations(ctx context.Context, conn *domain.Connection, workspaceID string, task *domain.Task, item integration.WorkItem, created, changed bool) (string, error) {
	// A retry sees the task already projected, so remember that this revision
	// was first observed as created until its automations have started.
	kindKey := "poll-issue-kind:" + task.ID
	createdKind := created
	originalRevision := item.Ref.Revision
	if createdKind {
		if _, err := s.store.ClaimIdempotency(ctx, kindKey, task.ID); err != nil {
			return "", err
		}
	} else if claimed, err := s.store.IdempotencyClaimed(ctx, kindKey); err == nil && claimed {
		createdKind = true
		if rev, err := s.store.IdempotencyRunID(ctx, kindKey); err == nil && rev != "" {
			originalRevision = rev
		}
	}
	automations, err := s.store.ListConnectionAutomations(ctx, conn.ID)
	if err != nil {
		return "", err
	}
	type polledEvent struct{ kind, revision string }
	var events []polledEvent
	if createdKind {
		// The creation is acknowledged under its original revision. If the
		// issue was edited before this retry, also dispatch the current update.
		events = append(events, polledEvent{kind: "created", revision: originalRevision})
		if item.Ref.Revision != "" && item.Ref.Revision != originalRevision {
			events = append(events, polledEvent{kind: "updated", revision: item.Ref.Revision})
		}
	} else if changed {
		events = append(events, polledEvent{kind: "updated", revision: item.Ref.Revision})
	}
	for _, event := range events {
		eventWork := item.Ref
		if event.revision != "" {
			eventWork.Revision = event.revision
		}
		in := inboundEvent{
			ev: integration.Event{
				Kind: event.kind, Actor: item.Author, Assignee: item.Assignee, Labels: item.Labels,
				Text: item.Body, Fields: item.Fields,
			},
			work: eventWork,
			snap: domain.Snapshot{
				Title: item.Title, Body: item.Body, Labels: item.Labels,
				Author: item.Author, Assignee: item.Assignee,
				Status: item.Status, StatusGroup: item.StatusGroup, StatusID: item.StatusID,
			},
			delivery: "poll-issue:" + task.ID + ":" + event.kind, polled: true,
		}
		for _, a := range automations {
			if !a.Enabled || a.Schedule != "" || a.WorkspaceID != workspaceID {
				continue
			}
			if a.Instance != "" && !domain.InstanceCovers(a.Instance, item.Ref.Instance) {
				continue
			}
			if a.TriggerKind == domain.TriggerComment || pullRequestTrigger(a) || a.TriggerKind == "pipeline" {
				continue
			}
			status, reason, _, err := s.startAutomationRun(ctx, a, in, task, "")
			if err != nil {
				s.log.Warn("polled issue automation", "automation", a.ID, "task", task.ID, "err", err)
				return "", fmt.Errorf("automation %s: %w", a.ID, err)
			}
			if status == "dropped" && pollRetries(reason) {
				return "", fmt.Errorf("automation %s: %s", a.ID, reason)
			}
		}
	}
	if createdKind {
		return kindKey, nil
	}
	return "", nil
}

func (s *Server) syncBindingComments(ctx context.Context, ad *integration.Integration, cred integration.Credential, task *domain.Task, ref domain.WorkRef, snap domain.Snapshot, since time.Time, automations []*domain.Automation) error {
	var dispatch func(integration.Comment) error
	if !since.IsZero() && len(automations) > 0 {
		dispatch = func(comment integration.Comment) error {
			// Older comments and edits to imported comments are already part of the work item's history.
			if comment.ID == "" || !comment.CreatedAt.After(since) {
				return nil
			}
			seen, err := s.store.ExternalCommentExists(ctx, "pc_"+task.ID+"_"+comment.ID)
			if err != nil || seen {
				return err
			}
			in := inboundEvent{
				ev:   integration.Event{Kind: "comment", CommentID: comment.ID, Actor: comment.Author, Text: comment.Body},
				work: ref, snap: snap, delivery: "poll-comment:" + ref.Provider + ":" + task.ID + ":" + comment.ID, polledComment: true, polled: true,
			}
			for _, automation := range automations {
				if task.WorkspaceID != automation.WorkspaceID || comment.CreatedAt.Before(automation.CreatedAt) {
					continue
				}
				status, reason, _, err := s.startAutomationRun(ctx, automation, in, task, "")
				if err != nil {
					return fmt.Errorf("start comment automation %s: %w", automation.ID, err)
				}
				if status == "dropped" && pollRetries(reason) {
					return fmt.Errorf("start comment automation %s: %s", automation.ID, reason)
				}
			}
			return nil
		}
	}
	if err := s.syncPlatformComments(ctx, ad, cred, task.Provider, task.ID, ref, dispatch); err != nil {
		return err
	}
	if err := s.store.TouchTaskComments(ctx, task.ID); err != nil {
		s.log.Warn("touch synced task comments", "task", task.ID, "err", err)
	}
	return nil
}

func (s *Server) syncPlatformComments(ctx context.Context, ad *integration.Integration, cred integration.Credential, provider, taskID string, ref domain.WorkRef, dispatch func(integration.Comment) error) error {
	reader, ok := integration.As[integration.CommentReader](ad.Reader)
	if !ok {
		return nil
	}
	comments, err := reader.ListComments(ctx, cred, ref)
	if err != nil {
		s.log.Warn("read platform comments", "task", taskID, "err", err)
		return fmt.Errorf("read platform comments: %w", err)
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
		if dispatch != nil {
			if err := dispatch(comment); err != nil {
				s.log.Warn("dispatch synced comment", "task", taskID, "comment", comment.ID, "err", err)
				return fmt.Errorf("dispatch comment %s: %w", comment.ID, err)
			}
		}
		if workspaceID != "" && comment.Author != "" {
			_, _ = s.store.EnsureExternalIdentity(ctx, workspaceID, provider, comment.Author, comment.Author, "")
		}
		if err := s.store.UpsertExternalComment(ctx, &domain.ExternalComment{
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
		}); err != nil {
			s.log.Warn("save synced comment", "task", taskID, "comment", comment.ID, "err", err)
		}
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
	return nil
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

// pollRetries reports whether a dropped event is left for the next poll
// rather than passed by the cursor: a busy group, or a claim another
// delivery took over, which may yet fail and release the event with no run.
// Should the other delivery succeed, the next poll finds it done.
func pollRetries(reason string) bool {
	return reason == "GROUP_BUSY" || reason == "CLAIM_LOST"
}

// workItemChanged reports whether a polled item differs from its projection
// in anything a person edits: title, description, labels, assignee, state or
// the platform's fields.
func workItemChanged(task *domain.Task, oldFields []*domain.TaskField, provider string, managed []string, snap domain.Snapshot, fields map[string][]string) bool {
	if task.Title != snap.Title || !sameText(task.Body, snap.Body) || task.Assignee != snap.Assignee ||
		task.PlatformState != snap.Status || task.PlatformStateGroup != snap.StatusGroup {
		return true
	}
	if !sameSet(task.Labels, snap.Labels) {
		return true
	}
	old := map[string][]string{}
	for _, field := range oldFields {
		if field.Provider == provider {
			old[field.Key] = append(old[field.Key], field.Value)
		}
	}
	for key, values := range fields {
		if !sameSet(old[key], values) {
			return true
		}
	}
	for _, key := range managed {
		if _, ok := fields[key]; !ok && len(old[key]) > 0 {
			return true
		}
	}
	return false
}

// ownStateChange says whether the only change to a work item is the state
// Tandemesh last wrote to it.
func (s *Server) ownStateChange(ctx context.Context, task *domain.Task, oldFields []*domain.TaskField, provider string, snap domain.Snapshot, fields map[string][]string) bool {
	if !s.wroteState(ctx, task, snap, 0) {
		return false
	}
	before := *task
	before.PlatformState, before.PlatformStateGroup = snap.Status, snap.StatusGroup
	return !workItemChanged(&before, oldFields, provider, s.fieldSchemaKeys(provider), snap, fields)
}

// wroteState says whether the item's state is the one Tandemesh last set on
// it, within window when that is not zero.
func (s *Server) wroteState(ctx context.Context, task *domain.Task, snap domain.Snapshot, window time.Duration) bool {
	state, at, err := s.store.WrittenState(ctx, task.Provider, task.Instance, task.WorkID, window > 0)
	if err != nil || state == "" {
		return false
	}
	if window > 0 && time.Since(at) > window {
		return false
	}
	return (snap.StatusID != "" && state == snap.StatusID) || strings.EqualFold(state, snap.Status)
}

// markdownImage is an image kept in a synced body.
var markdownImage = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)

// sameText says whether two bodies read the same, apart from images and
// spacing. Platforms that start keeping images, or read the text from
// another field, then do not look like an edit that starts automations.
func sameText(a, b string) bool {
	if a == b {
		return true
	}
	plain := func(s string) string {
		return strings.Join(strings.Fields(markdownImage.ReplaceAllString(s, "")), "")
	}
	return plain(a) == plain(b)
}

func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := map[string]int{}
	for _, v := range a {
		seen[v]++
	}
	for _, v := range b {
		if seen[v] == 0 {
			return false
		}
		seen[v]--
	}
	return true
}
