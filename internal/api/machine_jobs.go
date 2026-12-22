package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/store"
)

// registryIDPattern limits registry ids and versions to safe path segments;
// the host uses them to build directories under its ACP home.
var registryIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

// ACPInstallPayload is the payload of acp-install and acp-uninstall jobs.
type ACPInstallPayload struct {
	RegistryID string `json:"registryId"`
	// Version selects one install to remove; empty removes every version.
	Version string `json:"version,omitempty"`
}

// MachineJobResult is what a host reports when a job finishes. Runtime
// fields carry the host's detection after the job, so the UI updates without
// waiting for the next heartbeat.
type MachineJobResult struct {
	Status         string                 `json:"status"`
	Error          string                 `json:"error,omitempty"`
	Result         json.RawMessage        `json:"result,omitempty"`
	Runtimes       map[string]string      `json:"runtimes,omitempty"`
	RuntimeDetails []domain.RuntimeStatus `json:"runtimeDetails,omitempty"`
	Agents         []string               `json:"agents,omitempty"`
}

func (s *Server) requestRuntimeCheck(w http.ResponseWriter, r *http.Request) {
	s.queueMachineJob(w, r, domain.MachineJobRuntimeCheck, struct{}{})
}

func (s *Server) requestACPInstall(w http.ResponseWriter, r *http.Request) {
	var req ACPInstallPayload
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if !registryIDPattern.MatchString(req.RegistryID) {
		writeErr(w, http.StatusBadRequest, "E_REGISTRY_ID", "registryId is required")
		return
	}
	s.queueMachineJob(w, r, domain.MachineJobACPInstall, ACPInstallPayload{RegistryID: req.RegistryID})
}

func (s *Server) requestACPUninstall(w http.ResponseWriter, r *http.Request) {
	req := ACPInstallPayload{RegistryID: r.URL.Query().Get("registryId"), Version: r.URL.Query().Get("version")}
	if !registryIDPattern.MatchString(req.RegistryID) {
		writeErr(w, http.StatusBadRequest, "E_REGISTRY_ID", "registryId is required")
		return
	}
	if req.Version != "" && !registryIDPattern.MatchString(req.Version) {
		writeErr(w, http.StatusBadRequest, "E_VERSION", "invalid version")
		return
	}
	s.queueMachineJob(w, r, domain.MachineJobACPUninstall, req)
}

// AgentdUpgradePayload tells a host which agentd release to replace itself with.
type AgentdUpgradePayload struct {
	Version    string `json:"version"`
	ReleaseURL string `json:"releaseUrl"`
}

