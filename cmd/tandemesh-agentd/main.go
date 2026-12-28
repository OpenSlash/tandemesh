// Command tandemesh-agentd runs on each execution machine.
//
// M0 keeps the transport deliberately simple: the daemon registers over HTTP,
// heartbeats, long-polls for a lease and reports events. The WSS transport and
// real ACP execution land in M1.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/OpenSlash/tandemesh/internal/agent"
	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/gitops"
	"github.com/OpenSlash/tandemesh/internal/plugin"
	"github.com/OpenSlash/tandemesh/internal/ptyhost"
	"github.com/OpenSlash/tandemesh/internal/skills"
	"github.com/OpenSlash/tandemesh/internal/tailnet"
	"github.com/OpenSlash/tandemesh/internal/workspace"
)

// version is reported at registration, so the plane can flag machines whose
// agentd does not match it. Builds set it with -ldflags "-X main.version=<v>".
var version = "0.1.0-dev"

type machine struct {
	ID          string   `json:"id"`
	Token       string   `json:"machineToken"`
	Name        string   `json:"name"`
	Labels      []string `json:"labels"`
	Agents      []string `json:"agents"`
	Concurrency int      `json:"concurrency"`
	Status      string   `json:"status"`
}

type run struct {
	ID              string            `json:"id"`
	Status          string            `json:"status"`
	Repo            string            `json:"repo"`
	Base            string            `json:"base"`
	Branch          string            `json:"branch"`
	Prompt          string            `json:"prompt"`
	SessionID       string            `json:"sessionId"`
	SessionRecordID string            `json:"sessionRecordId"`
	WorktreePath    string            `json:"worktreePath"`
	Workdir         string            `json:"workdir"`
	AgentID         string            `json:"agentId"`
	Backend         string            `json:"backend"`
	AskTools        []string          `json:"askTools"`
	SkillDocs       []skillDoc        `json:"skillDocs"`
	MCPServers      []agent.MCPServer `json:"mcpServers"`
	Model           string            `json:"model,omitempty"`
	Reasoning       string            `json:"reasoning,omitempty"`
	AgentEnv        map[string]string `json:"agentEnv"`
	Fence           int64             `json:"fence"`
	// Resume: this attempt continues an interrupted one, in ResumeWorktree
	// for runs outside a session.
	Resume         bool   `json:"resume"`
	ResumeWorktree string `json:"resumeWorktree"`
	Attempt        int    `json:"attempt"`
	Retries        int    `json:"retries"`
	// Isolation: run inside the sandbox, or not at all.
	Isolation *domain.Isolation `json:"isolation"`
}

// skillDoc is a workspace skill as the plane sends it with a run.
type skillDoc struct {
	ID            string `json:"id"`
	FilesChecksum string `json:"filesChecksum"`
	Name          string `json:"name"`
	Description   string `json:"description"`
	Body          string `json:"body"`
}

// runSkills lists the skills a run's agent may open: the workspace's, saved
// as files under skillDir, then those in localDirs. A
// workspace skill wins over a local one of the same name.
func runSkills(r *run, localDirs []string, skillDir string, files func(skillDoc) ([]domain.SkillFile, error), log *slog.Logger) (string, []string) {
	docs := make([]skills.Skill, 0, len(r.SkillDocs))
	for _, d := range r.SkillDocs {
		s := skills.Skill{Name: d.Name, Description: d.Description, Body: d.Body}
		if d.FilesChecksum != "" {
			var err error
			if s.Files, err = files(d); err != nil {
				// Its SKILL.md alone may still help.
				log.Warn("fetch skill files", "run", r.ID, "skill", d.Name, "err", err)
			}
		}
		docs = append(docs, s)
	}
	written, err := skills.Write(skillDir, docs)
	if err != nil {
		log.Warn("save workspace skills", "run", r.ID, "err", err)
	}
	local, err := skills.Discover(localDirs, nil, 32*1024)
	if err != nil {
		log.Warn("find local skills", "run", r.ID, "err", err)
	}
	seen := map[string]bool{}
	var all []skills.Skill
	for _, s := range append(written, local...) {
		key := strings.ToLower(s.Name)
		if !seen[key] {
			seen[key] = true
			all = append(all, s)
		}
	}
	names := make([]string, 0, len(all))
	for _, s := range all {
		names = append(names, s.Name)
	}
	return skills.Catalog(all), names
}

// localSkillDirs is where the repository and the user keep skills.
func localSkillDirs(runDir string) []string {
	dirs := []string{}
	if runDir != "" {
		dirs = append(dirs, filepath.Join(runDir, ".tandemesh", "skills"), filepath.Join(runDir, ".agents", "skills"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".tandemesh", "skills"))
	}
	return dirs
}

