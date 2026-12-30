package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/brand"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/policy"
	"github.com/OpenSlash/tandemesh/internal/store"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// automationClaimLease bounds how long an unaccepted automation claim (no run
// recorded yet) can block retries before it is reclaimed.
const automationClaimLease = 2 * time.Minute

// webhook receives platform events at /webhooks/{provider}/{target}. The
// target is a connection (events are routed to workspaces by its bindings) or
// a single automation (a hook configured by hand for one workspace).
func (s *Server) webhook(w http.ResponseWriter, r *http.Request) {
	provider := chi.URLParam(r, "provider")
	target := chi.URLParam(r, "automation")
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", "body too large")
		return
	}
	if strings.HasPrefix(target, "conn_") {
		s.connectionWebhook(w, r, provider, target, body)
		return
	}
	s.automationWebhook(w, r, provider, target, body)
}

// inboundEvent is a normalized event from a webhook or platform sync.
type inboundEvent struct {
	ev            integration.Event
	work          domain.WorkRef
	snap          domain.Snapshot
	prompt        string
	delivery      string
	polledComment bool
	// polled marks events discovered by sync, which are already deduplicated
	// by revision/comment id and must not be dropped by webhook burst debounce.
	polled bool
	// claimKey/claimToken carry the automation revision claim into admission.
	claimKey   string
	claimToken string
}

// readEvent verifies and parses a delivery. It answers the request itself and
// returns nil when the event goes no further.
func (s *Server) readEvent(w http.ResponseWriter, r *http.Request, provider, connectionID, target string, body []byte) (*integration.Integration, *integration.Event) {
	ad, ok := s.integrations.Get(provider)
	if !ok || ad.Webhook == nil {
		writeErr(w, http.StatusBadRequest, "E_PROVIDER", "integration does not support webhooks: "+provider)
		return nil, nil
	}
	hookScope := ""
	if !isReplayRequest(r) && !appWebhookVerified(r.Context()) {
		scope, err := s.verifyWebhook(r.Context(), provider, connectionID, ad.Webhook, r, body)
		if err != nil {
			s.log.Warn("bad webhook signature", "provider", provider, "target", target, "ip", r.RemoteAddr)
			writeErr(w, http.StatusUnauthorized, "E_SIG", "signature verification failed")
			return nil, nil
		}
		hookScope = scope
	}
	ev, err := ad.Webhook.Parse(body)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "E_PAYLOAD", err.Error())
		return nil, nil
	}
	if hookScope != "" && !eventWithinHookScope(ad, ev, hookScope) {
		s.log.Warn("webhook scope mismatch", "provider", provider, "scope", hookScope, "target", target, "ip", r.RemoteAddr)
		writeErr(w, http.StatusForbidden, "E_SCOPE", "webhook scope does not cover this event")
		return nil, nil
	}
	return ad, &ev
}

// eventWithinHookScope checks that an event's repository/project is covered by
// the scope of the per-hook credential that authenticated it.
func eventWithinHookScope(ad *integration.Integration, ev integration.Event, scope string) bool {
	target := ""
	switch {
	case ev.PullRequest != nil:
		target = ev.PullRequest.Repo
	case ev.Pipeline != nil:
		target = ev.Pipeline.Project
	case ev.Push != nil:
		target = ev.Push.Repo
	case ad.Webhook != nil:
		if work, _, _, _, err := ad.Webhook.Normalize(ev); err == nil {
			target = work.Instance
		}
	}
	if target == "" {
		// Harmless skipped events may have no target; an actionable scoped
		// event without a repository/project must not fall back to the
		// connection's default binding.
		return ev.Kind == "skip"
	}
	return domain.InstanceCovers(scope, target)
}

func deliveryKey(r *http.Request, ev integration.Event) string {
	delivery := r.Header.Get("X-GitHub-Delivery")
	if delivery == "" {
		delivery = ev.Delivery
	}
	if replayID := r.Header.Get("X-Tandemesh-Replay"); replayID != "" {
		// Replaying the same delivery is idempotent; use its stable key.
		delivery = "replay:" + replayID
	}
	return delivery
}