// requestAgentdUpgrade asks a host to install the agentd release matching
// this plane. Only agentd the installer set up can replace itself; the
// desktop app ships its own and updates with the app.
func (s *Server) requestAgentdUpgrade(w http.ResponseWriter, r *http.Request) {
	installer := installerFor(s.cfg.AgentdReleaseURL, Version)
	if installer.Version == "" {
		writeErr(w, http.StatusConflict, "E_NO_RELEASE", "this plane is a development build with no agentd release; run the connect command on that machine")
		return
	}
	machine, err := s.store.GetMachine(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if machine == nil {
		writeErr(w, http.StatusNotFound, "E_MACHINE", "machine not found")
		return
	}
	if slices.Contains(machine.Labels, "desktop") {
		writeErr(w, http.StatusConflict, "E_DESKTOP_AGENTD", "agentd on "+machine.Name+" comes with the desktop app; update the app there")
		return
	}
	if n, err := s.store.CountActiveRunsOnMachine(r.Context(), machine.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	} else if n > 0 {
		writeErr(w, http.StatusConflict, "E_MACHINE_BUSY", fmt.Sprintf("%s is running %d runs; upgrade it when they finish", machine.Name, n))
		return
	}
	releaseURL := installer.ReleaseURL
	if releaseURL == "" {
		releaseURL = defaultAgentdReleaseURL
	}
	s.queueMachineJob(w, r, domain.MachineJobAgentdUpgrade, AgentdUpgradePayload{Version: installer.Version, ReleaseURL: releaseURL})
}

// queueMachineJob queues work for an online host. Offline hosts are rejected
// so the UI does not wait on a job nobody will pick up.
func (s *Server) queueMachineJob(w http.ResponseWriter, r *http.Request, kind string, payload any) {
	machine, err := s.store.GetMachine(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if machine == nil {
		writeErr(w, http.StatusNotFound, "E_MACHINE", "machine not found")
		return
	}
	if machine.Status != "online" {
		writeErr(w, http.StatusConflict, "E_MACHINE_OFFLINE", "machine is not online")
		return
	}
	job, err := s.createMachineJob(r.Context(), machine.ID, kind, payload)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

func (s *Server) getMachineJob(w http.ResponseWriter, r *http.Request) {
	job, err := s.store.GetMachineJob(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if job == nil {
		writeErr(w, http.StatusNotFound, "E_JOB", "machine job not found")
		return
	}
	writeJSON(w, http.StatusOK, job)
}

// agentdMachineJobs hands a host its pending jobs. With ?wait=<seconds> it
// holds the request until a job arrives, so jobs such as a folder listing
// reach the host at once instead of on its next poll.
func (s *Server) agentdMachineJobs(w http.ResponseWriter, r *http.Request) {
	machineID := chi.URLParam(r, "machineId")
	wait, _ := strconv.Atoi(r.URL.Query().Get("wait"))
	wait = min(max(wait, 0), 30)
	deadline := time.After(time.Duration(wait) * time.Second)
	for {
		wake := s.jobWake.channel(machineID)
		jobs, err := s.store.ClaimMachineJobs(r.Context(), machineID, 5)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return
		}
		jobs = append(jobs, s.changes.claim(machineID)...)
		if len(jobs) > 0 || wait == 0 {
			writeJSON(w, http.StatusOK, map[string]any{"items": jobs})
			return
		}
		select {
		case <-wake:
		case <-deadline:
			wait = 0
		case <-r.Context().Done():
			return
		}
	}
}

// createMachineJob queues a job and wakes the host if it is waiting.
func (s *Server) createMachineJob(ctx context.Context, machineID, kind string, payload any) (*domain.MachineJob, error) {
	job, err := s.store.CreateMachineJob(ctx, machineID, kind, payload)
	if err == nil {
		s.jobWake.notify(machineID)
	}
	return job, err
}

// awaitMachineJob waits for a host to finish a job.
func (s *Server) awaitMachineJob(ctx context.Context, jobID string, timeout time.Duration) (*domain.MachineJob, error) {
	deadline := time.Now().Add(timeout)
	for {
		job, err := s.store.GetMachineJob(ctx, jobID)
		if err != nil {
			return nil, err
		}
		if job != nil && (job.Status == "done" || job.Status == "failed") {
			return job, nil
		}
		if time.Now().After(deadline) {
			return nil, errors.New("the machine did not answer in time")
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
	}
}

// jobWake lets a waiting host learn of a new job without polling.
type jobWake struct {
	mu sync.Mutex
	ch map[string]chan struct{}
}

func (j *jobWake) channel(machineID string) <-chan struct{} {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.ch == nil {
		j.ch = map[string]chan struct{}{}
	}
	c := j.ch[machineID]
	if c == nil {
		c = make(chan struct{})
		j.ch[machineID] = c
	}
	return c
}

func (j *jobWake) notify(machineID string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if c := j.ch[machineID]; c != nil {
		close(c)
		delete(j.ch, machineID)
	}
}

func (s *Server) agentdMachineJobResult(w http.ResponseWriter, r *http.Request) {
	machineID := chi.URLParam(r, "machineId")
	var req MachineJobResult
	// Answers to viewers' requests carry file previews and patches and are
	// never stored, so they may be larger than a stored job's result.
	limit := int64(1 << 20)
	if strings.HasPrefix(chi.URLParam(r, "id"), "chg_") {
		limit = 16 << 20
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if req.Status != "done" && req.Status != "failed" {
		writeErr(w, http.StatusBadRequest, "E_STATUS", "status must be done or failed")
		return
	}
	if id := chi.URLParam(r, "id"); strings.HasPrefix(id, "chg_") {
		if !s.changes.finish(id, machineID, req) {
			writeErr(w, http.StatusNotFound, "E_JOB", "no pending changes request")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": req.Status})
		return
	}
	err := s.store.FinishMachineJob(r.Context(), chi.URLParam(r, "id"), machineID, req.Status, req.Result, req.Error)
	if errors.Is(err, sql.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "E_JOB", "no running job with this id for this machine")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if req.RuntimeDetails != nil {
		if err := s.store.SetMachineRuntimes(r.Context(), machineID, req.Runtimes, req.RuntimeDetails, req.Agents); err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": req.Status})
}

// deleteMachine removes an offline host. Online hosts would re-register on
// their next heartbeat, and hosts with agents or connections would strand
// them, so both are refused.
func (s *Server) deleteMachine(w http.ResponseWriter, r *http.Request) {
	machine, err := s.store.GetMachine(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if machine == nil {
		writeErr(w, http.StatusNotFound, "E_MACHINE", "machine not found")
		return
	}
	if machine.Status == "online" {
		writeErr(w, http.StatusConflict, "E_MACHINE_ONLINE", "only offline machines can be deleted")
		return
	}
	err = s.store.DeleteMachine(r.Context(), machine.ID)
	if errors.Is(err, store.ErrMachineInUse) {
		writeErr(w, http.StatusConflict, "E_MACHINE_IN_USE", "move this machine's agents to another host first")
		return
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
