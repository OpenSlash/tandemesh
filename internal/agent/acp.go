package agent

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/OpenSlash/agent-bridge/acp"

	"github.com/OpenSlash/tandemesh/internal/brand"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/sandbox"
)

// clientInfo names Tandemesh to the agents it drives; runs answer fs requests
// within their workdir.
var clientInfo = acp.ClientInfo{Name: brand.Name, Version: "0.1.0", FS: true}

// CodeIsolation fails a run that must be isolated and cannot be.
const CodeIsolation = "E_ISOLATION"

// ACPConfig configures the ACP runner.
type ACPConfig struct {
	Command string        // e.g. "npx" or "claude-code-acp"
	Args    []string      // e.g. []string{"-y", "@zed-industries/claude-code-acp"}
	Env     []string      // extra environment variables
	Timeout time.Duration // how long a turn may work, not counting waits on a person (0 = spec timeout or 30m)
	// IdleTimeout ends a turn that produced nothing for this long (0 = off).
	IdleTimeout time.Duration
	Protocol    string // auto|1|2 (default auto)
	Logger      *slog.Logger
	// MCPBridge turns an HTTP MCP server into a stdio one, for agents that
	// cannot reach MCP servers over HTTP themselves. Nil drops such servers.
	MCPBridge func(MCPServer) (MCPServer, bool)
	// ApprovalHook is the program, with its first arguments, that Codex runs
	// before each tool of a run with an approval policy; it calls AskFromHook
	// with the address it gets as the last one.
	ApprovalHook []string
}

// ACP drives an Agent Client Protocol server over stdio.
//
// Transport: JSON-RPC 2.0, one JSON object per line on stdin/stdout. The client
// implements initialize, session/new and session/prompt, streams session/update
// notifications as run events, and answers the agent's fs and permission
// requests. Terminal requests are rejected in M1; they land with the workspace
// manager.
type ACP struct {
	cfg ACPConfig
}

// NewACP creates an ACP runner.
func NewACP(cfg ACPConfig) *ACP {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 30 * time.Minute
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	return &ACP{cfg: cfg}
}

// noLimit is for a prompt: the turn's own clock ends it.
const noLimit = time.Duration(math.MaxInt64)

// Name implements Runner.
func (a *ACP) Name() string { return "acp" }