func main() {
	if ok, code := runSubcommand(os.Args[1:], os.Stdout, os.Stderr); ok {
		os.Exit(code)
	}
	plane := flag.String("plane", env("TANDEMESH_PLANE_URL", "http://127.0.0.1:8080"), "control plane URL")
	token := flag.String("token", env("TANDEMESH_JOIN_TOKEN", "dev-join-token"), "join token")
	name := flag.String("name", hostname(), "machine name")
	labels := flag.String("labels", "os="+runtime.GOOS, "comma separated labels")
	agents := flag.String("agents", "", "comma separated agent backends (empty = auto-detect)")
	concurrency := flag.Int("concurrency", 2, "parallel slots")
	runnerMode := flag.String("runner", env("TANDEMESH_RUNNER", "acp"), "runner backend: acp|grpc, or mock to pretend to run")
	acpCommand := flag.String("acp-command", env("TANDEMESH_ACP_COMMAND", "claude-agent-acp"), "ACP agent command")
	acpArgs := flag.String("acp-args", env("TANDEMESH_ACP_ARGS", ""), "space separated ACP arguments")
	claudeACPCommand := flag.String("claude-acp-command", env("TANDEMESH_CLAUDE_ACP_COMMAND", ""), "Claude ACP command (defaults to -acp-command)")
	claudeACPArgs := flag.String("claude-acp-args", env("TANDEMESH_CLAUDE_ACP_ARGS", ""), "space separated Claude ACP arguments")
	codexACPCommand := flag.String("codex-acp-command", env("TANDEMESH_CODEX_ACP_COMMAND", ""), "Codex ACP command")
	codexACPArgs := flag.String("codex-acp-args", env("TANDEMESH_CODEX_ACP_ARGS", ""), "space separated Codex ACP arguments")
	grpcAddr := flag.String("grpc-addr", env("TANDEMESH_GRPC_ADDR", "127.0.0.1:9090"), "gRPC plugin address (runner=grpc)")
	workdir := flag.String("workdir", env("TANDEMESH_WORKDIR", ""), "working directory for runs")
	acpBackendsFile := flag.String("acp-backends", env("TANDEMESH_ACP_BACKENDS_FILE", ""), "JSON file of custom ACP backends")
	transport := flag.String("transport", env("TANDEMESH_TRANSPORT", "http"), "transport: http|ws")
	useWorkspace := flag.Bool("workspace", workspaceByDefault(), "prepare a git worktree per run; without it, tasks with a repository fail")
	dataDir := flag.String("data-dir", env("TANDEMESH_DATA_DIR", ""), "workspace data directory")
	gitPath := flag.String("git", env("TANDEMESH_GIT", ""), "git executable")
	retain := flag.Duration("retain", 7*24*time.Hour, "workspace retention")
	localToken := flag.String("local-token", os.Getenv("TANDEMESH_LOCAL_TOKEN"), "plane local token (desktop-managed planes)")
	allowTerminal := flag.Bool("terminal", os.Getenv("TANDEMESH_TERMINAL") != "off", "let the plane open shells on this machine")
	logFile := flag.String("log-file", os.Getenv("TANDEMESH_AGENTD_LOG"), "write the log to this file instead of the console")
	statePath := flag.String("state", env("TANDEMESH_AGENTD_STATE", defaultStatePath()), "file that keeps the machine token across restarts")
	drainTimeout := flag.Duration("drain", 15*time.Second, "on stop, how long runs may finish before they are handed back to resume later")
	flag.DurationVar(&agentIdle, "idle", envDuration("TANDEMESH_AGENT_IDLE", 5*time.Minute), "hand a run back to try again after its agent produced nothing for this long (0 = never)")
	useTailscale := flag.Bool("tailscale", os.Getenv("TANDEMESH_TAILSCALE") == "on", "reach the plane through a built-in Tailscale node")
	tsAuthKey := flag.String("tailscale-authkey", os.Getenv("TANDEMESH_TAILSCALE_AUTHKEY"), "Tailscale auth key; without one, agentd logs a login URL")
	tsHostname := flag.String("tailscale-hostname", os.Getenv("TANDEMESH_TAILSCALE_HOSTNAME"), "device name on the tailnet (default tandemesh-<machine name>)")
	tsControlURL := flag.String("tailscale-control-url", os.Getenv("TANDEMESH_TAILSCALE_CONTROL_URL"), "Headscale or another control server")
	planeVia := flag.String("plane-via", os.Getenv("TANDEMESH_PLANE_VIA"), "reach the plane through this address (the desktop's tailnet forwarder); the machine stays registered under -plane")
	tsDir := flag.String("tailscale-dir", os.Getenv("TANDEMESH_TAILSCALE_DIR"), "node key and state (default tailscale-agentd/ next to the state file)")
	flag.Parse()

	var logOut io.Writer = os.Stdout
	if *logFile != "" {
		f, err := openLogFile(*logFile)
		if err != nil {
			fmt.Fprintln(os.Stderr, "open log file:", err)
			os.Exit(1)
		}
		// Stray prints and agent stderr land in the file too. The original
		// files stay referenced: collected, their finalizers would close the
		// handle numbers they held, which by then may belong to something
		// else (on Windows, after FreeConsole, the runtime's own events).
		originalStdio = [3]*os.File{os.Stdin, os.Stdout, os.Stderr}
		logOut, os.Stdout, os.Stderr = f, f, f
		detachConsole(f)
	}
	log := slog.New(slog.NewTextHandler(logOut, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(log)
	if err := inheritLoginShellPath(); err != nil {
		log.Warn("read login shell PATH; agent CLIs outside the service PATH stay hidden", "err", err)
	}
	// The machine token is saved under the plane's real address, which the
	// tailnet forwarder below replaces for everything else.
	planeID := *plane
	rep := newReporter(*statePath, planeID)
	rep.report(progress{State: progressStarting})
	if *planeVia != "" && !*useTailscale {
		*plane = *planeVia
	}
	if *useTailscale {
		node, local, err := joinTailnet(context.Background(), tailnet.Config{
			Enabled:  true,
			Hostname: firstNonEmpty(*tsHostname, config.TailscaleHostname(*name)),
			// Not "tailscale": a plane whose database sits in the same
			// folder keeps its node there, and two processes sharing one
			// node identity cannot reach each other.
			Dir:        firstNonEmpty(*tsDir, filepath.Join(filepath.Dir(*statePath), "tailscale-agentd")),
			AuthKey:    *tsAuthKey,
			ControlURL: *tsControlURL,
		}, *plane, rep, log)
		if err != nil {
			log.Error("tailscale", "err", err)
			rep.report(progress{State: progressFailed, Error: "tailscale: " + err.Error()})
			os.Exit(1)
		}
		defer node.Close()
		*plane = local
	}
	client := newPlaneClient(*plane, *localToken, 35*time.Second)

	customACP, err := agent.LoadACPBackends(*acpBackendsFile)
	if err != nil {
		log.Error("load custom ACP backends", "err", err)
		os.Exit(1)
	}
	overrides := map[string]agent.ACPBackendSpec{}
	if *claudeACPCommand != "" {
		overrides["claude"] = agent.ACPBackendSpec{Command: *claudeACPCommand, Args: strings.Fields(*claudeACPArgs)}
	}
	if *codexACPCommand != "" {
		overrides["codex"] = agent.ACPBackendSpec{Command: *codexACPCommand, Args: strings.Fields(*codexACPArgs)}
	}
	runner, router := newRunner(*runnerMode, *acpCommand, *acpArgs, *grpcAddr, log)
	host := &runtimeHost{
		workFolders: *useWorkspace,
		gitPath:     *gitPath,
		acpHome:     os.Getenv("TANDEMESH_ACP_HOME"),
		custom:      customACP,
		overrides:   overrides,
		fixedAgents: split(*agents),
		router:      router,
		log:         log,
	}
	host.refresh(context.Background())

	// Shells the terminal host kept while agentd was stopped: the plane
	// keeps their terminals open instead of marking them exited.
	var th *terminalHost
	var kept []ptyhost.Shell
	if *allowTerminal {
		th = newTerminalHost(*statePath, log)
		kept = th.kept()
	}

	rep.report(progress{State: progressRegistering})
	m, err := registerWithState(*statePath, planeID, *token, func(tok string) (*machine, error) {
		return register(client, *plane, tok, *name, machineLabels(*labels, *allowTerminal), host, *concurrency, collectMetrics(*dataDir), th, kept)
	}, time.Sleep, func(format string, args ...any) {
		msg := fmt.Sprintf(format, args...)
		log.Warn(msg)
		rep.report(progress{State: progressRegistering, Error: msg})
	})
	if err != nil {
		log.Error("register", "err", err)
		rep.report(progress{State: progressFailed, Error: err.Error()})
		os.Exit(1)
	}
	setMachineToken(client, m.Token)
	log.Info("registered", "machine", m.ID, "name", m.Name)
	rep.report(progress{State: progressRegistered, Machine: m.Name})

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	d := newDrainer()

	go heartbeat(d, client, *plane, m.ID, host, *dataDir, log)
	var restart atomic.Bool
	var mgr *workspace.Manager
	if *useWorkspace {
		mgr = workspace.New(*dataDir, *gitPath, *retain, log)
		go func() {
			if n, err := mgr.GC(context.Background(), time.Now()); err != nil {
				log.Warn("workspace gc", "err", err)
			} else if n > 0 {
				log.Info("workspace gc", "removed", n)
			}
		}()
	}
	lives := newLiveHosts(*plane, *localToken, m.Token, host, mgr, log)
	host.previews = newPreviews(client, *plane, log)
	go machineJobLoop(ctx, client, *plane, m.ID, host, lives, func() {
		restart.Store(true)
		stop()
	}, log)
	// A restart replaces this process, so offsets are saved before it, once
	// the output on its way is settled.
	waitOffsets := func() {}
	if *allowTerminal {
		relaysDone := make(chan struct{})
		go func() {
			defer close(relaysDone)
			terminalLoop(ctx, client, *plane, m.ID, th, kept, log)
		}()
		go terminalCLILoop(ctx, client, *plane, th, log)
		offsetsSaved := make(chan struct{})
		go func() {
			defer close(offsetsSaved)
			th.offsets.saveLoop(relaysDone, log)
		}()
		waitOffsets = func() {
			select {
			case <-offsetsSaved:
			case <-time.After(2 * stopGrace):
				log.Warn("terminals did not let go in time; some output may repeat")
			}
		}
	}
	go gitJobLoop(ctx, client, *plane, m.ID, *dataDir, *gitPath, log)
	go historyScanLoop(ctx, client, *plane, m.ID, log)

	onSleep, onWake := sleepHandlers(d, client, *plane, m.ID, log)
	if err := watchSleep(onSleep, onWake); err != nil {
		log.Info("no system sleep notice; a sleeping machine counts as lost and its runs wait for it", "err", err)
	}
	go worktreeCleanupLoop(ctx, client, *plane, m.ID, mgr, log)
	go workspaceGCLoop(ctx, mgr, log)

	loopDone := make(chan struct{})
	go func() {
		defer close(loopDone)
		if *transport == "ws" {
			if err := wsLoop(d, client, *plane, m.Token, m.ID, runner, *workdir, mgr, log); err != nil {
				log.Warn("websocket transport ended; falling back to http", "err", err)
				leaseLoop(ctx, d, client, *plane, m.ID, *concurrency, runner, *workdir, mgr, log)
			}
		} else {
			leaseLoop(ctx, d, client, *plane, m.ID, *concurrency, runner, *workdir, mgr, log)
		}
	}()
	<-ctx.Done()
	// Sessions first: they hold no runs to hand back, and draining may outlast the
	// time the desktop gives agentd before killing it.
	lives.stopAll()
	// Chat agents kept warm between turns run no work; stop them with the sessions.
	agent.CloseWarm()
	log.Info("agentd stopping", "drain", *drainTimeout)
	d.drain(*drainTimeout, log)
	<-loopDone
	waitOffsets()
	if restart.Load() {
		log.Info("agentd upgraded; restarting")
		if err := restartSelf(); err != nil {
			log.Error("restart after upgrade; restart agentd by hand", "err", err)
		}
	}
	log.Info("agentd stopped")
}

// agentIdle is how long an agent may produce nothing before its run is
// handed back to try again.
var agentIdle time.Duration

// envDuration reads a duration from the environment, or def.
func envDuration(key string, def time.Duration) time.Duration {
	if d, err := time.ParseDuration(os.Getenv(key)); err == nil {
		return d
	}
	return def
}

// newRunner builds the configured runner. In ACP mode it also returns the
// router whose backends the runtime host fills in from detection.
func newRunner(mode, command, args, grpcAddr string, log *slog.Logger) (agent.Runner, *agent.Router) {
	switch mode {
	case "acp":
		router := &agent.Router{Default: agent.NewACP(agent.ACPConfig{
			Command:      command,
			Args:         strings.Fields(args),
			Logger:       log,
			MCPBridge:    stdioMCPBridge,
			ApprovalHook: approvalHook(),
			IdleTimeout:  agentIdle,
		})}
		return router, router
	case "grpc":
		runner, err := plugin.Dial(grpcAddr)
		if err != nil {
			log.Error("dial grpc plugin", "addr", grpcAddr, "err", err)
			os.Exit(1)
		}
		return runner, nil
	case "mock":
		log.Warn("mock runner: runs only pretend to work and always succeed")
		return agent.NewMock(500 * time.Millisecond), nil
	}
	log.Error("unknown runner", "runner", mode)
	os.Exit(2)
	return nil, nil
}

func register(c *http.Client, plane, token, name string, labels []string, host *runtimeHost, concurrency int, metrics *domain.MachineMetrics, th *terminalHost, kept []ptyhost.Shell) (*machine, error) {
	payload := host.report()
	if th != nil {
		payload["terminalHost"] = true
		payload["keptTerminals"] = keptIDs(kept)
	}
	payload["token"] = token
	payload["name"] = name
	payload["labels"] = labels
	payload["concurrency"] = concurrency
	payload["version"] = version
	payload["metrics"] = metrics
	body, _ := json.Marshal(payload)
	resp, err := c.Post(plane+"/api/v1/machines/register", "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		raw, _ := io.ReadAll(resp.Body)
		if host.dropUnknown(resp.StatusCode, raw) {
			return register(c, plane, token, name, labels, host, concurrency, metrics, th, kept)
		}
		return nil, registerStatus(resp.StatusCode, raw)
	}
	var m machine
	return &m, json.NewDecoder(resp.Body).Decode(&m)
}

// heartbeat keeps the machine online until agentd stops. It pauses while
// the system sleeps: the plane must not lease to a machine that is asleep.
func heartbeat(d *drainer, c *http.Client, plane, machineID string, host *runtimeHost, dataDir string, log *slog.Logger) {
	ctx := d.conn
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if d.asleep.Load() {
				continue
			}
			payload := host.report()
			payload["metrics"] = collectMetrics(dataDir)
			raw, _ := json.Marshal(payload)
			req, _ := http.NewRequestWithContext(ctx, http.MethodPost, plane+"/api/v1/machines/"+machineID+"/heartbeat", bytes.NewReader(raw))
			req.Header.Set("Content-Type", "application/json")
			resp, err := c.Do(req)
			if err != nil {
				log.Warn("heartbeat", "err", err)
				continue
			}
			resp.Body.Close()
		}
	}
}

