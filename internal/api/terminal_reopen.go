package api

import (
	"net/http"
	"slices"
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
	// Written before a machine can see the terminal, so the new shell's
	// output follows it.
	if err := s.terminalOutputFrom(ctx, t.ID, reopenedMark, ""); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	ok, err := s.store.ReopenTerminalSession(ctx, t.ID, cwd, req.Cols, req.Rows)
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

// terminalLease is a terminal for its machine to start.
type terminalLease struct {
	*domain.TerminalSession
	// Starts tells one start of the terminal from the next.
	Starts int `json:"starts"`
	// Run is typed at the first prompt.
	Run string `json:"run,omitempty"`
}

func leaseTerminal(t *domain.TerminalSession) terminalLease {
	lease := terminalLease{TerminalSession: t, Starts: t.Starts}
	if t.Starts == 0 || t.CLI == nil {
		return lease
	}
	command := cliCommand(t.CLI)
	// A terminal opened on the CLI itself has no shell to type into.
	if first, _, _ := strings.Cut(strings.TrimSpace(t.Shell), " "); first == t.CLI.Agent {
		own := *t
		own.Shell = command
		lease.TerminalSession = &own
		return lease
	}
	lease.Run = command
	return lease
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
	id := chi.URLParam(r, "id")
	if err := s.store.SetTerminalCLI(r.Context(), id, req.CLI); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	s.terminalChanged(r.Context(), id)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