// Run implements Runner.
func (a *ACP) Run(ctx context.Context, spec Spec, emit Emitter) (Result, error) {
	timeout := spec.Timeout
	if timeout <= 0 {
		timeout = a.cfg.Timeout
	}
	base, stopIdle := context.WithCancelCause(ctx)
	defer stopIdle(nil)
	runCtx, cancel := context.WithCancelCause(base)
	defer cancel(nil)
	clock := newWorkClock(timeout, func() { cancel(ErrOvertime) })
	defer clock.timer.Stop()
	hold := clock.hold
	var idle *idleWatch
	if a.cfg.IdleTimeout > 0 {
		idle = newIdleWatch(a.cfg.IdleTimeout)
		go idle.watch(runCtx, func() { stopIdle(ErrIdle) })
		hold = func() func() {
			goOn, wake := clock.hold(), idle.hold()
			return func() { wake(); goOn() }
		}
	}
	var asks *codexAsks
	if asksThroughHook(spec) {
		asks = newCodexAsks(runCtx, spec) // Codex works on meanwhile
	}
	spec = waitOnPeople(spec, hold)

	// Updates arrive on the connection's reader while Run emits its own
	// events; callers get them one at a time.
	var emitMu sync.Mutex
	callerEmit := emit
	emit = func(ev Event) {
		emitMu.Lock()
		defer emitMu.Unlock()
		if idle != nil {
			idle.event(ev)
		}
		callerEmit(ev)
	}

	// lastMessage is the latest of the agent's messages in assistantText.
	var assistantText, thoughtText, lastMessage strings.Builder
	lastID := ""
	trackedEmit := func(ev Event) {
		if ev.Type == "agent.message" {
			if text, ok := ev.Payload["text"].(string); ok {
				if role, _ := ev.Payload["role"].(string); role == "thought" {
					thoughtText.WriteString(text)
				} else {
					assistantText.WriteString(text)
					if id, _ := ev.Payload["messageId"].(string); id != lastID {
						lastID = id
						lastMessage.Reset()
					}
					lastMessage.WriteString(text)
				}
			}
		}
		emit(ev)
	}
	var turn atomic.Pointer[acp.Turn]
	turn.Store(acp.NewTurn())
	var steer atomic.Pointer[steering]
	state := &acpEventState{chunks: map[string]bool{}, tools: map[string]bool{}, outputs: map[string]string{}, workdir: spec.Workdir}
	handlers := acp.Handlers{
		Notify: func(method string, params json.RawMessage) {
			if method != "session/update" {
				return
			}
			if update, ok := acp.DecodeUpdate(params); ok {
				turn.Load().Observe(update)
				if s := steer.Load(); s != nil {
					s.observe(update)
				}
				handleUpdate(update, trackedEmit, state)
			}
		},
		Request: func(method string, params json.RawMessage) (any, *acp.Error) {
			return a.handleRequest(runCtx, spec, method, params)
		},
	}

	key, print := a.warmKey(spec)
	conn := warm.take(key, print, spec.SessionID)
	resumed := conn != nil
	if conn != nil {
		a.cfg.Logger.Info("acp session reused", "session", conn.sessionID, "pid", conn.cmd.Process.Pid)
		conn.stderr.Reset()
		conn.client.SetHandlers(handlers)
	} else {
		var res Result
		var ok bool
		if conn, resumed, res, ok = a.open(runCtx, spec, emit, handlers); !ok {
			return res, nil
		}
		conn.print = print
	}
	if conn.gate != nil && asks != nil {
		ask := approver(asks.call)
		conn.gate.ask.Store(&ask)
	}
	keep := false
	defer func() {
		if conn.gate != nil {
			conn.gate.ask.Store(nil)
		}
		if keep {
			warm.put(key, conn)
		} else {
			conn.stop()
		}
	}()

	if err := conn.models.use(runCtx, conn.client, conn.sessionID, spec.Model); err != nil {
		// Some agents list their models for a new session only; this one had
		// its model set then. An isolated agent was started with its model.
		listed := !(resumed && errors.Is(err, errNoModels))
		if listed && (spec.Isolation == nil || !errors.Is(err, errNoModels) && !errors.Is(err, errModelNotOffered)) {
			return failed("E_AGENT_MODEL", err), nil
		}
		a.cfg.Logger.Warn("acp session keeps its model", "session", conn.sessionID, "err", err)
	}

	a.cfg.Logger.Info("acp session ready", "session", conn.sessionID, "resumed", resumed)
	emit(Event{Type: "agent.session.started", Payload: map[string]any{
		"sessionId": conn.sessionID,
		"backend":   spec.Backend,
		"resumed":   resumed,
	}})

	prompt := spec.Prompt
	if spec.Resume && resumed {
		emit(Event{Type: "run.resumed", Payload: map[string]any{"sessionId": conn.sessionID}})
		if spec.ResumePrompt != "" {
			prompt = spec.ResumePrompt
		}
	}
	var stopReason string
	var usage *Usage
	var err error
	for {
		messages := newSteering(conn, spec.Messages, asks, emit)
		steer.Store(messages)
		messages.start(runCtx)
		stopReason, err = turn.Load().Prompt(runCtx, conn.client, conn.negotiated, conn.sessionID, acp.PromptBlocks(prompt), noLimit)
		messages.finish(runCtx, err != nil)
		usage = usage.add(usageOf(turn.Load()))
		if asks == nil || err != nil || stopReason == "cancelled" || stopReason == "error" {
			break
		}
		// Codex is done for now, but not with what still needs an approval.
		goOn := hold()
		news, from := asks.next(runCtx, spec.Messages)
		goOn()
		if news == "" {
			err = runCtx.Err()
			break
		}
		if from != nil {
			emit(Event{Type: domain.EventRunMessageDelivered, Payload: map[string]any{"id": from.ID}})
		}
		prompt = news
		if assistantText.Len() > 0 {
			assistantText.WriteString("\n\n") // the next turn's reply is another one
		}
		turn.Store(acp.NewTurn())
	}
	if errors.Is(context.Cause(base), ErrIdle) {
		return Result{Status: "failed", Code: CodeIdle, Message: fmt.Sprintf("no output for %s", a.cfg.IdleTimeout)}, nil
	}
	if err != nil && errors.Is(context.Cause(runCtx), ErrOvertime) {
		return failed("E_AGENT_TIMEOUT", fmt.Errorf("%w of %s", ErrOvertime, timeout)), nil
	}
	if errors.Is(err, acp.ErrNoIdle) {
		return failed("E_AGENT_TIMEOUT", err), nil
	}
	if err != nil {
		res := rpcFailure(err, conn.stderr.String())
		if res.Code == "E_AGENT_RPC" {
			// v1 agents answer the prompt with an error when their model fails.
			res.Code = turnErrorCode(err.Error())
		}
		return res, nil
	}
	if stopReason == "cancelled" {
		return Result{Status: "failed", Code: "E_CANCELLED", Message: "prompt cancelled", Usage: usage}, nil
	}

	if assistantText.Len() > 0 {
		emit(Event{Type: "agent.message.complete", Payload: map[string]any{
			"text": assistantText.String(), "role": "assistant",
		}})
	}
	if thoughtText.Len() > 0 {
		emit(Event{Type: "agent.message.complete", Payload: map[string]any{
			"text": thoughtText.String(), "role": "thought",
		}})
	}
	emit(Event{Type: "agent.message", Payload: map[string]any{
		"text": "prompt finished: " + stopReason,
	}})
	if stopReason == "error" {
		// Its last message, emitted above, says what went wrong.
		code := turnErrorCode(lastMessage.String())
		return Result{Status: "failed", Code: code, Message: turnErrorText[code], Usage: usage}, nil
	}
	// Only a turn that ended cleanly leaves the agent fit for the next one.
	keep = key != ""
	return Result{Status: "succeeded", Usage: usage}, nil
}