func backendOf(r *run) string {
	if r.Backend != "" {
		return r.Backend
	}
	return r.AgentID
}

func renewLoop(ctx context.Context, c *http.Client, plane, machineID string, r *run, stop <-chan struct{}, log *slog.Logger) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		renewOnce(ctx, c, plane, machineID, r, log)
		select {
		case <-ctx.Done():
			return
		case <-stop:
			return
		case <-ticker.C:
		}
	}
}

func renewOnce(ctx context.Context, c *http.Client, plane, machineID string, r *run, log *slog.Logger) {
	raw, _ := json.Marshal(map[string]any{"machineId": machineID, "fence": r.Fence})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, plane+"/api/v1/agentd/runs/"+r.ID+"/renew", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		log.Warn("renew lease", "run", r.ID, "err", err)
		return
	}
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		log.Warn("renew lease", "run", r.ID, "status", resp.StatusCode)
	}
}

// leaseLoop takes up to slots runs at once until ctx ends: the plane leases
// as many as the machine registered, and a run nobody takes expires. Runs in
// progress then carry on under the drainer.
func leaseLoop(ctx context.Context, d *drainer, c *http.Client, plane, machineID string, slots int, runner agent.Runner, workdir string, mgr *workspace.Manager, log *slog.Logger) {
	events := &httpSink{c: c, plane: plane}
	if slots < 1 {
		slots = 1
	}
	free := make(chan struct{}, slots)
	for range slots {
		free <- struct{}{}
	}
	var mu sync.Mutex
	inFlight := map[string]bool{}
	// The fence each run was last started with. A poll answered while a run
	// was starting can arrive after it ended, and must not start it again.
	started := map[string]int64{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-free:
		}
		release := func() { free <- struct{}{} }
		if d.asleep.Load() {
			release()
			sleepCtx(ctx, time.Second)
			continue
		}
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, plane+"/api/v1/agentd/lease?machineId="+machineID+"&wait=25s", nil)
		resp, err := c.Do(req)
		if err != nil {
			release()
			log.Warn("lease poll", "err", err)
			sleepCtx(ctx, 2*time.Second)
			continue
		}
		if resp.StatusCode == http.StatusNoContent {
			resp.Body.Close()
			release()
			continue
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			release()
			sleepCtx(ctx, 2*time.Second)
			continue
		}
		var r run
		err = json.NewDecoder(resp.Body).Decode(&r)
		resp.Body.Close()
		if err != nil {
			release()
			log.Warn("decode lease", "err", err)
			continue
		}
		mu.Lock()
		taken := inFlight[r.ID] || (r.Fence > 0 && r.Fence <= started[r.ID])
		if !taken {
			inFlight[r.ID] = true
		}
		mu.Unlock()
		if taken {
			// The plane still lists a run just started as leased until its
			// start report lands; ask again shortly.
			release()
			sleepCtx(ctx, 300*time.Millisecond)
			continue
		}
		if reason := d.paused(); reason != "" {
			mu.Lock()
			delete(inFlight, r.ID)
			mu.Unlock()
			release()
			reportInterrupt(ctx, c, plane, &r, reason, log)
			continue
		}
		started[r.ID] = r.Fence
		untrack := d.track()
		go func(r run) {
			defer func() {
				mu.Lock()
				delete(inFlight, r.ID)
				mu.Unlock()
				untrack()
				release()
			}()
			execute(d.runContext(), events, &r, runner, workdir, mgr, c, plane, machineID, log)
		}(r)
	}
}

