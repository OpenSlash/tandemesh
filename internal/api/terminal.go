package api

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/termstatus"
)

type createTerminalRequest struct {
	WorkspaceID    string `json:"workspaceId"`
	AgentSessionID string `json:"agentSessionId"`
	MachineID      string `json:"machineId"`
	Shell          string `json:"shell"`
	Cwd            string `json:"cwd"`
	Name           string `json:"name"`
	Cols           int    `json:"cols"`
	Rows           int    `json:"rows"`
}

func (s *Server) listTerminalSessions(w http.ResponseWriter, r *http.Request) {
	workspaceID := r.URL.Query().Get("workspace")
	if workspaceID == "" {
		workspaceID = "all"
	}
	scope, ok := s.scopeOf(w, r, workspaceID)
	if !ok {
		return
	}
	items, err := s.store.ListTerminalSessions(r.Context(), scope, 200)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if items == nil {
		items = []*domain.TerminalSession{}
	}
	if err := s.attachProgramStatus(r.Context(), items...); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// terminalResumeCommand reopens the agent CLI behind an existing chat turn.
func terminalResumeCommand(sess *domain.AgentSession) string {
	backend := strings.ToLower(strings.TrimSpace(sess.Backend))
	id := strings.TrimSpace(sess.BackendSessionID)
	var exe, resume string
	switch {
	case strings.Contains(backend, "claude"):
		exe, resume = "claude", "--resume"
	case strings.Contains(backend, "codex"):
		exe, resume = "codex", "resume"
	case strings.Contains(backend, "gemini"):
		exe, resume = "gemini", "--resume"
	case strings.Contains(backend, "opencode"):
		exe, resume = "opencode", "-s"
	case strings.Contains(backend, "cursor"):
		exe, resume = "cursor-agent", "--resume"
	case backend != "":
		exe = backend
	}
	if exe == "" {
		return ""
	}
	if id == "" || resume == "" {
		return exe
	}
	return fmt.Sprintf("%s %s %s", exe, resume, id)
}

func (s *Server) createTerminalSession(w http.ResponseWriter, r *http.Request) {
	var req createTerminalRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if req.WorkspaceID == "" {
		req.WorkspaceID = "ws_default"
	}
	if !s.requireWorkspace(w, r, req.WorkspaceID) {
		return
	}
	var agentSession *domain.AgentSession
	if req.AgentSessionID != "" {
		sess, _ := s.store.GetAgentSession(r.Context(), req.AgentSessionID)
		if sess == nil || sess.WorkspaceID != req.WorkspaceID {
			writeErr(w, http.StatusBadRequest, "E_SESSION", "agent session not found in this workspace")
			return
		}
		agentSession = sess
	}
	name, ok := directName(w, req.Name)
	if !ok {
		return
	}
	machineID := req.MachineID
	if machineID == "" && agentSession != nil {
		// The session's files live where it ran, not on any online machine.
		machineID = s.sessionMachine(r.Context(), agentSession)
	}
	if machineID == "" {
		machines, err := s.store.ListMachines(r.Context())
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return
		}
		for _, m := range machines {
			if m.Status == "online" {
				machineID = m.ID
				break
			}
		}
	}
	if machineID == "" {
		writeErr(w, http.StatusUnprocessableEntity, "E_MACHINE", "no online execution machine")
		return
	}
	if m, err := s.store.GetMachine(r.Context(), machineID); err != nil || m == nil {
		writeErr(w, http.StatusNotFound, "E_MACHINE", "machine not found")
		return
	} else if slices.Contains(m.Labels, TerminalOffLabel) {
		writeErr(w, http.StatusForbidden, "E_TERMINAL_OFF", "the owner of "+m.Name+" turned remote terminals off")
		return
	}
	shell := req.Shell
	cwd := req.Cwd
	if cwd == "" && agentSession != nil {
		cwd = s.sessionWorkdir(r.Context(), agentSession)
	}
	t := &domain.TerminalSession{
		WorkspaceID:    req.WorkspaceID,
		AgentSessionID: req.AgentSessionID,
		MachineID:      machineID,
		Shell:          shell,
		Cwd:            cwd,
		Name:           name,
		Cols:           req.Cols,
		Rows:           req.Rows,
		Status:         "pending",
	}
	if err := s.store.CreateTerminalSession(r.Context(), t); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

func (s *Server) getTerminalSession(w http.ResponseWriter, r *http.Request) {
	t, err := s.store.GetTerminalSession(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if t == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "terminal session not found")
		return
	}
	if !s.requireWorkspace(w, r, t.WorkspaceID) {
		return
	}
	if err := s.attachProgramStatus(r.Context(), t); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, t)
}