// open starts the agent process, initializes it and opens or resumes the
// run's session. ok is false when it failed; res then says why.
func (a *ACP) open(runCtx context.Context, spec Spec, emit Emitter, handlers acp.Handlers) (conn *acpConn, resumed bool, res Result, ok bool) {
	// The process outlives the run when it is kept warm, so it is not bound
	// to runCtx; every call below is, and a failed run stops the process.
	procCtx, procCancel := context.WithCancel(context.Background())
	var cmd *exec.Cmd
	var gate *codexGate
	if spec.Isolation != nil {
		argv, env, stop, err := spec.Isolation.Command(spec.Backend, a.cfg.Command, a.cfg.Args, spec)
		if err != nil {
			procCancel()
			return nil, false, failed(CodeIsolation, err), false
		}
		end := procCancel
		procCancel = func() {
			end()
			stop()
		}
		cmd = exec.CommandContext(procCtx, argv[0], argv[1:]...)
		cmd.Env = env
		sandbox.OwnGroup(cmd)
	} else {
		cmd = exec.CommandContext(procCtx, a.cfg.Command, a.cfg.Args...)
		cmd.Env = Environ(a.cfg.Env...)
		for key, value := range spec.Env {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
		cmd.Env = append(cmd.Env, reasoningEnv(spec.Backend, spec.Reasoning)...)
		if asksThroughHook(spec) {
			var err error
			if gate, cmd.Env, err = a.codexGateFor(runCtx, cmd.Env, spec.Workdir, spec.AskTools); err != nil {
				procCancel()
				return nil, false, failed(CodeApprovals, fmt.Errorf("Codex cannot ask for approval: %w", err)), false
			}
			end := procCancel
			procCancel = func() {
				end()
				gate.stop()
			}
		}
	}
	cmd.WaitDelay = 3 * time.Second
	if spec.Workdir != "" {
		cmd.Dir = spec.Workdir
	}

	stdin, err := cmd.StdinPipe()
	if err != nil {
		procCancel()
		return nil, false, failed("E_AGENT_START", err), false
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		procCancel()
		return nil, false, failed("E_AGENT_START", err), false
	}
	stderr := &syncBuffer{}
	cmd.Stderr = stderr

	if err := cmd.Start(); err != nil {
		procCancel()
		return nil, false, failed("E_AGENT_START", err), false
	}

	a.cfg.Logger.Info("acp process started", "command", a.cfg.Command, "pid", cmd.Process.Pid)
	conn = &acpConn{gate: gate, isolated: spec.Isolation != nil, cmd: cmd, cancel: procCancel, stderr: stderr, workdir: spec.Workdir, started: time.Now()}
	client := acp.NewClient(stdin, stdout, handlers)
	conn.client = client
	fail := func(r Result) (*acpConn, bool, Result, bool) {
		conn.stop()
		return nil, false, r, false
	}

	negotiated, caps, err := acp.Initialize(runCtx, client, a.cfg.Protocol, clientInfo)
	if agentGone(err) {
		// "connection closed: EOF" says nothing; say what exited and why.
		msg := startupFailure(cmd, waitExit(cmd, 2*time.Second), stderr.String())
		return fail(Result{Status: "failed", Code: "E_AGENT_START", Message: msg})
	}
	if err != nil {
		return fail(rpcFailure(err, stderr.String()))
	}
	conn.negotiated, conn.caps = negotiated, caps

	a.cfg.Logger.Info("acp initialize ok", "protocol", negotiated, "mcpHttp", caps.MCPHTTP)
	mcpServers := a.mcpServersFor(caps, spec.MCPServers)
	var opened json.RawMessage // the agent's answer, which lists its models
	// An interrupted attempt is continued only by an agent that declares it
	// can load sessions. Chat turns keep trying, as they always have.
	if spec.Resume && spec.SessionID != "" && !caps.LoadSession {
		emit(Event{Type: "run.resume_skipped", Payload: map[string]any{"reason": "unsupported", "sessionId": spec.SessionID}})
	} else if spec.SessionID != "" {
		if raw, err := acp.ResumeSession(runCtx, client, negotiated, spec.SessionID, cwdOrDot(spec.Workdir), mcpServers); err != nil {
			a.cfg.Logger.Warn("acp session load failed; starting new", "session", spec.SessionID, "err", err)
			if spec.Resume {
				emit(Event{Type: "run.resume_skipped", Payload: map[string]any{"reason": "load_failed", "sessionId": spec.SessionID, "error": err.Error()}})
			}
		} else {
			conn.sessionID = spec.SessionID
			resumed = true
			opened = raw
		}
	}
	if conn.sessionID == "" {
		sessionID, raw, err := acp.NewSession(runCtx, client, negotiated, cwdOrDot(spec.Workdir), mcpServers)
		if err != nil {
			return fail(rpcFailure(err, stderr.String()))
		}
		conn.sessionID = sessionID
		a.leaveAutoMode(runCtx, client, sessionID, raw)
		opened = raw
	}
	conn.models = modelsOf(opened)
	return conn, resumed, Result{}, true
}

// leaveAutoMode moves a new session out of a permission mode in which the
// agent decides by itself whether a tool may run. Claude Code's "auto" mode
// needs a safety check that does not run in an ACP session, so it denies
// every tool call; in "default" the agent asks, and the request reaches
// agentd's approval policy, which is where Tandemesh decides. Modes the
// user chose deliberately (accept edits, bypass) are left alone.
func (a *ACP) leaveAutoMode(ctx context.Context, client *acp.Client, sessionID string, created json.RawMessage) {
	current, switched, err := acp.LeaveAutoMode(ctx, client, sessionID, created)
	switch {
	case err != nil:
		a.cfg.Logger.Warn("acp could not leave auto permission mode; tools may be denied", "err", err)
	case switched:
		a.cfg.Logger.Info("acp session moved from auto to default permission mode")
	default:
		// Says which permission mode a session runs in when tools are denied.
		a.cfg.Logger.Info("acp session permission mode", "mode", current)
	}
}

// mcpServersFor keeps HTTP MCP servers for agents that speak HTTP and
// bridges them over stdio for the rest: older adapters reject an HTTP
// server outright, failing the whole session.
func (a *ACP) mcpServersFor(caps acp.Capabilities, servers []MCPServer) []MCPServer {
	if caps.MCPHTTP {
		return servers
	}
	out := make([]MCPServer, 0, len(servers))
	for _, s := range servers {
		if s.URL == "" {
			out = append(out, s)
			continue
		}
		if a.cfg.MCPBridge != nil {
			if bridged, ok := a.cfg.MCPBridge(s); ok {
				out = append(out, bridged)
				continue
			}
		}
		a.cfg.Logger.Warn("agent cannot use HTTP MCP servers; leaving one out", "server", s.Name)
	}
	return out
}

type acpEventState struct {
	chunks map[string]bool
	tools  map[string]bool
	// outputs is what each running tool has printed so far.
	outputs map[string]string
	workdir string
}

// handleUpdate turns a session update into run events.
func handleUpdate(u acp.Update, emit Emitter, state *acpEventState) {
	switch u.Type {
	case acp.UpdateMessageChunk:
		state.chunks[u.MessageID] = true
		emit(Event{Type: "agent.message", Payload: map[string]any{"text": u.Text, "chunk": true, "messageId": u.MessageID}})
	case acp.UpdateMessage:
		// v2 agents repeat a streamed message whole once it is done.
		if u.MessageID != "" && state.chunks[u.MessageID] {
			return
		}
		if u.Text != "" {
			emit(Event{Type: "agent.message", Payload: map[string]any{"text": u.Text, "chunk": true, "messageId": u.MessageID}})
		}
	case acp.UpdateThoughtChunk:
		emit(Event{Type: "agent.message", Payload: map[string]any{"text": u.Text, "role": "thought", "chunk": true}})
	case acp.UpdateToolCall:
		state.tools[u.ToolCallID] = true
		emit(Event{Type: "tool.call", Payload: map[string]any{
			"name": u.ToolName, "args": u.ToolArgs, "kind": u.ToolKind, "toolCallId": u.ToolCallID,
		}})
	case acp.UpdateToolCallUpdate:
		if !state.tools[u.ToolCallID] {
			state.tools[u.ToolCallID] = true
			emit(Event{Type: "tool.call", Payload: map[string]any{
				"name": u.Title, "kind": u.ToolKind, "toolCallId": u.ToolCallID,
			}})
		}
		output := u.ToolOutput
		if files := editedFiles(u.Raw, state.workdir); files != "" {
			output = files
		}
		switch u.Status {
		case "completed", "failed":
			// An update carries only what changed: a tool that printed as it
			// ran may end without repeating it.
			if output == "" {
				output = state.outputs[u.ToolCallID]
			}
			delete(state.outputs, u.ToolCallID)
		default:
			// A terminal's content is a reference to it, not its output.
			if output != "" && !strings.HasPrefix(output, `[{"type":"terminal"`) {
				state.outputs[u.ToolCallID] = output
			}
		}
		emit(Event{Type: "tool.result", Payload: map[string]any{
			"status": u.Status, "output": output, "toolCallId": u.ToolCallID,
		}})
	case acp.UpdateState:
		emit(Event{Type: "agent.state", Payload: map[string]any{"state": u.State, "stopReason": u.StopReason}})
	case acp.UpdatePlan, "plan_update":
		if steps := planSteps(u.Raw); len(steps) > 0 {
			emit(Event{Type: "agent.plan", Payload: map[string]any{"steps": steps}})
		}
	}
}

// editedFiles names the files a tool call changed, one a line, when diffs are
// all its content: the changes themselves are in the run's diff. It is empty
// for a call that also says something.
func editedFiles(raw json.RawMessage, workdir string) string {
	var update struct {
		Content []struct {
			Type    string `json:"type"`
			Path    string `json:"path"`
			Changes []struct {
				Operation string `json:"operation"`
				Path      string `json:"path"`
			} `json:"changes"`
		} `json:"content"`
	}
	if json.Unmarshal(raw, &update) != nil {
		return ""
	}
	var files []string
	add := func(path, operation string) {
		if path = relativeTo(workdir, path); path == "" {
			return
		}
		if operation != "" && operation != "modify" {
			path += " (" + operation + ")"
		}
		if !slices.Contains(files, path) {
			files = append(files, path)
		}
	}
	for _, block := range update.Content {
		if block.Type != "diff" {
			return ""
		}
		add(block.Path, "")
		for _, change := range block.Changes {
			add(change.Path, change.Operation)
		}
	}
	return strings.Join(files, "\n")
}

// relativeTo shortens a path inside dir, which an agent may name by its real
// path. Others stay as they are.
func relativeTo(dir, path string) string {
	if dir == "" || !filepath.IsAbs(path) {
		return path
	}
	dirs := []string{dir}
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dirs = append(dirs, real)
	}
	for _, d := range dirs {
		if rel, err := filepath.Rel(d, path); err == nil && filepath.IsLocal(rel) {
			return filepath.ToSlash(rel)
		}
	}
	return path
}

