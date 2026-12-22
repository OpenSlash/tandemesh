package api

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/oklog/ulid/v2"
	"github.com/robfig/cron/v3"

	"github.com/OpenSlash/tandemesh/internal/automation"
	"github.com/OpenSlash/tandemesh/internal/domain"
)

type automationRequest struct {
	WorkspaceID        string            `json:"workspaceId"`
	Kind               string            `json:"kind"` // schedule | event
	Name               string            `json:"name"`
	Schedule           string            `json:"schedule"`
	AgentID            string            `json:"agentId"`
	GroupID            *string           `json:"groupId"`
	Repo               *string           `json:"repo"`
	Base               *string           `json:"base"`
	Prompt             *string           `json:"prompt"`
	Enabled            *bool             `json:"enabled"`
	Provider           string            `json:"provider"`
	Instance           *string           `json:"instance"`
	TriggerKind        string            `json:"triggerKind"`
	TriggerValue       *string           `json:"triggerValue"`
	ConnectionID       string            `json:"connectionId"`
	Writeback          map[string]any    `json:"writeback"`
	StateMap           map[string]string `json:"stateMap"`
	Priority           int               `json:"priority"`
	Precheck           *string           `json:"precheck"`
	Skip               *domain.Skip      `json:"skip"`
	MissedGraceSeconds *int              `json:"missedGraceSeconds"`
	ReuseSession       *bool             `json:"reuseSession"`
}

func (s *Server) createAutomation(w http.ResponseWriter, r *http.Request) {
	var req automationRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if req.Kind == "event" {
		s.createEventAutomation(w, r, req)
		return
	}
	schedule, err := cron.ParseStandard(req.Schedule)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "E_SCHEDULE", "invalid cron schedule")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	if req.WorkspaceID == "" {
		req.WorkspaceID = "ws_default"
	}
	if !s.requireWorkspace(w, r, req.WorkspaceID) {
		return
	}
	if !s.automationExecutor(w, r, req.WorkspaceID, &req) {
		return
	}
	if strings.TrimSpace(derefString(req.Precheck)) != "" && !s.requireCommandAuthor(w, r, req.WorkspaceID) {
		return
	}
	now := time.Now().UTC()
	a := &domain.Automation{
		ID:                 "auto_" + ulid.Make().String(),
		WorkspaceID:        req.WorkspaceID,
		Name:               req.Name,
		Schedule:           req.Schedule,
		AgentID:            req.AgentID,
		GroupID:            derefString(req.GroupID),
		Repo:               derefString(req.Repo),
		Base:               derefString(req.Base),
		Prompt:             derefString(req.Prompt),
		Enabled:            enabled,
		Precheck:           derefString(req.Precheck),
		MissedGraceSeconds: derefInt(req.MissedGraceSeconds),
		ReuseSession:       derefBool(req.ReuseSession),
		CreatedAt:          now,
		CreatedBy:          s.actingUser(r),
	}
	if enabled {
		next := schedule.Next(now)
		a.NextRun = &next
	}
	if err := s.store.UpsertAutomation(r.Context(), a); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, automationView(a))
}

func (s *Server) getAutomation(w http.ResponseWriter, r *http.Request) {
	a, err := s.store.GetAutomation(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if a == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "automation not found")
		return
	}
	if !s.requireWorkspace(w, r, a.WorkspaceID) {
		return
	}
	writeJSON(w, http.StatusOK, automationView(a))
}

