package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/OpenSlash/tandemesh/internal/agent"
	"github.com/OpenSlash/tandemesh/internal/dirlist"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/gitops"
	"github.com/OpenSlash/tandemesh/internal/ports"
)

type machineJob struct {
	ID      string          `json:"id"`
	Kind    string          `json:"kind"`
	Payload json.RawMessage `json:"payload"`
}

type acpInstallPayload struct {
	RegistryID string `json:"registryId"`
	Version    string `json:"version,omitempty"`
}

// machineJobLoop runs plane-queued jobs. Installs and checks run one at a
// time, since both rewrite the host's runtime table; folder listings and live
// sessions run alongside, so a long install never holds up a click. The plane
// holds each poll open until a job arrives.
// machineJobLoop runs plane-requested jobs. restart stops agentd, after
// its runs drain, so it can start again as the upgraded binary.
func machineJobLoop(ctx context.Context, c *http.Client, plane, machineID string, host *runtimeHost, lives *liveHosts, restart func(), log *slog.Logger) {
	for ctx.Err() == nil {
		started := time.Now()
		jobs, err := claimMachineJobs(ctx, c, plane, machineID)
		if err != nil || (len(jobs) == 0 && time.Since(started) < time.Second) {
			// An error, or a plane too old to hold the poll: do not spin.
			select {
			case <-ctx.Done():
				return
			case <-time.After(3 * time.Second):
			}
			continue
		}
		for _, job := range jobs {
			if concurrentJob(job.Kind) {
				go func() {
					result, err := runMachineJob(ctx, job, host, lives)
					finishMachineJob(ctx, c, plane, machineID, job, result, err, host, log)
				}()
				continue
			}
			result, err := runMachineJob(ctx, job, host, lives)
			finishMachineJob(ctx, c, plane, machineID, job, result, err, host, log)
			// Restart only after the plane has the result: the new agentd
			// registers again and reports its version.
			if up, ok := result.(upgradeResult); ok && err == nil && up.Restart {
				log.Info("agentd upgraded; stopping to restart", "from", up.From, "to", up.To)
				restart()
				return
			}
		}
	}
}

