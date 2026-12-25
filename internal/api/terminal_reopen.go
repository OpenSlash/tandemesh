package api

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// reopenedMark follows what a terminal printed before it was opened again.
// It first undoes what a program that was cut off may have left on: the
// alternate screen, mouse and paste reporting, a hidden cursor, a scroll
// region, colours.
const reopenedMark = "\x1b[?1049l\x1b[?1000l\x1b[?1002l\x1b[?1003l\x1b[?1004l\x1b[?1006l\x1b[?2004l\x1b[?2026l\x1b[?1l\x1b>\x1b[<u" +
	"\x1b[r\x1b[?25h\x1b[0m\x1b[999;1H\r\n\x1b[2m[Tandemesh: terminal reopened]\x1b[0m\r\n"

type reopenTerminalRequest struct {
	Cols int `json:"cols"`
	Rows int `json:"rows"`
}

// reopenTerminal starts a new shell in an ended terminal, below what it
// printed before. An agent CLI that ran in it continues its conversation.
func (s *Server) reopenTerminal(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	t, err := s.store.GetTerminalSession(ctx, chi.URLParam(r, "id"))
	if err != nil || t == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "terminal session not found")
		return
	}
	if !s.requireWorkspace(w, r, t.WorkspaceID) {
		return
	}
	if t.Status != "exited" && t.Status != "closed" {
		writeErr(w, http.StatusConflict, "E_TERMINAL_OPEN", "the terminal has not ended")
		return
	}
	var req reopenTerminalRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	m, err := s.store.GetMachine(ctx, t.MachineID)
	if err != nil || m == nil {
		writeErr(w, http.StatusNotFound, "E_MACHINE", "machine not found")
		return
	}
	if slices.Contains(m.Labels, TerminalOffLabel) {
		writeErr(w, http.StatusForbidden, "E_TERMINAL_OFF", "the owner of "+m.Name+" turned remote terminals off")
		return
	}
	if req.Cols < 2 || req.Cols > 500 || req.Rows < 1 || req.Rows > 200 {
		req.Cols, req.Rows = t.Cols, t.Rows
	}
	cwd := t.Cwd
	if t.CLI != nil && t.CLI.Cwd != "" {
		// Where the agent worked: Claude Code finds a conversation only from there.
		cwd = t.CLI.Cwd
	}
	ok, err := s.reopen(ctx, t.ID, cwd, req.Cols, req.Rows)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if !ok {
		writeErr(w, http.StatusConflict, "E_TERMINAL_OPEN", "the terminal has not ended")
		return
	}
	s.terminalChanged(ctx, t.ID)
	if t, err = s.store.GetTerminalSession(ctx, t.ID); err != nil || t == nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", "read the reopened terminal")
		return
	}
	writeJSON(w, http.StatusOK, t)
}

// reopen holds the terminal's input and output while it changes hands: the
// keyboard and the machine's socket belonged to the shell before.
func (s *Server) reopen(ctx context.Context, id, cwd string, cols, rows int) (bool, error) {
	room, unlock := s.terms.lockInput(id)
	defer unlock()
	room.outputMu.Lock()
	defer room.outputMu.Unlock()
	seq, ok, err := s.store.ReopenTerminalSession(ctx, id, cwd, cols, rows, reopenedMark)
	if err != nil || !ok {
		return false, err
	}
	s.terms.toViewers(id, terminalFrame{Type: "output", Seq: seq, Data: reopenedMark})
	room.grant(nil)
	s.terms.mu.Lock()
	defer s.terms.mu.Unlock()
	if room.agent != nil {
		room.agent.stop()
		room.agent = nil
	}
	return true, nil
}

// terminalStart is which start of the terminal a machine speaks of; nil from
// an agentd that does not know of them.
func terminalStart(w http.ResponseWriter, r *http.Request) (*int, bool) {
	raw := r.URL.Query().Get("starts")
	if raw == "" {
		return nil, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "E_STARTS", "starts must be a number")
		return nil, false
	}
	return &n, true
}

// staleTerminal: the request is about a shell from before the terminal was
// reopened. Without a start it can only be told until the new one runs.
func staleTerminal(r *http.Request, t *domain.TerminalSession) bool {
	raw := r.URL.Query().Get("starts")
	if raw == "" {
		return t.Starts > 0 && t.Status == "pending"
	}
	return raw != strconv.Itoa(t.Starts)
}

// writeTerminalStale has the machine end that shell.
func writeTerminalStale(w http.ResponseWriter) {
	writeErr(w, http.StatusGone, "E_TERMINAL_DONE", "the terminal was reopened with another shell")
}

// terminalLease is a terminal for its machine to start.
type terminalLease struct {
	*domain.TerminalSession
	// Starts tells one start of the terminal from the next.
	Starts int `json:"starts"`
	// Run is typed at the first prompt.
	Run string `json:"run,omitempty"`
}

// leaseTerminal gives a reopened terminal a shell, and in it the agent CLI
// that ran there. A command it was first opened on, with whatever options,
// is not run again.
func leaseTerminal(t *domain.TerminalSession) terminalLease {
	lease := terminalLease{TerminalSession: t, Starts: t.Starts}
	if t.Starts == 0 {
		return lease
	}
	command := ""
	if t.CLI != nil {
		command = cliCommand(t.CLI)
	}
	if plainShell(t.Shell) {
		lease.Run = command
		return lease
	}
	own := *t
	own.Shell = command
	lease.TerminalSession = &own
	return lease
}

func plainShell(command string) bool {
	fields := strings.Fields(command)
	if len(fields) == 0 {
		return true
	}
	name := strings.ToLower(fields[0][strings.LastIndexAny(fields[0], `/\`)+1:])
	return len(fields) == 1 && slices.Contains([]string{"sh", "bash", "zsh", "fish", "dash", "ksh", "nu", "cmd", "pwsh", "powershell"},
		strings.TrimSuffix(name, ".exe"))
}

// cliCommand continues what an agent CLI had open, or has the person pick
// where that is not known.
func cliCommand(cli *domain.TerminalCLI) string {
	if cli.Pick {
		return map[string]string{"codex": "codex resume", "claude": "claude --resume"}[cli.Agent]
	}
	return terminalResumeCommand(&domain.AgentSession{Backend: cli.Agent, BackendSessionID: cli.SessionID})
}

type agentdTerminalCLIRequest struct {
	CLI *domain.TerminalCLI `json:"cli"`
}

// agentdTerminalCLI records the agent CLI running in a terminal; null when
// there is none any more.
func (s *Server) agentdTerminalCLI(w http.ResponseWriter, r *http.Request) {
	var req agentdTerminalCLIRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	// Both end up in a command line.
	if cli := req.CLI; cli != nil && (cli.Agent != "codex" && cli.Agent != "claude" ||
		cli.SessionID != "" && !domain.ValidCLISession(cli.SessionID) || len(cli.Cwd) > 4096) {
		writeErr(w, http.StatusBadRequest, "E_CLI", "not an agent CLI this plane can resume")
		return
	}
	start, ok := terminalStart(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	current, err := s.store.SetTerminalCLI(r.Context(), id, start, req.CLI)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if !current {
		writeErr(w, http.StatusConflict, "E_TERMINAL_STATE", "this shell of the terminal does not run")
		return
	}
	s.terminalChanged(r.Context(), id)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