// connectionWebhook routes a connection's event to the workspace whose binding
// covers the item: the task is synced there and that workspace's automations
// for the connection decide whether an agent runs.
func (s *Server) connectionWebhook(w http.ResponseWriter, r *http.Request, provider, connectionID string, body []byte) {
	ctx := r.Context()
	conn, err := s.store.GetConnection(ctx, connectionID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if conn == nil || conn.Provider != provider {
		writeErr(w, http.StatusNotFound, "E_CONNECTION", "connection not found")
		return
	}
	if !conn.Enabled {
		writeJSON(w, http.StatusOK, map[string]string{"skipped": "SKIP_DISABLED"})
		return
	}
	ad, ev := s.readEvent(w, r, provider, conn.ID, conn.ID, body)
	if ev == nil {
		return
	}
	if ev.Kind == "skip" {
		writeJSON(w, http.StatusOK, map[string]string{"skipped": "SKIP_EVENT"})
		return
	}
	if ev.Kind == integration.KindSync {
		s.syncSoon(ctx, provider, conn.ID, conn.ID, deliveryKey(r, *ev), body)
		writeJSON(w, http.StatusAccepted, map[string]bool{"syncing": true})
		return
	}
	bindings, _ := s.store.ListConnectionBindings(ctx, conn.ID)
	bindings = s.openBindings(ctx, bindings)
	if ev.PullRequest != nil {
		var binding *domain.ResourceBinding
		for _, b := range bindings {
			if b.Enabled && domain.InstanceCovers(b.ExternalID, ev.PullRequest.Repo) {
				binding = b
				break
			}
		}
		writeJSON(w, http.StatusAccepted, s.receivePullRequest(ctx, provider, deliveryKey(r, *ev), conn.ID, *ev, binding, nil))
		return
	}
	automations, _ := s.store.ListConnectionAutomations(ctx, conn.ID)
	if ev.Kind == "pipeline" {
		deliveryID := s.recordDelivery(ctx, provider, conn.ID, ev.Delivery, ev.Kind, body)
		linked, queued := 0, 0
		seen := map[string]bool{}
		for _, b := range bindings {
			if !b.Enabled || seen[b.WorkspaceID] {
				continue
			}
			seen[b.WorkspaceID] = true
			linked += s.linkPipeline(ctx, provider, ev.Pipeline, b.WorkspaceID)
		}
		for _, a := range automations {
			if a.Enabled {
				queued += s.enqueuePipelineFollowUp(ctx, provider, ev.Pipeline, a)
			}
		}
		_ = s.store.UpdateWebhookDelivery(ctx, deliveryID, "accepted", "", "")
		writeJSON(w, http.StatusAccepted, map[string]any{"linked": linked, "queued": queued})
		return
	}
	if ev.Push != nil {
		deliveryID := s.recordDelivery(ctx, provider, conn.ID, deliveryKey(r, *ev), ev.Kind, body)
		linked := 0
		seen := map[string]bool{}
		for _, b := range bindings {
			if !b.Enabled || !domain.InstanceCovers(b.ExternalID, ev.Push.Repo) || seen[b.WorkspaceID] {
				continue
			}
			seen[b.WorkspaceID] = true
			linked += s.linkPushEvent(ctx, provider, ev.Push, b)
		}
		_ = s.store.UpdateWebhookDelivery(ctx, deliveryID, "accepted", "", "")
		writeJSON(w, http.StatusAccepted, map[string]any{"linked": linked})
		return
	}

	in := inboundEvent{ev: *ev, delivery: deliveryKey(r, *ev)}
	deliveryID := s.recordDelivery(ctx, provider, conn.ID, in.delivery, ev.Kind, body)
	status, reason, runID := "error", "", ""
	defer func() { _ = s.store.UpdateWebhookDelivery(context.Background(), deliveryID, status, reason, runID) }()
	in.work, in.snap, in.prompt, reason, err = ad.Webhook.Normalize(*ev)
	if err != nil {
		reason = err.Error()
		writeErr(w, http.StatusBadRequest, "E_PAYLOAD", err.Error())
		return
	}
	if in.work.Instance == "" {
		in.work.Instance = conn.Instance
	}
	if reason != "" {
		status = "dropped"
		writeJSON(w, http.StatusOK, map[string]string{"skipped": reason})
		return
	}
	var binding *domain.ResourceBinding
	for _, b := range bindings {
		if b.Enabled && domain.InstanceCovers(b.ExternalID, in.work.Instance) {
			binding = b
			break
		}
	}
	if binding == nil {
		status, reason = "dropped", "SKIP_UNBOUND"
		writeJSON(w, http.StatusOK, map[string]string{"skipped": reason})
		return
	}
	var matching []*domain.Automation
	for _, a := range automations {
		if a.Enabled && a.Schedule == "" && a.WorkspaceID == binding.WorkspaceID &&
			(a.Instance == "" || domain.InstanceCovers(a.Instance, in.work.Instance)) {
			matching = append(matching, a)
		}
	}
	var stateMap map[string]string
	conflict := "platform"
	if len(matching) > 0 {
		stateMap, conflict = matching[0].StateMap, conflictPolicy(matching[0])
	}
	task, autoRun, degraded := s.projectEventTask(ctx, binding.WorkspaceID, in, stateMap, conflict)
	if autoRun != nil {
		status, runID = "accepted", autoRun.ID
		writeJSON(w, http.StatusAccepted, map[string]string{"runId": autoRun.ID})
		return
	}
	status = "synced"
	if degraded != "" {
		status, reason = "degraded", degraded
	}
	var runIDs []string
	for _, a := range matching {
		st, why, id, err := s.startAutomationRun(ctx, a, in, task, r.RemoteAddr)
		if err != nil {
			status, reason = "error", err.Error()
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return
		}
		if id != "" {
			runIDs = append(runIDs, id)
			runID = id
			status = "accepted"
		} else if len(runIDs) == 0 && st != "" {
			reason = why
		}
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"workspaceId": binding.WorkspaceID, "taskSynced": task != nil, "runIds": runIDs, "delivery": status})
}