type terminalInputRequest struct {
	Data string `json:"data"`
}

type terminalResizeRequest struct {
	Cols int `json:"cols"`
	Rows int `json:"rows"`
}

// resizeTerminal sets the size of the terminal's screen to fit its viewer.
func (s *Server) resizeTerminal(w http.ResponseWriter, r *http.Request) {
	t, err := s.store.GetTerminalSession(r.Context(), chi.URLParam(r, "id"))
	if err != nil || t == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "terminal session not found")
		return
	}
	if !s.requireWorkspace(w, r, t.WorkspaceID) {
		return
	}
	var req terminalResizeRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if req.Cols < 2 || req.Cols > 500 || req.Rows < 1 || req.Rows > 200 {
		writeErr(w, http.StatusBadRequest, "E_SIZE", "cols must be 2-500 and rows 1-200")
		return
	}
	if !s.terminalHTTPAction(w, r, t.ID, terminalFrame{Type: "resize", Cols: req.Cols, Rows: req.Rows}) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"cols": req.Cols, "rows": req.Rows})
}

func (s *Server) terminalInput(w http.ResponseWriter, r *http.Request) {
	t, err := s.store.GetTerminalSession(r.Context(), chi.URLParam(r, "id"))
	if err != nil || t == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "terminal session not found")
		return
	}
	if !s.requireWorkspace(w, r, t.WorkspaceID) {
		return
	}
	if t.Status == "exited" || t.Status == "closed" {
		writeErr(w, http.StatusGone, "E_TERMINAL_DONE", "terminal session has ended")
		return
	}
	var req terminalInputRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if !s.terminalHTTPAction(w, r, t.ID, terminalFrame{Type: "input", Data: req.Data}) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "queued"})
}

func (s *Server) terminalHTTPAction(w http.ResponseWriter, r *http.Request, id string, f terminalFrame) bool {
	if err := s.terminalAction(r.Context(), id, nil, f); err != nil {
		if err == errTerminalViewer {
			writeErr(w, http.StatusConflict, "E_TERMINAL_VIEWER", err.Error())
		} else {
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		}
		return false
	}
	return true
}

func (s *Server) terminalOutput(w http.ResponseWriter, r *http.Request) {
	t, err := s.store.GetTerminalSession(r.Context(), chi.URLParam(r, "id"))
	if err != nil || t == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "terminal session not found")
		return
	}
	if !s.requireWorkspace(w, r, t.WorkspaceID) {
		return
	}
	after, _ := strconv.Atoi(r.URL.Query().Get("after"))
	events, err := s.store.TerminalOutputSince(r.Context(), t.ID, after)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if err := s.attachProgramStatus(r.Context(), t); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"terminal": t,
		"events":   events,
	})
}

func (s *Server) closeTerminalSession(w http.ResponseWriter, r *http.Request) {
	t, err := s.store.GetTerminalSession(r.Context(), chi.URLParam(r, "id"))
	if err != nil || t == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "terminal session not found")
		return
	}
	if !s.requireWorkspace(w, r, t.WorkspaceID) {
		return
	}
	if err := s.store.SetTerminalStatus(r.Context(), t.ID, "closed", t.ExitCode); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	s.programEnded(r.Context(), t.ID)
	s.closeTerminalAgent(t.ID)
	s.terminalChanged(r.Context(), t.ID)
	writeJSON(w, http.StatusOK, map[string]string{"status": "closed"})
}

// seenTerminalStatus clears what a person has now seen: finished and failed
// programs, which otherwise stay until the terminal closes.
func (s *Server) seenTerminalStatus(w http.ResponseWriter, r *http.Request) {
	t, err := s.store.GetTerminalSession(r.Context(), chi.URLParam(r, "id"))
	if err != nil || t == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "terminal session not found")
		return
	}
	if !s.requireWorkspace(w, r, t.WorkspaceID) {
		return
	}
	if err := s.store.ClearProgramStates(r.Context(), t.ID, domain.ProgramDone, domain.ProgramError); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	s.closeTerminalNotices(r.Context(), t.ID, domain.ProgramError)
	s.terminalChanged(r.Context(), t.ID)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) attachProgramStatus(ctx context.Context, terminals ...*domain.TerminalSession) error {
	ids := make([]string, len(terminals))
	for i, t := range terminals {
		ids[i] = t.ID
	}
	status, err := s.store.ProgramStatus(ctx, ids...)
	if err != nil {
		return err
	}
	archived := map[string]bool{}
	for _, t := range terminals {
		t.ProgramStatus = status[t.ID]
		if t.AgentSessionID != "" {
			if _, seen := archived[t.AgentSessionID]; !seen {
				archived[t.AgentSessionID] = s.sessionArchived(ctx, t.AgentSessionID)
			}
			t.SessionArchived = archived[t.AgentSessionID]
		}
	}
	return nil
}