// planSteps reads the steps of a plan update, which always lists the whole
// plan. v2 agents nest the entries under plan.
func planSteps(raw json.RawMessage) []map[string]any {
	type entry struct {
		Content string `json:"content"`
		Status  string `json:"status"`
	}
	var update struct {
		Entries []entry `json:"entries"`
		Plan    struct {
			Entries []entry `json:"entries"`
		} `json:"plan"`
	}
	if json.Unmarshal(raw, &update) != nil {
		return nil
	}
	entries := update.Entries
	if len(entries) == 0 {
		entries = update.Plan.Entries
	}
	steps := make([]map[string]any, 0, len(entries))
	for _, e := range entries {
		if strings.TrimSpace(e.Content) != "" {
			steps = append(steps, map[string]any{"text": e.Content, "status": e.Status})
		}
	}
	return steps
}

// reasoningEnv maps the run's reasoning level to backend process settings.
func reasoningEnv(backend, level string) []string {
	level = strings.ToLower(strings.TrimSpace(level))
	if level == "" {
		return nil
	}
	env := []string{"TANDEMESH_REASONING=" + level}
	switch strings.ToLower(backend) {
	case "claude":
		tokens := map[string]string{"low": "1024", "medium": "4096", "high": "8192"}[level]
		if tokens != "" {
			env = append(env, "MAX_THINKING_TOKENS="+tokens)
		}
	case "codex":
		env = append(env, "CODEX_REASONING_EFFORT="+level)
	}
	return env
}