// automationWebhook handles a hook pointed at one automation.
func (s *Server) automationWebhook(w http.ResponseWriter, r *http.Request, provider, automationID string, body []byte) {
	ctx := r.Context()
	automation, err := s.store.GetAutomation(ctx, automationID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if automation == nil {
		writeErr(w, http.StatusNotFound, "E_AUTOMATION", "automation not found")
		return
	}
	if automation.Provider != provider {
		writeErr(w, http.StatusBadRequest, "E_AUTOMATION", "automation provider does not match the path")
		return
	}
	if !automation.Enabled {
		writeJSON(w, http.StatusOK, map[string]string{"skipped": "SKIP_DISABLED"})
		return
	}
	ad, ev := s.readEvent(w, r, provider, automation.ConnectionID, automation.ID, body)
	if ev == nil {
		return
	}
	if ev.Kind == "skip" {
		writeJSON(w, http.StatusOK, map[string]string{"skipped": "SKIP_EVENT"})
		return
	}
	if ev.Kind == integration.KindSync {
		s.syncSoon(ctx, provider, automation.ConnectionID, automation.ID, deliveryKey(r, *ev), body)
		writeJSON(w, http.StatusAccepted, map[string]bool{"syncing": true})
		return
	}
	if ev.PullRequest != nil {
		// A hook for one automation says nothing about other workspaces.
		binding, _ := s.store.FindBinding(ctx, provider, ev.PullRequest.Repo)
		if binding != nil && binding.WorkspaceID != automation.WorkspaceID {
			binding = nil
		}
		writeJSON(w, http.StatusAccepted, s.receivePullRequest(ctx, provider, deliveryKey(r, *ev), automation.ID, *ev, binding, automation))
		return
	}
	if ev.Kind == "pipeline" {
		deliveryID := s.recordDelivery(ctx, provider, automation.ID, ev.Delivery, ev.Kind, body)
		resp := map[string]any{
			"linked": s.linkPipeline(ctx, provider, ev.Pipeline, automation.WorkspaceID),
			"queued": s.enqueuePipelineFollowUp(ctx, provider, ev.Pipeline, automation),
		}
		_ = s.store.UpdateWebhookDelivery(ctx, deliveryID, "accepted", "", "")
		writeJSON(w, http.StatusAccepted, resp)
		return
	}
	if ev.Push != nil {
		deliveryID := s.recordDelivery(ctx, provider, automation.ID, deliveryKey(r, *ev), ev.Kind, body)
		linked := 0
		// A connection-pinned automation may only link through a binding that
		// still belongs to that verified connection.
		if binding, _ := s.store.FindBindingForWorkspace(ctx, automation.WorkspaceID, provider, ev.Push.Repo); binding != nil &&
			(automation.ConnectionID == "" || binding.ConnectionID == automation.ConnectionID) {
			linked = s.linkPushEvent(ctx, provider, ev.Push, binding)
		}
		_ = s.store.UpdateWebhookDelivery(ctx, deliveryID, "accepted", "", "")
		writeJSON(w, http.StatusAccepted, map[string]any{"linked": linked})
		return
	}
	in := inboundEvent{ev: *ev, delivery: deliveryKey(r, *ev)}
	deliveryID := s.recordDelivery(ctx, provider, automation.ID, in.delivery, ev.Kind, body)
	status, reason, runID := "error", "", ""
	defer func() { _ = s.store.UpdateWebhookDelivery(context.Background(), deliveryID, status, reason, runID) }()
	in.work, in.snap, in.prompt, reason, err = ad.Webhook.Normalize(*ev)
	if err != nil {
		reason = err.Error()
		writeErr(w, http.StatusBadRequest, "E_PAYLOAD", err.Error())
		return
	}
	if in.work.Instance == "" {
		in.work.Instance = automation.Instance
	}
	if reason != "" {
		status = "dropped"
		writeJSON(w, http.StatusOK, map[string]string{"skipped": reason})
		return
	}
	if skip := automationSkip(automation, in); skip != "" {
		status, reason = "dropped", skip
		writeJSON(w, http.StatusOK, map[string]string{"skipped": skip})
		return
	}
	task, autoRun, degraded := s.projectEventTask(ctx, automation.WorkspaceID, in, automation.StateMap, conflictPolicy(automation))
	if autoRun != nil {
		status, runID = "accepted", autoRun.ID
		writeJSON(w, http.StatusAccepted, map[string]string{"runId": autoRun.ID})
		return
	}
	st, why, id, err := s.startAutomationRun(ctx, automation, in, task, r.RemoteAddr)
	if err != nil {
		status, reason = "error", err.Error()
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	status, reason, runID = st, why, id
	if id == "" {
		writeJSON(w, http.StatusOK, map[string]string{"skipped": why, "delivery": st})
		return
	}
	if degraded != "" {
		status, reason = "degraded", degraded
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"runId": id, "delivery": status})
}

func (s *Server) recordDelivery(ctx context.Context, provider, target, delivery, kind string, body []byte) string {
	id := "whd_" + ulid.Make().String()
	_ = s.store.CreateWebhookDelivery(ctx, &domain.WebhookDelivery{
		ID: id, Provider: provider, AutomationID: target, Delivery: delivery, Kind: kind, Body: string(body),
	})
	return id
}

// projectEventTask syncs the event's item into a workspace. Assignment rules
// may start a run on their own; it is returned so no automation runs too.
func (s *Server) projectEventTask(ctx context.Context, workspaceID string, in inboundEvent, stateMap map[string]string, conflict string) (*domain.Task, *domain.Run, string) {
	// A webhook often carries only part of the snapshot (for example no
	// assignee or platform state). Preserve what sync already knows instead of
	// overwriting it with empty strings; polling still replaces the full snapshot.
	eventSnap := in.snap
	if existing, err := s.store.GetTask(ctx, store.TaskID(in.work)); err == nil && existing != nil {
		if in.snap.Author == "" {
			in.snap.Author = existing.Author
		}
		if !in.ev.AssigneeKnown && in.snap.Assignee == "" {
			in.snap.Assignee = existing.Assignee
		}
		if in.ev.BodyOmitted {
			in.snap.Body = existing.Body
		}
		if in.snap.Status == "" {
			in.snap.Status = existing.PlatformState
			in.snap.StatusGroup = existing.PlatformStateGroup
		}
	}
	task, err := s.store.EnsureTaskIn(ctx, workspaceID, in.work, in.snap)
	if err != nil || task == nil {
		return nil, nil, ""
	}
	degraded := ""
	if len(in.ev.Attachments) > 0 || in.ev.AttachmentsKnown {
		attachments := make([]*domain.TaskAttachment, 0, len(in.ev.Attachments))
		for _, attachment := range in.ev.Attachments {
			attachments = append(attachments, &domain.TaskAttachment{
				ID: "att_" + task.ID + "_" + attachment.ID, TaskID: task.ID, Provider: task.Provider,
				ExternalID: attachment.ID, Name: attachment.Name, URL: attachment.URL,
				Mime: attachment.Mime, Size: attachment.Size, Author: attachment.Author,
			})
		}
		if err := s.store.ReplaceTaskAttachments(ctx, task.ID, task.Provider, "issue", attachments); err != nil {
			degraded = err.Error()
		}
	}
	if len(in.ev.Fields) > 0 {
		if err := s.syncTaskFields(ctx, task.ID, task.Provider, in.ev.Fields); err != nil {
			degraded = err.Error()
		}
	}
	s.applyPlatformState(ctx, task, eventSnap, stateMap, conflict)
	if auto := s.applyAssignmentRules(ctx, task); auto != nil {
		return task, auto, degraded
	}
	return task, nil, degraded
}

// skipReason applies the basic check to the work item: the projected task
// when there is one, since a comment event carries little of the item, else
// the event's snapshot.
func skipReason(skip domain.Skip, task *domain.Task, snap domain.Snapshot) string {
	if skip.Empty() {
		return ""
	}
	if task != nil {
		return skip.Reason(task.Title, task.Body, task.Labels)
	}
	return skip.Reason(snap.Title, snap.Body, snap.Labels)
}

// automationSkip reports why an automation ignores an event, or "".
func automationSkip(automation *domain.Automation, in inboundEvent) string {
	ev := in.ev
	ev.Kind = canonicalEventKind(in.work.Provider, ev.Kind)
	switch {
	case ev.Kind == "comment" && automation.TriggerKind != domain.TriggerComment:
		return "SKIP_COMMENT"
	case automation.Instance != "" && !domain.InstanceCovers(automation.Instance, in.work.Instance):
		return "SKIP_INSTANCE"
	case automation.TriggerKind == "created" && ev.Kind != "created" && ev.Kind != "opened":
		return "SKIP_CREATED_ONLY"
	case automation.TriggerKind == "updated" && ev.Kind != "updated" && ev.Kind != "edited" && ev.Kind != "status":
		return "SKIP_UPDATED_ONLY"
	case !policy.Match(automation, ev):
		return "SKIP_TRIGGER"
	}
	if ev.Kind == "comment" {
		switch {
		case !actorAllowed(commentAllowlist(automation.Writeback), ev.Actor):
			return "SKIP_ACTOR"
		case strings.Contains(ev.Text, "<!-- tandemesh:run=") || strings.Contains(ev.Text, integration.OutboundCommentMarker):
			return "SKIP_ECHO"
		case automation.TriggerValue != "" && !strings.Contains(ev.Text, automation.TriggerValue):
			return "SKIP_COMMAND"
		}
	}
	return ""
}

// startAutomationRun starts the automation's agent on an event when its triggers
// match. It returns the delivery status and reason; runID is set only when a
// run was created.
func (s *Server) startAutomationRun(ctx context.Context, automation *domain.Automation, in inboundEvent, task *domain.Task, remote string) (status, reason, runID string, err error) {
	if skip := automationSkip(automation, in); skip != "" {
		return "dropped", skip, "", nil
	}
	if why := skipReason(automation.Skip, task, in.snap); why != "" {
		return "dropped", "SKIP_CHECK: " + why, "", nil
	}
	// A webhook for the state Tandemesh just wrote back is its own echo;
	// polling compares the whole item instead.
	if kind := canonicalEventKind(in.work.Provider, in.ev.Kind); !in.polled && task != nil &&
		(kind == "updated" || kind == "edited" || kind == "status") && s.wroteState(ctx, task, in.snap, 2*time.Minute) {
		return "dropped", "SKIP_ECHO", "", nil
	}
	if automation.GroupID == "" && strings.TrimSpace(automation.AgentID) == "" && (task == nil || task.AssigneeAgentID == "") {
		return "synced", "NO_AGENT", "", nil
	}
	ev, work := in.ev, in.work
	eventPrompt := in.prompt
	if ev.Kind == "comment" {
		if text := strings.TrimSpace(ev.Text); text != "" {
			eventPrompt = "Comment: " + text
			if in.polledComment {
				eventPrompt = "Comment from " + work.Provider + " work item " + work.URL + ":\n\n> " + strings.ReplaceAll(text, "\n", "\n> ")
			}
		}
	}
	if !in.polledComment && !in.polled && s.claimBurst(ctx, automation.ID+":"+work.Type+":"+work.Instance+":"+work.ID) {
		return "dropped", "DEBOUNCED", "", nil
	}
	key := automation.ID + ":" + in.delivery
	if ev.Kind == "comment" {
		if in.ev.CommentID != "" {
			// Comments dedupe by comment id and body, so a webhook and a poll
			// that see the same comment start one run.
			key = automation.ID + ":comment:" + work.Provider + ":" + work.Instance + ":" + work.Type + ":" + work.ID + ":" + in.ev.CommentID + ":" + shortHash(ev.Text)
		} else if !in.polledComment {
			key += ":" + shortHash(ev.Text)
		}
	} else if work.ID != "" && work.Revision != "" {
		// Issue events dedupe by the work revision so a webhook and a poll that
		// observe the same change start the same automation only once.
		key = automation.ID + ":event:" + work.Provider + ":" + work.Instance + ":" + work.Type + ":" + work.ID + ":" + work.Revision
	}
	claimed := false
	token := "pending:" + ulid.Make().String()
	for attempt := 0; attempt < 3; attempt++ {
		claimed, err = s.store.ClaimIdempotency(ctx, key, token)
		if err != nil {
			return "", "", "", err
		}
		if claimed {
			break
		}
		runID, _, exists, err := s.store.IdempotencyClaim(ctx, key)
		if err != nil {
			return "", "", "", err
		}
		if !exists {
			continue
		}
		pending := runID == "" || strings.HasPrefix(runID, "pending:")
		if !pending {
			return "deduped", "", "", nil
		}
		if in.polled && task != nil && !in.polledComment {
			found, err := s.store.HasAutomationRunForRevision(ctx, automation.ID, task.ID, work.Revision)
			if err != nil {
				return "", "", "", err
			}
			if found {
				return "deduped", "", "", nil
			}
		}
		// A claimant that never admitted work (for example a crashed process)
		// releases its claim through the lease; a confirmed run stays durable.
		reclaimed, err := s.store.ReclaimIdempotency(ctx, key, automationClaimLease)
		if err != nil {
			return "", "", "", err
		}
		if reclaimed {
			continue
		}
		if in.polled {
			// A live claimant has not recorded a run yet; do not acknowledge
			// the polled revision as handled.
			return "", "", "", fmt.Errorf("automation %s: revision claim is still pending", automation.ID)
		}
		return "deduped", "", "", nil
	}
	if !claimed {
		if in.polled {
			return "", "", "", fmt.Errorf("automation %s: revision claim is still pending", automation.ID)
		}
		return "deduped", "", "", nil
	}
	release := func() {
		// Clean up even when the request context was canceled.
		if err := s.store.ReleaseIdempotencyOwner(context.WithoutCancel(ctx), key, token); err != nil {
			s.log.Warn("release automation claim", "key", key, "err", err)
		}
	}
	in.claimKey, in.claimToken = key, token
	if automation.ConnectionID != "" {
		current, err := s.store.GetAutomation(ctx, automation.ID)
		if err != nil {
			release()
			return "", "", "", err
		}
		if current == nil || current.ConnectionID != automation.ConnectionID {
			release()
			return "dropped", "CONNECTION_CHANGED", "", nil
		}
	}
	if automation.GroupID != "" {
		status, reason, runID, err := s.handEventToGroup(ctx, automation, in, task, eventPrompt, remote)
		if err != nil {
			release()
			if errors.Is(err, store.ErrAutomationConnectionChanged) {
				return "dropped", "CONNECTION_CHANGED", "", nil
			}
			if errors.Is(err, store.ErrAutomationClaimLost) {
				return "dropped", "CLAIM_LOST", "", nil
			}
			return "", "", "", err
		}
		if status == "dropped" {
			release()
			return status, reason, runID, err
		}
		return status, reason, runID, err
	}
	agentID := automation.AgentID
	if task != nil && task.AssigneeAgentID != "" {
		agentID = task.AssigneeAgentID
	}
	prompt := strings.TrimSpace(automation.Prompt)
	if ev.Kind == "comment" {
		if prompt != "" {
			prompt += "\n\n" + eventPrompt
		} else {
			prompt = eventPrompt
		}
	} else if prompt == "" {
		prompt = eventPrompt
	}
	repo := strings.TrimSpace(automation.Repo)
	if repo == "" {
		if ad, ok := s.integrations.Get(work.Provider); ok && ad.Manifest.BindingKind == "repo" {
			repo = workRepo(work.URL, work.Instance)
		}
	}
	base := strings.TrimSpace(automation.Base)
	if base == "" {
		base = "main"
	}
	if task != nil {
		var err error
		prompt, err = s.taskPrompt(ctx, task, prompt)
		if err != nil {
			release()
			return "", "", "", err
		}
		run, err := s.newTaskRun(ctx, task, agentID, "", repo, base, "", "", prompt, taskRunOptions{
			AutomationID:         automation.ID,
			Priority:             automation.Priority,
			Work:                 &work,
			Snapshot:             &in.snap,
			ExpectedConnectionID: automation.ConnectionID,
			CheckConnection:      automation.ConnectionID != "",
			ClaimKey:             key,
			ClaimToken:           token,
		})
		if err != nil {
			release()
			if errors.Is(err, store.ErrAutomationConnectionChanged) {
				return "dropped", "CONNECTION_CHANGED", "", nil
			}
			if errors.Is(err, store.ErrAutomationClaimLost) {
				return "dropped", "CLAIM_LOST", "", nil
			}
			return "", "", "", err
		}
		// A task no one has taken goes to the agent the automation hands it to.
		if task.AssigneeAgentID == "" && task.AssigneeGroupID == "" {
			if err := s.store.SetTaskAssignee(ctx, task.ID, agentID, store.AssignedBy{Via: store.AssignedByAutomation, Name: automation.Name}); err != nil {
				s.log.Warn("assign automation task", "task", task.ID, "err", err)
			}
		}
		_ = s.store.Audit(ctx, ev.Actor, "webhook."+automation.Provider, run.ID, remote, map[string]any{
			"automation": automation.ID,
			"work":       work.ID,
		})
		return "accepted", "", run.ID, nil
	}
	id := "run_" + ulid.Make().String()
	run := &domain.Run{
		ID:           id,
		WorkspaceID:  automation.WorkspaceID,
		Work:         work,
		Snapshot:     in.snap,
		AutomationID: automation.ID,
		AgentID:      agentID,
		Status:       domain.RunQueued,
		Priority:     automation.Priority,
		Repo:         repo,
		Base:         base,
		Branch:       brand.BranchPrefix() + id[len(id)-8:],
		Prompt:       prompt,
		CreatedAt:    time.Now().UTC(),
	}
	if err := s.store.CreateRunForAutomationConnection(ctx, run, automation.ConnectionID, automation.ConnectionID != "", key, token); err != nil {
		release()
		if errors.Is(err, store.ErrAutomationConnectionChanged) {
			return "dropped", "CONNECTION_CHANGED", "", nil
		}
		if errors.Is(err, store.ErrAutomationClaimLost) {
			return "dropped", "CLAIM_LOST", "", nil
		}
		return "", "", "", err
	}
	_, _ = s.store.AppendEvent(ctx, id, domain.EventRunCreated, map[string]any{
		"provider": automation.Provider,
		"url":      work.URL,
		"actor":    ev.Actor,
	})
	_ = s.store.Audit(ctx, ev.Actor, "webhook."+automation.Provider, id, remote, map[string]any{
		"automation": automation.ID,
		"work":       work.ID,
	})
	return "accepted", "", id, nil
}

// handEventToGroup has the automation's group take the event: its task when
// it has one, with the automation's prompt and any comment as a team note,
// or else the automation's own task, which asks what the event asks.
func (s *Server) handEventToGroup(ctx context.Context, automation *domain.Automation, in inboundEvent, task *domain.Task, prompt, remote string) (status, reason, runID string, err error) {
	ask := strings.TrimSpace(automation.Prompt)
	if task == nil {
		ask = strings.TrimSpace(ask + "\n\n" + prompt)
	} else if in.ev.Kind == "comment" {
		ask = strings.TrimSpace(ask + "\n\n" + prompt)
	}
	run, err := s.startAutomationGroup(ctx, automation, task, ask, in.work.Revision, in.claimKey, in.claimToken)
	if errors.Is(err, errGroupRunActive) {
		return "dropped", "GROUP_BUSY", "", nil
	}
	if err != nil {
		return "", "", "", err
	}
	_ = s.store.Audit(ctx, in.ev.Actor, "webhook."+automation.Provider, automation.GroupID, remote, map[string]any{
		"automation": automation.ID,
		"work":       in.work.ID,
	})
	if run == nil {
		return "accepted", "", "", nil
	}
	return "accepted", "", run.ID, nil
}