func claimMachineJobs(ctx context.Context, c *http.Client, plane, machineID string) ([]machineJob, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, plane+"/api/v1/agentd/machine-jobs/"+machineID+"?wait=25", nil)
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("claim machine jobs: %s", resp.Status)
	}
	var body struct {
		Items []machineJob `json:"items"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, err
	}
	return body.Items, nil
}

func concurrentJob(kind string) bool {
	switch kind {
	case domain.MachineJobDirectWorktree, domain.MachineJobDirectChanges, domain.MachineJobDirectFiles, domain.MachineJobListDirs, domain.MachineJobListPorts, domain.MachineJobPreviewOpen, domain.MachineJobLiveStart, domain.MachineJobLiveStartIsolated, domain.MachineJobLiveStop:
		return true
	}
	return false
}

func runMachineJob(ctx context.Context, job machineJob, host *runtimeHost, lives *liveHosts) (any, error) {
	switch job.Kind {
	case domain.MachineJobRuntimeCheck:
		host.refresh(ctx)
		return nil, nil
	case domain.MachineJobACPInstall:
		var payload acpInstallPayload
		if err := json.Unmarshal(job.Payload, &payload); err != nil {
			return nil, fmt.Errorf("decode install payload: %w", err)
		}
		install, err := agent.InstallACP(ctx, payload.RegistryID, host.acpHome)
		host.refresh(ctx)
		return install, err
	case domain.MachineJobACPUninstall:
		var payload acpInstallPayload
		if err := json.Unmarshal(job.Payload, &payload); err != nil {
			return nil, fmt.Errorf("decode uninstall payload: %w", err)
		}
		err := uninstallACP(payload, host.acpHome)
		host.refresh(ctx)
		return nil, err
	case domain.MachineJobAgentdUpgrade:
		return runUpgrade(ctx, job.Payload)
	case domain.MachineJobLiveStart:
		return nil, lives.start(ctx, job.Payload)
	case domain.MachineJobLiveStartIsolated:
		return lives.startIsolated(ctx, job.Payload)
	case domain.MachineJobLiveStop:
		return nil, lives.stop(job.Payload)
	case domain.MachineJobDirectWorktree:
		var req domain.DirectWorktreeRequest
		if err := json.Unmarshal(job.Payload, &req); err != nil {
			return nil, fmt.Errorf("decode direct worktree: %w", err)
		}
		if !req.Deadline.After(time.Now()) {
			return nil, fmt.Errorf("worktree request expired")
		}
		ctx, cancel := context.WithDeadline(ctx, req.Deadline)
		defer cancel()
		svc := gitops.New()
		if host.gitPath != "" {
			svc.Git = host.gitPath
		}
		cwd, err := svc.DirectWorktree(ctx, req.CWD)
		if err != nil {
			return nil, fmt.Errorf("prepare direct worktree: %w", err)
		}
		return domain.DirectWorktreeResult{CWD: cwd}, nil
	case domain.MachineJobDirectChanges:
		var req domain.DirectChangesRequest
		if err := json.Unmarshal(job.Payload, &req); err != nil {
			return nil, fmt.Errorf("decode direct changes: %w", err)
		}
		svc := gitops.New()
		if host.gitPath != "" {
			svc.Git = host.gitPath
		}
		return svc.FolderChanges(ctx, req.CWD, req.File)
	case domain.MachineJobDirectFiles:
		var req domain.DirectFilesRequest
		if err := json.Unmarshal(job.Payload, &req); err != nil {
			return nil, fmt.Errorf("decode direct files: %w", err)
		}
		if req.Read {
			return dirlist.ReadText(req.CWD, req.Path, dirlist.MaxText)
		}
		return dirlist.Browse(req.CWD, req.Path)
	case domain.MachineJobListPorts:
		var req domain.ListPortsRequest
		if err := json.Unmarshal(job.Payload, &req); err != nil {
			return nil, fmt.Errorf("decode list-ports: %w", err)
		}
		items, err := ports.List(ctx, req.CWD)
		return domain.PortList{Items: items}, err
	case domain.MachineJobPreviewOpen:
		return nil, host.previews.start(ctx, job.Payload)
	case domain.MachineJobListDirs:
		var req domain.ListDirs
		if err := json.Unmarshal(job.Payload, &req); err != nil {
			return nil, fmt.Errorf("decode list-dirs payload: %w", err)
		}
		return dirlist.List(req.Path)
	}
	return nil, fmt.Errorf("unknown machine job kind %q", job.Kind)
}

// uninstallACP removes one version, or every installed version when the
// payload names none.
func uninstallACP(payload acpInstallPayload, home string) error {
	if payload.Version != "" {
		return agent.UninstallACP(payload.RegistryID, payload.Version, home)
	}
	installs, err := agent.ListACPInstalls(home)
	if err != nil {
		return err
	}
	removed := 0
	for _, install := range installs {
		if install.ID != payload.RegistryID {
			continue
		}
		if err := agent.UninstallACP(install.ID, install.Version, home); err != nil {
			return err
		}
		removed++
	}
	if removed == 0 {
		return fmt.Errorf("registry agent %q is not installed", payload.RegistryID)
	}
	return nil
}

// How often a job's result is sent before giving up.
const jobReportTries = 5

var jobReportPause = 2 * time.Second

func finishMachineJob(ctx context.Context, c *http.Client, plane, machineID string, job machineJob, result any, jobErr error, host *runtimeHost, log *slog.Logger) {
	body := make(map[string]any)
	if job.Kind != domain.MachineJobDirectChanges && job.Kind != domain.MachineJobDirectWorktree {
		body = host.report()
	}
	body["status"] = "done"
	if jobErr != nil {
		body["status"] = "failed"
		body["error"] = jobErr.Error()
	}
	if result != nil {
		body["result"] = result
	}
	raw, _ := json.Marshal(body)
	url := fmt.Sprintf("%s/api/v1/agentd/machine-jobs/%s/%s", plane, machineID, job.ID)
	// The plane may wait for this answer, and asks for it only once.
	var resp *http.Response
	for try := 1; ; try++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
		if err == nil {
			req.Header.Set("Content-Type", "application/json")
			resp, err = c.Do(req)
		}
		if err == nil && resp.StatusCode >= http.StatusInternalServerError {
			resp.Body.Close()
			err = fmt.Errorf("the plane answered %s", resp.Status)
		}
		if err == nil {
			break
		}
		log.Warn("report machine job", "job", job.ID, "try", try, "err", err)
		if try == jobReportTries {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(jobReportPause):
		}
	}
	// The body only echoes the status; drain it so the connection is reused.
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	log.Info("machine job finished", "job", job.ID, "kind", job.Kind, "status", body["status"])
}