func execute(ctx context.Context, out sink, r *run, runner agent.Runner, workdir string, mgr *workspace.Manager, c *http.Client, plane, machineID string, log *slog.Logger) {
	log.Info("run leased", "run", r.ID, "repo", r.Repo, "branch", r.Branch)
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	ctx = runCtx
	messages := make(chan agent.Message, 16)
	go watchRun(ctx, c, plane, r.ID, cancel, messages, log)
	// Renew before reporting the start: over WebSocket that report can wait
	// behind other runs' events for longer than the lease lasts.
	stopRenew := make(chan struct{})
	go renewLoop(ctx, c, plane, machineID, r, stopRenew, log)
	defer close(stopRenew)
	out.Started(ctx, r.ID, r.Fence)

	if r.Isolation != nil && r.Isolation.Open {
		if err := agent.CheckGuestAccount(backendOf(r)); err != nil {
			out.Event(ctx, r.ID, r.Fence, "run.error", map[string]any{"code": agent.CodeIsolation, "message": err.Error()})
			out.Finish(ctx, r.ID, r.Fence, "failed", agent.CodeIsolation, err.Error())
			return
		}
		r.Isolation = nil
	}

	runDir := workdir
	dirReady := false
	inPlace := false
	if r.ResumeWorktree != "" && r.WorktreePath == "" {
		if info, err := os.Stat(r.ResumeWorktree); err == nil && info.IsDir() {
			r.WorktreePath = r.ResumeWorktree
		} else {
			// Without its worktree the session would resume against files
			// that are gone: start fresh.
			out.Event(ctx, r.ID, r.Fence, "run.resume_skipped", map[string]any{"reason": "worktree_missing", "path": r.ResumeWorktree})
			r.Resume = false
			if r.SessionRecordID == "" {
				r.SessionID = ""
			}
		}
	}
	if r.WorktreePath != "" {
		if info, err := os.Stat(r.WorktreePath); err == nil && info.IsDir() {
			runDir = r.WorktreePath
			dirReady = true
			out.Event(ctx, r.ID, r.Fence, "workspace.ready", map[string]any{
				"path":      r.WorktreePath,
				"branch":    r.Branch,
				"machineId": machineID,
			})
		} else {
			out.Event(ctx, r.ID, r.Fence, "run.error", map[string]any{
				"code":    "E_WORKSPACE",
				"message": "selected worktree is not available on this machine",
			})
			out.Finish(ctx, r.ID, r.Fence, "failed", "E_WORKSPACE", "selected worktree is not available on this machine")
			return
		}
	}
	if !dirReady && r.Repo == "" && r.Workdir != "" {
		dir := expandHome(r.Workdir)
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			msg := "workspace directory is not available on this machine: " + r.Workdir
			out.Event(ctx, r.ID, r.Fence, "run.error", map[string]any{"code": "E_WORKSPACE", "message": msg})
			out.Finish(ctx, r.ID, r.Fence, "failed", "E_WORKSPACE", msg)
			return
		}
		// The workspace directory is used in place, git or not, so the agent
		// sees the project as the user keeps it.
		runDir = dir
		dirReady = true
		inPlace = true
		out.Event(ctx, r.ID, r.Fence, "workspace.ready", map[string]any{"path": dir, "machineId": machineID})
	}
	if !dirReady && r.Repo == "" {
		key := r.SessionRecordID
		if key == "" {
			key = r.ID
		}
		runDir = sessionDir(workdir, key)
		if err := os.MkdirAll(runDir, 0o755); err != nil {
			log.Warn("create session dir", "run", r.ID, "err", err)
		}
	}
	if !dirReady && mgr == nil && r.Repo != "" {
		// Running without the repository would leave the agent in an empty
		// folder, searching the disk for code to change.
		msg := "this machine does not prepare repositories: start agentd with -workspace to work on " + r.Repo
		out.Event(ctx, r.ID, r.Fence, "run.error", map[string]any{"code": "E_WORKSPACE", "message": msg})
		out.Finish(ctx, r.ID, r.Fence, "failed", "E_WORKSPACE", msg)
		return
	}
	if !dirReady && mgr != nil && r.Repo != "" {
		var ws *workspace.Workspace
		var err error
		if r.SessionRecordID != "" {
			ws, err = mgr.PrepareSession(ctx, workspace.Request{
				RunID:  r.SessionRecordID,
				Repo:   r.Repo,
				Base:   r.Base,
				Branch: r.Branch,
				Bare:   r.Isolation != nil,
			})
		} else {
			ws, err = mgr.Prepare(ctx, workspace.Request{
				RunID:  r.ID,
				Repo:   r.Repo,
				Base:   r.Base,
				Branch: r.Branch,
				Bare:   r.Isolation != nil,
			})
		}
		if err != nil {
			log.Error("prepare workspace", "run", r.ID, "err", err)
			out.Event(ctx, r.ID, r.Fence, "run.error", map[string]any{
				"code":    "E_WORKSPACE",
				"message": err.Error(),
			})
			out.Finish(ctx, r.ID, r.Fence, "failed", "E_WORKSPACE", err.Error())
			return
		}
		runDir = ws.Dir
		out.Event(ctx, r.ID, r.Fence, "workspace.ready", map[string]any{
			"path":      ws.Dir,
			"branch":    ws.Branch,
			"machineId": machineID,
		})
	}

	published := ""
	repo := gitops.New()
	if mgr != nil {
		repo.Git = mgr.Git
	}
	if !inPlace && r.Repo != "" {
		published = repo.PublishedBranch(ctx, runDir)
	}

	var iso *walls
	workDir, localSkills := runDir, localSkillDirs(runDir)
	var skillDir string
	var removeSkills func()
	if r.Isolation != nil {
		var err error
		if iso, err = raiseWalls(ctx, r.Isolation, r.Repo != "", runDir, mgr); err != nil {
			log.Error("isolate run", "run", r.ID, "err", err)
			out.Event(ctx, r.ID, r.Fence, "run.error", map[string]any{"code": agent.CodeIsolation, "message": err.Error()})
			out.Finish(ctx, r.ID, r.Fence, "failed", agent.CodeIsolation, err.Error())
			return
		}
		defer iso.box.Release()
		out.Event(ctx, r.ID, r.Fence, "run.isolated", map[string]any{"domains": r.Isolation.Domains, "kept": iso.box.Kept})
		if iso.box.Kept != "" {
			log.Warn("kept work an interrupted run never brought back", "run", r.ID, "path", iso.box.Kept)
		}
		// The user's own skills are out of reach, and the repository's are
		// not for this side to open: an agent may have changed them.
		workDir, localSkills = iso.box.Work, nil
		skillDir, removeSkills = iso.skillDir(r.ID)
	} else {
		skillDir, removeSkills = runSkillDir(runDir, r.ID)
	}
	defer removeSkills()

	prompt := r.Prompt
	if catalog, names := runSkills(r, localSkills, skillDir, func(d skillDoc) ([]domain.SkillFile, error) {
		return skillFiles(ctx, c, plane, r.ID, d)
	}, log); catalog != "" {
		prompt = catalog + "\n\n" + prompt
		out.Event(ctx, r.ID, r.Fence, "skills.loaded", map[string]any{"skills": names})
	}

	resumePrompt := ""
	if r.Resume {
		note := fmt.Sprintf("This run was interrupted and resumed on attempt %d. Re-check the working tree before continuing.", r.Attempt+1)
		resumePrompt = note + "\n\nContinue where you left off."
		if r.Retries > 0 {
			// The model may have failed before it saw the task.
			resumePrompt += " In case it did not reach you, the task was:\n\n" + prompt
		}
		// If the session cannot be loaded the agent starts fresh, in the
		// same worktree, and needs the task again.
		prompt = note + "\n\n" + prompt
	}
	spec := agent.Spec{
		RunID:        r.ID,
		SessionID:    r.SessionID,
		ChatID:       r.SessionRecordID,
		Resume:       r.Resume,
		ResumePrompt: resumePrompt,
		Repo:         r.Repo,
		Branch:       r.Branch,
		Workdir:      workDir,
		Prompt:       prompt,
		Backend:      backendOf(r),
		Model:        r.Model,
		Reasoning:    r.Reasoning,
		Env:          r.AgentEnv,
		Timeout:      30 * time.Minute,
		AskTools:     r.AskTools,
		Messages:     messages,
		MCPServers:   resolveMCPServers(plane, r.MCPServers),
	}
	if iso != nil {
		spec.Isolation = iso.agent
		// They run on this machine or behind the plane, both out of reach.
		spec.MCPServers = nil
	}
	if len(r.AskTools) > 0 {
		spec.Approve = func(ctx context.Context, tool, command, risk string) (bool, error) {
			decision, err := out.RequestApproval(ctx, r.ID, r.Fence, tool, command, risk)
			if err != nil {
				return false, err
			}
			return decision == "approved", nil
		}
	}
	spec.Ask = func(ctx context.Context, question string, options []string) (string, error) {
		return out.RequestQuestion(ctx, r.ID, r.Fence, question, options)
	}
	emit := func(ev agent.Event) {
		out.Event(ctx, r.ID, r.Fence, ev.Type, ev.Payload)
	}
	res, err := runner.Run(ctx, spec, emit)
	if reason := interruptReason(ctx); reason != "" {
		reportInterrupt(ctx, c, plane, r, reason, log)
		return
	}
	// An agent that went quiet is usually its model not answering; the
	// plane requeues the run to continue its session, up to its attempts.
	if err == nil && res.Code == agent.CodeIdle {
		log.Warn("agent produced no output; handing the run back", "run", r.ID, "idle", agentIdle)
		reportInterrupt(ctx, c, plane, r, "agent_idle", log)
		return
	}
	if err != nil {
		res = agent.Result{Status: "failed", Code: "E_RUNNER", Message: err.Error()}
	}
	if res.Usage != nil {
		post(ctx, c, plane+"/api/v1/agentd/runs/"+r.ID+"/usage", map[string]any{
			"inputTokens": res.Usage.InputTokens, "outputTokens": res.Usage.OutputTokens,
			"cacheReadTokens": res.Usage.CacheReadTokens, "cacheWriteTokens": res.Usage.CacheWriteTokens,
			"model": res.Usage.Model, "fence": r.Fence,
		})
	}
	if iso != nil {
		// Also what a cancelled or failed run did, as without isolation.
		if err := iso.bringBack(context.WithoutCancel(ctx), mgr); err != nil {
			log.Error("bring back isolated work", "run", r.ID, "err", err)
			out.Event(ctx, r.ID, r.Fence, "run.error", map[string]any{"code": agent.CodeIsolation, "message": err.Error()})
			if res.Status == "succeeded" {
				res = agent.Result{Status: "failed", Code: agent.CodeIsolation, Message: err.Error()}
			}
		}
	}
	// A diff of the user's own directory would mix in their unrelated work,
	// and git must not run in a folder an isolated agent wrote.
	if !inPlace && (iso == nil || r.Repo != "") {
		if diff, truncated := captureDiff(ctx, runDir, r.Base); diff != "" {
			out.Event(ctx, r.ID, r.Fence, "workspace.diff", map[string]any{
				"diff": diff, "truncated": truncated,
			})
		}
	}
	// The plane decides whether changes to a branch that was already out
	// go to it too; see pushSentBack.
	if published != "" {
		if unpushed, err := repo.Unpushed(ctx, runDir, published); err != nil {
			log.Warn("compare with the published branch", "run", r.ID, "err", err)
		} else {
			out.Event(ctx, r.ID, r.Fence, "workspace.published", map[string]any{
				"branch": published, "path": runDir, "unpushed": unpushed,
			})
		}
	}
	out.Finish(ctx, r.ID, r.Fence, res.Status, res.Code, res.Message)
	log.Info("run finished", "run", r.ID, "status", res.Status)
}

