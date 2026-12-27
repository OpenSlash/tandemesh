package main

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/OpenSlash/tandemesh/internal/agent"
	"github.com/OpenSlash/tandemesh/internal/domain"
)

// runtimeHost owns what this machine can run. Detection runs at startup and
// again when the plane asks for a check or after an ACP install; there is no
// background polling.
type runtimeHost struct {
	gitPath     string
	acpHome     string
	custom      map[string]agent.ACPBackendSpec
	overrides   map[string]agent.ACPBackendSpec
	fixedAgents []string
	// workFolders: agentd prepares them, which isolated runs need.
	workFolders bool
	// router receives the resolved launchers; nil unless runner=acp.
	router *agent.Router
	log    *slog.Logger
	// previews carry dev servers to the plane.
	previews *previews

	mu        sync.Mutex
	runtimes  map[string]string
	details   []domain.RuntimeStatus
	agents    []string
	launchers map[string]agent.ACPBackendSpec
	// withoutSignIn is set for a plane too old to know signedIn.
	withoutSignIn bool
	// withoutIsolation is set for a plane too old to know canIsolate.
	withoutIsolation bool
	// withoutGuests is set for a plane too old to know canIsolateGuest.
	withoutGuests bool
	// withoutModels is set for a plane too old to know models.
	withoutModels bool
}

// launcher returns how to start a ready runtime over ACP.
func (h *runtimeHost) launcher(id string) (agent.ACPBackendSpec, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	spec, ok := h.launchers[id]
	return spec, ok
}

// refresh re-detects runtimes and swaps the router's backends.
func (h *runtimeHost) refresh(ctx context.Context) {
	installs, err := agent.ListACPInstalls(h.acpHome)
	if err != nil {
		h.log.Warn("list ACP registry installs", "err", err)
	}
	opts := agent.DetectOptions{Installs: installs, Custom: h.custom, Overrides: h.overrides}
	if h.router != nil {
		// Only a host that runs agents starts them to check they can.
		opts.Probe = func(ctx context.Context, spec agent.ACPBackendSpec) (agent.ProbeResult, error) {
			return agent.ProbeACP(ctx, spec, 10*time.Second)
		}
		opts.SignedIn = agent.CLISignedIn
	}
	det := agent.DetectRuntimes(ctx, opts)

	runtimes := map[string]string{}
	for i, st := range det.Statuses {
		if spec, ok := det.Backends[st.ID]; ok && h.router != nil {
			err := agent.CanIsolate(st.ID, spec)
			if err == nil && !h.workFolders {
				err = errNoWorkFolders
			}
			can := err == nil
			det.Statuses[i].CanIsolate = &can
			if err != nil {
				det.Statuses[i].IsolationError = err.Error()
			} else {
				// Older versions kept subscriptions from guests only.
				det.Statuses[i].CanIsolateGuest = &can
			}
		}
		if st.Status == domain.RuntimeBroken {
			h.log.Warn("agent cannot start", "backend", st.ID, "err", st.Error)
		}
		if st.Status == domain.RuntimeReady {
			version := st.Version
			if version == "" {
				version = "installed"
			}
			runtimes[st.ID] = version
		}
	}
	agents := h.fixedAgents
	if len(agents) == 0 {
		agents = make([]string, 0, len(runtimes))
		for id := range runtimes {
			agents = append(agents, id)
		}
		sort.Strings(agents)
	}
	if h.router != nil {
		byBackend := make(map[string]agent.Runner, len(det.Backends))
		for id, spec := range det.Backends {
			byBackend[id] = agent.NewACP(agent.ACPConfig{Command: spec.Command, Args: spec.Args, Env: spec.Env, Logger: h.log, MCPBridge: stdioMCPBridge, ApprovalHook: approvalHook(), IdleTimeout: agentIdle})
		}
		h.router.SetBackends(byBackend)
	}

	h.mu.Lock()
	h.runtimes, h.details, h.agents, h.launchers = runtimes, det.Statuses, agents, det.Backends
	h.mu.Unlock()
	h.log.Info("runtimes detected", "ready", len(runtimes), "known", len(det.Statuses))
}

// report returns the fields the plane stores for this host.
func (h *runtimeHost) report() map[string]any {
	h.mu.Lock()
	defer h.mu.Unlock()
	details := h.details
	if h.withoutSignIn || h.withoutIsolation || h.withoutGuests || h.withoutModels {
		details = slices.Clone(details)
		for i := range details {
			if h.withoutSignIn {
				details[i].SignedIn = nil
			}
			if h.withoutIsolation {
				details[i].CanIsolate, details[i].IsolationError = nil, ""
			}
			if h.withoutIsolation || h.withoutGuests {
				details[i].CanIsolateGuest, details[i].GuestError = nil, ""
			}
			if h.withoutModels {
				details[i].Models, details[i].DefaultModel = nil, ""
			}
		}
	}
	return map[string]any{"runtimes": h.runtimes, "runtimeDetails": details, "agents": h.agents}
}

// dropUnknown stops reporting a field that a plane refused: older
// planes reject a body with one they do not know, and the host would never
// join. It reports whether sending again can help.
func (h *runtimeHost) dropUnknown(status int, body []byte) bool {
	if status != http.StatusBadRequest {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for field, dropped := range map[string]*bool{"signedIn": &h.withoutSignIn, "canIsolate": &h.withoutIsolation, "canIsolateGuest": &h.withoutGuests, "models": &h.withoutModels} {
		if !*dropped && bytes.Contains(body, []byte(`unknown field \"`+field+`\"`)) {
			*dropped = true
			return true
		}
	}
	return false
}