// updateAutomation changes the fields a request carries and keeps the rest.
// An automation stays the kind it was made as.
func (s *Server) updateAutomation(w http.ResponseWriter, r *http.Request) {
	var req automationRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	a, err := s.store.GetAutomation(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if a == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "automation not found")
		return
	}
	if !s.requireWorkspace(w, r, a.WorkspaceID) {
		return
	}
	oldProvider, oldInstance := a.Provider, a.Instance
	if req.Name != "" {
		a.Name = req.Name
	}
	if req.AgentID != "" || req.GroupID != nil {
		if req.GroupID == nil && req.AgentID != "" {
			empty := ""
			req.GroupID = &empty
		}
		if !s.automationExecutor(w, r, a.WorkspaceID, &req) {
			return
		}
		a.AgentID, a.GroupID = req.AgentID, derefString(req.GroupID)
	}
	for _, f := range []struct{ field, value *string }{
		{&a.Repo, req.Repo}, {&a.Base, req.Base}, {&a.Prompt, req.Prompt},
		{&a.Instance, req.Instance}, {&a.TriggerValue, req.TriggerValue},
	} {
		if f.value != nil {
			*f.field = *f.value
		}
	}
	if req.Provider != "" {
		a.Provider = req.Provider
	}
	if req.TriggerKind != "" {
		a.TriggerKind = req.TriggerKind
	}
	if req.Writeback != nil {
		if a.Writeback == nil {
			a.Writeback = map[string]any{}
		}
		maps.Copy(a.Writeback, req.Writeback)
	}
	if req.StateMap != nil {
		a.StateMap = req.StateMap
	}
	if req.Precheck != nil {
		if p := strings.TrimSpace(*req.Precheck); p != "" && p != strings.TrimSpace(a.Precheck) && !s.requireCommandAuthor(w, r, a.WorkspaceID) {
			return
		}
		a.Precheck = *req.Precheck
	}
	if req.Skip != nil {
		a.Skip = req.Skip.Clean()
	}
	if req.MissedGraceSeconds != nil {
		a.MissedGraceSeconds = *req.MissedGraceSeconds
	}
	if req.ReuseSession != nil {
		a.ReuseSession = *req.ReuseSession
	}
	if req.Enabled != nil {
		a.Enabled = *req.Enabled
	}
	if req.ConnectionID != "" {
		a.ConnectionID = req.ConnectionID
		a.ConnectionInferred = false
	} else if a.ConnectionID == "" || a.Provider != oldProvider || a.Instance != oldInstance {
		connectionID, err := s.automationConnectionID(r.Context(), a.WorkspaceID, a.Provider, a.Instance)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return
		}
		a.ConnectionID = connectionID
		a.ConnectionInferred = a.ConnectionID != ""
	}
	if a.Schedule != "" {
		if req.Schedule != "" {
			a.Schedule = req.Schedule
		}
		schedule, err := cron.ParseStandard(a.Schedule)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "E_SCHEDULE", "invalid cron schedule")
			return
		}
		a.NextRun = nil
		if a.Enabled {
			next := schedule.Next(time.Now().UTC())
			a.NextRun = &next
		}
	}
	if err := s.store.UpsertAutomation(r.Context(), a); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, automationView(a))
}

func (s *Server) deleteAutomation(w http.ResponseWriter, r *http.Request) {
	a, err := s.store.GetAutomation(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if a == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "automation not found")
		return
	}
	if !s.requireWorkspace(w, r, a.WorkspaceID) {
		return
	}
	ok, err := s.store.DeleteAutomation(r.Context(), a.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if !ok {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "automation not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) runAutomation(w http.ResponseWriter, r *http.Request) {
	a, err := s.store.GetAutomation(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if a == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "automation not found")
		return
	}
	if !s.requireWorkspace(w, r, a.WorkspaceID) {
		return
	}
	schedule, err := cron.ParseStandard(a.Schedule)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "E_SCHEDULE", "invalid cron schedule")
		return
	}
	now := time.Now().UTC()
	var run *domain.Run
	if a.GroupID != "" {
		if err = automation.RunPrecheck(r.Context(), a); err == nil {
			run, err = s.StartAutomationGroup(r.Context(), a)
		}
	} else {
		run, err = s.StartScheduledAutomation(r.Context(), a, now)
	}
	if err != nil {
		var pre *automation.PrecheckError
		if errors.As(err, &pre) {
			_ = s.store.MarkAutomationRun(r.Context(), a.ID, now, schedule.Next(now), "precheck_failed", err.Error())
			writeErr(w, http.StatusUnprocessableEntity, "E_PRECHECK", err.Error())
			return
		}
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	_ = s.store.MarkAutomationRun(r.Context(), a.ID, now, schedule.Next(now), "started", "")
	writeJSON(w, http.StatusAccepted, run)
}