// sessionDir is where a run without a repository or a folder works. Agents
// refuse a relative path, which it would be without -workdir.
func sessionDir(workdir, key string) string {
	dir := filepath.Join(workdir, "sessions", key)
	if abs, err := filepath.Abs(dir); err == nil {
		return abs
	}
	return dir
}

// watchRun asks the plane for what people do to a run while it works: cancel
// it, or tell its agent something. The plane repeats a message until it hears
// what became of it.
func watchRun(ctx context.Context, c *http.Client, plane, runID string, cancel context.CancelFunc, messages chan<- agent.Message, log *slog.Logger) {
	seen := map[string]bool{}
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			req, _ := http.NewRequestWithContext(ctx, http.MethodGet, plane+"/api/v1/agentd/runs/"+runID+"/status", nil)
			resp, err := c.Do(req)
			if err != nil {
				continue
			}
			var body struct {
				Status   string `json:"status"`
				Messages []struct {
					ID   string `json:"id"`
					Text string `json:"text"`
				} `json:"messages"`
			}
			_ = json.NewDecoder(resp.Body).Decode(&body)
			resp.Body.Close()
			for _, m := range body.Messages {
				if seen[m.ID] {
					continue
				}
				select {
				case messages <- agent.Message{ID: m.ID, Text: m.Text}:
					seen[m.ID] = true
				default: // full; the next look tries again
				}
			}
			if body.Status == "cancelled" {
				log.Info("run cancelled remotely", "run", runID)
				cancel()
				return
			}
		}
	}
}
func event(ctx context.Context, c *http.Client, plane, runID string, fence int64, typ string, payload map[string]any) {
	post(ctx, c, plane+"/api/v1/agentd/runs/"+runID+"/events", map[string]any{
		"type":    typ,
		"payload": payload,
		"fence":   fence,
	})
}