// ---- agent daemon endpoints ----

func (s *Server) agentdTerminals(w http.ResponseWriter, r *http.Request) {
	machineID := r.URL.Query().Get("machineId")
	items, err := s.store.PendingTerminalSessions(r.Context(), machineID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	leases := make([]terminalLease, 0, len(items))
	for _, t := range items {
		leases = append(leases, leaseTerminal(t))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": leases})
}

func (s *Server) agentdTerminalInput(w http.ResponseWriter, r *http.Request) {
	t, err := s.store.GetTerminalSession(r.Context(), chi.URLParam(r, "id"))
	if err != nil || t == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "terminal session not found")
		return
	}
	if t.Status == "closed" {
		writeErr(w, http.StatusGone, "E_TERMINAL_DONE", "terminal session closed")
		return
	}
	if staleTerminal(r, t) {
		writeTerminalStale(w)
		return
	}
	inputs, err := s.store.TakeTerminalInputs(r.Context(), t.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if inputs == nil {
		inputs = []domain.TerminalInput{}
	}
	// The size rides along so a resize needs no channel of its own, and so
	// does an archived session's request to close its idle terminal, for an
	// agentd whose socket was down when it was archived.
	writeJSON(w, http.StatusOK, map[string]any{"inputs": inputs, "cols": t.Cols, "rows": t.Rows,
		"closeIfIdle": s.sessionArchived(r.Context(), t.AgentSessionID)})
}

type agentdTerminalOutputRequest struct {
	Data    string `json:"data"`
	Receipt string `json:"receipt,omitempty"`
}

func (s *Server) agentdTerminalOutput(w http.ResponseWriter, r *http.Request) {
	var req agentdTerminalOutputRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if !validTerminalReceipt(req.Receipt) {
		writeErr(w, http.StatusBadRequest, "E_BODY", "invalid terminal output receipt")
		return
	}
	if t, err := s.store.GetTerminalSession(r.Context(), chi.URLParam(r, "id")); err == nil && t != nil && staleTerminal(r, t) {
		writeTerminalStale(w)
		return
	}
	if req.Data != "" {
		if err := s.terminalOutputFrom(r.Context(), chi.URLParam(r, "id"), req.Data, req.Receipt); err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type agentdTerminalStateRequest struct {
	Status   string `json:"status"`
	ExitCode *int   `json:"exitCode"`
}

func (s *Server) agentdTerminalState(w http.ResponseWriter, r *http.Request) {
	var req agentdTerminalStateRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	status := strings.TrimSpace(req.Status)
	if status == "" {
		status = "running"
	}
	start, ok := terminalStart(w, r)
	if !ok {
		return
	}
	current, err := s.store.ReportTerminalStatus(r.Context(), chi.URLParam(r, "id"), start, status, req.ExitCode)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if !current {
		writeTerminalStale(w)
		return
	}
	if status != "running" {
		s.programEnded(r.Context(), chi.URLParam(r, "id"))
	}
	s.terminalChanged(r.Context(), chi.URLParam(r, "id"))
	writeJSON(w, http.StatusOK, map[string]string{"status": status})
}

type agentdTerminalStatusRequest struct {
	Events []termstatus.Event `json:"events"`
}

// agentdTerminalStatus applies what programs in a terminal reported about
// themselves (OSC 7501), in order. A new prompt means the program before it
// is gone, so its working and blocked records go.
func (s *Server) agentdTerminalStatus(w http.ResponseWriter, r *http.Request) {
	var req agentdTerminalStatusRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	ctx := r.Context()
	t, err := s.store.GetTerminalSession(ctx, chi.URLParam(r, "id"))
	if err != nil || t == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "terminal session not found")
		return
	}
	if staleTerminal(r, t) {
		writeTerminalStale(w)
		return
	}
	for _, e := range req.Events {
		if e.Prompt {
			s.programEnded(ctx, t.ID)
			continue
		}
		if e.Report == nil || !termstatus.Valid(*e.Report) {
			continue // the daemon checked it already; a bad one is not worth failing the rest
		}
		prev, err := s.store.SetProgramStatus(ctx, t.ID, *e.Report)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return
		}
		s.noticeProgramStatus(ctx, t, *e.Report, prev)
	}
	s.terminalChanged(ctx, t.ID)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// programEnded drops the records of a program that is no longer running.
func (s *Server) programEnded(ctx context.Context, terminalID string) {
	if err := s.store.ClearProgramStates(ctx, terminalID, domain.ProgramWorking, domain.ProgramBlocked); err != nil {
		s.log.Warn("clear terminal program status", "terminal", terminalID, "err", err)
	}
	s.closeTerminalNotices(ctx, terminalID, domain.ProgramBlocked)
}

func terminalNoticeKey(terminalID, recordID, state string) string {
	return "terminal:" + state + ":" + terminalID + "/" + recordID
}

// noticeProgramStatus tells people when a program starts waiting on them or
// fails. The dedupe key folds repeats while the notice is unread, and the
// notice closes when the program moves on, so the next wait tells again.
func (s *Server) noticeProgramStatus(ctx context.Context, t *domain.TerminalSession, r domain.ProgramStatus, prev string) {
	if prev == domain.ProgramBlocked && r.State != domain.ProgramBlocked {
		if err := s.store.CloseNotification(ctx, terminalNoticeKey(t.ID, r.ID, domain.ProgramBlocked)); err != nil {
			s.log.Warn("close terminal notice", "terminal", t.ID, "err", err)
		}
	}
	if r.State == prev || (r.State != domain.ProgramBlocked && r.State != domain.ProgramError) {
		return
	}
	what := r.App
	if what == "" {
		what = t.Shell
	}
	detail := r.Msg
	if detail == "" {
		detail = r.Title
	}
	// Straight to the terminal: Direct lists terminals not tied to a session.
	link := "/conversations?terminal=" + t.ID
	if t.AgentSessionID != "" {
		link = "/sessions?scope=all&session=" + t.AgentSessionID
	}
	title, typ, chat := what, "terminal.blocked", "A program in a terminal is waiting for you: "+what
	if r.State == domain.ProgramError {
		typ, chat = noticeTerminalError, "A program in a terminal failed: "+what
	}
	if detail != "" {
		title += " · " + truncate(detail, 80)
		chat += "\n> " + truncate(detail, 300)
	}
	s.openAttention(ctx, &domain.Notification{
		WorkspaceID: t.WorkspaceID, Type: typ, Title: title, Body: detail, Link: link,
		DedupeKey: terminalNoticeKey(t.ID, r.ID, r.State),
	}, chat+"\n"+s.cfg.ExternalURL()+link)
}

// closeTerminalNotices closes a terminal's open notices of one state.
func (s *Server) closeTerminalNotices(ctx context.Context, terminalID, state string) {
	if err := s.store.CloseNotificationsWithPrefix(ctx, "terminal:"+state+":"+terminalID+"/"); err != nil {
		s.log.Warn("close terminal notices", "terminal", terminalID, "err", err)
	}
}

// sessionWorkdir is where the session's agent works: its persistent
// worktree, or else the directory its latest run reported. A session without
// a repository has no worktree of its own, but its runs still report the
// project directory they ran in.
// TerminalOffLabel is set by a host whose owner refuses remote shells.
const TerminalOffLabel = "terminal=off"

// sessionMachine is the machine that ran the session's work.
func (s *Server) sessionMachine(ctx context.Context, sess *domain.AgentSession) string {
	runIDs := []string{sess.LastRunID}
	if sess.WorktreeID != "" {
		if wt, err := s.store.GetWorktree(ctx, sess.WorktreeID); err == nil && wt != nil {
			runIDs = append([]string{wt.RunID}, runIDs...)
		}
	}
	for _, id := range runIDs {
		if id == "" {
			continue
		}
		if run, err := s.store.GetRun(ctx, id); err == nil && run != nil && run.MachineID != "" {
			return run.MachineID
		}
	}
	return ""
}

func (s *Server) sessionWorkdir(ctx context.Context, sess *domain.AgentSession) string {
	if sess.WorktreeID != "" {
		if wt, err := s.store.GetWorktree(ctx, sess.WorktreeID); err == nil && wt != nil && wt.Path != "" {
			return wt.Path
		}
	}
	if sess.LastRunID != "" {
		if wt, err := s.store.GetWorktreeByRun(ctx, sess.LastRunID); err == nil && wt != nil {
			return wt.Path
		}
	}
	return ""
}