func (a *ACP) handleRequest(ctx context.Context, spec Spec, method string, params json.RawMessage) (any, *acp.Error) {
	if spec.Isolation != nil && strings.HasPrefix(method, "fs/") {
		// These are read and written out here, past the walls.
		return nil, &acp.Error{Code: -32601, Message: "not available in an isolated run: " + method}
	}
	switch method {
	case "session/request_permission":
		if question, options, ok := acp.PermissionQuestion(params); ok && spec.Ask != nil {
			answer, err := spec.Ask(ctx, question, options)
			if err != nil {
				return nil, &acp.Error{Code: -32603, Message: err.Error()}
			}
			return acp.PermissionQuestionOutcome(params, answer), nil
		}
		tool, command := acp.PermissionRequest(params)
		allow := true
		if spec.Approve != nil && ShouldAsk(tool, spec.AskTools) {
			ok, err := spec.Approve(ctx, tool, command, RiskFor(tool))
			if err != nil || !ok {
				allow = false
			}
		}
		return acp.PermissionOutcome(params, allow), nil
	case "fs/read_text_file":
		var req struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal(params, &req); err != nil {
			return nil, &acp.Error{Code: -32602, Message: "invalid params"}
		}
		path, err := a.resolve(spec, req.Path)
		if err != nil {
			return nil, &acp.Error{Code: -32001, Message: err.Error()}
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, &acp.Error{Code: -32002, Message: err.Error()}
		}
		return map[string]any{"content": string(data)}, nil
	case "fs/write_text_file":
		var req struct {
			Path    string `json:"path"`
			Content string `json:"content"`
		}
		if err := json.Unmarshal(params, &req); err != nil {
			return nil, &acp.Error{Code: -32602, Message: "invalid params"}
		}
		path, err := a.resolve(spec, req.Path)
		if err != nil {
			return nil, &acp.Error{Code: -32001, Message: err.Error()}
		}
		if err := os.WriteFile(path, []byte(req.Content), 0o644); err != nil {
			return nil, &acp.Error{Code: -32003, Message: err.Error()}
		}
		return map[string]any{}, nil
	default:
		return nil, &acp.Error{Code: -32601, Message: "method not supported by " + brand.Name + ": " + method}
	}
}