func post(ctx context.Context, c *http.Client, url string, body any) {
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		return
	}
	resp.Body.Close()
}

func split(v string) []string {
	if v == "" {
		return nil
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// expandHome resolves a leading "~/" so a workspace directory can be written
// the same way on every machine.
func expandHome(path string) string {
	if !strings.HasPrefix(path, "~/") {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	return filepath.Join(home, path[2:])
}

func hostname() string {
	h, err := os.Hostname()
	if err != nil {
		return "machine"
	}
	// macOS reports the Bonjour name; the suffix adds nothing in the UI.
	return strings.TrimSuffix(h, ".local")
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// terminalOffLabel tells the plane not to offer shells on this machine; the
// machine also stops taking them, so the plane cannot override its owner.
const terminalOffLabel = "terminal=off"

func machineLabels(raw string, allowTerminal bool) []string {
	labels := split(raw)
	if !allowTerminal {
		labels = append(labels, terminalOffLabel)
	}
	return labels
}

// originalStdio keeps the standard files replaced by -log-file reachable,
// so they are never finalized.
var originalStdio [3]*os.File

// workspaceByDefault is on unless turned off. The installers' services start
// agentd without -workspace, and an upgrade keeps their arguments.
func workspaceByDefault() bool { return os.Getenv("TANDEMESH_WORKSPACE") != "off" }
