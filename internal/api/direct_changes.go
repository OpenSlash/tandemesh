package api

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func (s *Server) conversationChanges(w http.ResponseWriter, r *http.Request) {
	c, err := s.store.GetConversation(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if c == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "conversation not found")
		return
	}
	s.directChanges(w, r, c.WorkspaceID, c.MachineID, c.CWD, false)
}

func (s *Server) terminalChanges(w http.ResponseWriter, r *http.Request) {
	t, err := s.store.GetTerminalSession(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if t == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "terminal not found")
		return
	}
	s.directChanges(w, r, t.WorkspaceID, t.MachineID, t.Cwd, true)
}

func (s *Server) directChanges(w http.ResponseWriter, r *http.Request, workspace, machineID, cwd string, terminal bool) {
	w.Header().Set("Cache-Control", "no-store")
	if !s.requireWorkspace(w, r, workspace) {
		return
	}
	machine, err := s.store.GetMachine(r.Context(), machineID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if machine == nil || machine.Status != "online" {
		writeErr(w, http.StatusConflict, "E_MACHINE_OFFLINE", "the machine is not online")
		return
	}
	if terminal && slices.Contains(machine.Labels, TerminalOffLabel) {
		writeErr(w, http.StatusForbidden, "E_TERMINAL_OFF", "remote terminals disabled")
		return
	}
	file := r.URL.Query().Get("file")
	if len(file) > 8192 || strings.ContainsRune(file, 0) {
		writeErr(w, http.StatusBadRequest, "E_PATH", "invalid file")
		return
	}
	result, ok := s.askMachine(w, r, machineID, domain.MachineJobDirectChanges, domain.DirectChangesRequest{CWD: cwd, File: file}, "upgrade agentd to view changes", "E_GIT")
	if ok {
		writeJSON(w, http.StatusOK, result)
	}
}

// askMachine runs a short request on an online machine and waits for its
// answer, writing any failure to w. The request is never stored, so source
// a machine sends back never lands in machine_jobs.
func (s *Server) askMachine(w http.ResponseWriter, r *http.Request, machineID, kind string, request any, outdated, failed string) (json.RawMessage, bool) {
	payload, err := json.Marshal(request)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_BODY", err.Error())
		return nil, false
	}
	job := domain.MachineJob{ID: "chg_" + ulid.Make().String(), Kind: kind, MachineID: machineID, Payload: payload, Status: "running", RequestedAt: time.Now()}
	reply := s.changes.add(job)
	if reply == nil {
		writeErr(w, http.StatusTooManyRequests, "E_BUSY", "too many requests to this machine")
		return nil, false
	}
	defer s.changes.remove(job.ID)
	s.jobWake.notify(machineID)
	select {
	case <-r.Context().Done():
		return nil, false
	case <-time.After(15 * time.Second):
		writeErr(w, http.StatusGatewayTimeout, "E_MACHINE", "the machine did not answer in time")
		return nil, false
	case result := <-reply:
		if result.Status == "failed" {
			if strings.Contains(result.Error, "unknown machine job kind") {
				writeErr(w, http.StatusConflict, "E_AGENTD_OUTDATED", outdated)
				return nil, false
			}
			writeErr(w, http.StatusUnprocessableEntity, failed, result.Error)
			return nil, false
		}
		return result.Result, true
	}
}

// Reuse agentd's long poll but never store source patches in machine_jobs.
// Pending requests (including claimed ones) live only as long as the viewer.
type changeRequests struct {
	mu     sync.Mutex
	active map[string]*changeRequest
}

type changeRequest struct {
	job     domain.MachineJob
	claimed bool
	reply   chan MachineJobResult
}

func (q *changeRequests) add(job domain.MachineJob) <-chan MachineJobResult {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.active == nil {
		q.active = make(map[string]*changeRequest)
	}
	count := 0
	for _, r := range q.active {
		if r.job.MachineID == job.MachineID {
			count++
		}
	}
	if count >= 4 {
		return nil
	}
	reply := make(chan MachineJobResult, 1)
	q.active[job.ID] = &changeRequest{job: job, reply: reply}
	return reply
}

func (q *changeRequests) remove(id string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	delete(q.active, id)
}

func (q *changeRequests) claim(machine string) []*domain.MachineJob {
	q.mu.Lock()
	defer q.mu.Unlock()
	var jobs []*domain.MachineJob
	for _, r := range q.active {
		if r.job.MachineID == machine && !r.claimed {
			r.claimed = true
			jobs = append(jobs, &r.job)
		}
	}
	return jobs
}

func (q *changeRequests) finish(id, machine string, result MachineJobResult) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	r := q.active[id]
	if r == nil || !r.claimed || r.job.MachineID != machine {
		return false
	}
	delete(q.active, id)
	r.reply <- result
	return true
}