// resolve confines fs access to the run workdir.
func (a *ACP) resolve(spec Spec, path string) (string, error) {
	if spec.Workdir == "" {
		return path, nil
	}
	root, err := filepath.Abs(spec.Workdir)
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if abs != root && !strings.HasPrefix(abs, root+string(os.PathSeparator)) {
		return "", fmt.Errorf("path outside workdir: %s", path)
	}
	return abs, nil
}

// ShouldAsk reports whether a tool call matches the agent's ask policy.
// Matching is a case-insensitive substring test so policies like "push" cover
// titles such as "Run git push".
func ShouldAsk(tool string, ask []string) bool {
	lower := strings.ToLower(tool)
	for _, pattern := range ask {
		pattern = strings.ToLower(strings.TrimSpace(pattern))
		if pattern != "" && strings.Contains(lower, pattern) {
			return true
		}
	}
	return false
}

// RiskFor classifies a tool call for the approval card.
func RiskFor(tool string) string {
	lower := strings.ToLower(tool)
	for _, word := range []string{"push", "delete", "drop", "merge", "deploy", "rm ", "sudo"} {
		if strings.Contains(lower, word) {
			return "high"
		}
	}
	return "medium"
}

func cwdOrDot(dir string) string {
	if dir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "."
		}
		return wd
	}
	return dir
}