func (s *Server) createEventAutomation(w http.ResponseWriter, r *http.Request, req automationRequest) {
	if req.Provider == "" {
		writeErr(w, http.StatusBadRequest, "E_PROVIDER", "provider is required for event automations")
		return
	}
	if req.WorkspaceID == "" {
		req.WorkspaceID = "ws_default"
	}
	if !s.requireWorkspace(w, r, req.WorkspaceID) {
		return
	}
	if !s.automationExecutor(w, r, req.WorkspaceID, &req) {
		return
	}
	if req.TriggerKind == "" {
		req.TriggerKind = domain.TriggerCreated
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	connectionID := req.ConnectionID
	inferred := false
	if connectionID == "" {
		resolved, err := s.automationConnectionID(r.Context(), req.WorkspaceID, req.Provider, derefString(req.Instance))
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return
		}
		connectionID = resolved
		inferred = connectionID != ""
	}
	automation := &domain.Automation{
		ID: "auto_" + ulid.Make().String(), WorkspaceID: req.WorkspaceID,
		Name: req.Name, Provider: req.Provider, Instance: derefString(req.Instance),
		AgentID: req.AgentID, GroupID: derefString(req.GroupID), TriggerKind: req.TriggerKind, TriggerValue: derefString(req.TriggerValue),
		Writeback: req.Writeback, StateMap: req.StateMap, ConnectionID: connectionID, ConnectionInferred: inferred,
		Priority: req.Priority, Enabled: enabled, Base: "main", Prompt: derefString(req.Prompt),
		CreatedAt: time.Now().UTC(), CreatedBy: s.actingUser(r),
	}
	if req.Skip != nil {
		automation.Skip = req.Skip.Clean()
	}
	if err := s.store.UpsertAutomation(r.Context(), automation); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, automationView(automation))
}

// automationConnectionID finds the connection a project binding uses, so an
// event automation created by the UI/MCP (which may not name a connection) is
// reachable from the connection's webhook.
func (s *Server) automationConnectionID(ctx context.Context, workspaceID, provider, instance string) (string, error) {
	if provider == "" || strings.TrimSpace(instance) == "" {
		return "", nil
	}
	binding, err := s.store.FindBindingForWorkspace(ctx, workspaceID, provider, strings.TrimSpace(instance))
	if err != nil {
		return "", fmt.Errorf("resolve automation binding: %w", err)
	}
	if binding == nil {
		return "", nil
	}
	return binding.ConnectionID, nil
}

// automationExecutor checks who takes an automation: a group when groupId
// is set, else the agent, claude unless named. It answers the request when
// neither is in the workspace.
func (s *Server) automationExecutor(w http.ResponseWriter, r *http.Request, workspaceID string, req *automationRequest) bool {
	if id := strings.TrimSpace(derefString(req.GroupID)); id != "" {
		group, err := s.store.GetGroup(r.Context(), id)
		if err != nil || group == nil || group.WorkspaceID != workspaceID {
			writeErr(w, http.StatusBadRequest, "E_GROUP", "group not found in this workspace")
			return false
		}
		req.GroupID, req.AgentID = &id, ""
		return true
	}
	if req.AgentID == "" {
		req.AgentID = "claude"
	}
	if agent, err := s.store.GetAgent(r.Context(), req.AgentID); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return false
	} else if agent != nil && !s.agentInWorkspace(agent, workspaceID) {
		writeErr(w, http.StatusBadRequest, "E_AGENT", "agent is not in this workspace")
		return false
	}
	return true
}

// StartAutomationGroup hands an automation to its group. The group takes
// the event's task through its flow with the automation's prompt as a team
// note; without one, it takes the automation's own task, whose body is the
// prompt. It returns the flow's first run.
func (s *Server) StartAutomationGroup(ctx context.Context, a *domain.Automation) (*domain.Run, error) {
	return s.startAutomationGroup(ctx, a, nil, a.Prompt, "", "", "")
}

// startAutomationGroup gives the group the task, with what the automation
// asks as a team note; without a task, the automation's own task asks it.
func (s *Server) startAutomationGroup(ctx context.Context, a *domain.Automation, task *domain.Task, ask, revision, claimKey, claimToken string) (*domain.Run, error) {
	note := ask
	if task == nil {
		note = ""
		kind := "event"
		if a.Schedule != "" {
			kind = "schedule"
		}
		ref := automationTaskRef(a, kind)
		own, err := s.store.EnsureTaskIn(ctx, a.WorkspaceID, ref, domain.Snapshot{Title: a.Name, Body: ask})
		if err != nil {
			return nil, fmt.Errorf("the automation's task: %w", err)
		}
		task = own
	}
	s.addTeamNote(ctx, task.ID, "automation "+a.Name, note)
	gr, err := s.startGroupRunWithAutomation(ctx, task, a.GroupID, a.Repo, a.ID, a.ConnectionID, revision, claimKey, claimToken, true)
	if err != nil {
		return nil, err
	}
	return s.firstGroupRun(ctx, gr), nil
}

func derefString(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func derefInt(v *int) int {
	if v == nil {
		return 0
	}
	return *v
}

func derefBool(v *bool) bool {
	if v == nil {
		return false
	}
	return *v
}