func failed(code string, err error) Result {
	return Result{Status: "failed", Code: code, Message: err.Error()}
}

var turnErrorText = map[string]string{
	domain.CodeAgentError:       "the agent ended its turn with an error",
	domain.CodeModelRateLimit:   "the model service had too many requests: try again later",
	domain.CodeModelUnavailable: "the model service could not be reached or failed: try again later",
	domain.CodeModelAuth:        "the model service refused the login: sign the agent in again on its machine",
	domain.CodeModelQuota:       "the model service's quota is used up: raise it, or wait until it resets",
	domain.CodeModelContext:     "the conversation is too long for the model: start a new one, or split the task",
	domain.CodeModelNotFound:    "the model does not exist or this account may not use it: choose another one for the agent",
}

// turnErrorSigns are what agents say about each model failure, most telling
// first: a used-up quota is often a 429 too, and a missing model a 404 that
// speaks of access.
var turnErrorSigns = []struct {
	code  string
	signs []string
}{
	{domain.CodeModelQuota, []string{"402 payment required", "budget exceeded", "insufficient_quota", "usage limit", "credit balance is too low", "exceeded your current quota", "billing_error"}},
	{domain.CodeModelContext, []string{"context_length_exceeded", "context window", "maximum context length", "prompt is too long", "input is too long"}},
	{domain.CodeModelNotFound, []string{"model_not_found", "model not found", "no such model", "model is not supported", "there's an issue with the selected model", "unknown model"}},
	{domain.CodeModelAuth, []string{"401 unauthorized", "authentication required", "authentication_error", "authentication fails", "invalid_api_key", "invalid api key", "incorrect api key", "api key is missing", "api key not valid", "missing or not configured", "please run /login"}},
	{domain.CodeModelRateLimit, []string{"429 too many requests", "rate_limit", "rate limit", "too many requests"}},
	{domain.CodeModelUnavailable, []string{"overloaded", "server_error", "internal server error", "bad gateway", "service unavailable", "gateway timeout", "stream disconnected", "error sending request", "connection refused", "connection reset", "econnreset", "etimedout", "enotfound", "fetch failed"}},
}

// turnErrorCode tells the errors that need a person from those that may pass
// by themselves. Agents report a model failure only as text, at the end of
// what they said; anything unknown may pass.
// IsModelFailure tells whether what an agent said last, in a turn that ended
// in an error, is its report of a known model failure rather than a reply.
func IsModelFailure(said string) bool {
	return turnErrorCode(said) != domain.CodeAgentError
}

func turnErrorCode(said string) string {
	const tail = 1000
	said = strings.ToLower(said[max(0, len(said)-tail):])
	for _, known := range turnErrorSigns {
		for _, sign := range known.signs {
			if strings.Contains(said, sign) {
				return known.code
			}
		}
	}
	return domain.CodeAgentError
}

func rpcFailure(err error, stderr string) Result {
	code := "E_AGENT_RPC"
	if err == context.DeadlineExceeded || err == context.Canceled {
		code = "E_AGENT_TIMEOUT"
	}
	msg := err.Error()
	if stderr != "" {
		msg += ": " + strings.TrimSpace(stderr)
	}
	return Result{Status: "failed", Code: code, Message: msg}
}

// usageOf is what the turn spent, as its agent reported it; nil when the
// agent does not report usage.
func usageOf(turn *acp.Turn) *Usage {
	spent := turn.Usage()
	if spent == nil {
		return nil
	}
	return &Usage{
		InputTokens: spent.InputTokens, OutputTokens: spent.OutputTokens,
		CacheReadTokens: spent.CachedReadTokens, CacheWriteTokens: spent.CachedWriteTokens,
		Model: spent.Model,
	}
}

// add sums what the turns of a run spent.
func (u *Usage) add(more *Usage) *Usage {
	if u == nil || more == nil {
		return cmp.Or(u, more)
	}
	return &Usage{
		InputTokens: u.InputTokens + more.InputTokens, OutputTokens: u.OutputTokens + more.OutputTokens,
		CacheReadTokens: u.CacheReadTokens + more.CacheReadTokens, CacheWriteTokens: u.CacheWriteTokens + more.CacheWriteTokens,
		Model: cmp.Or(more.Model, u.Model),
	}
}
