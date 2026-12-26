package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/OpenSlash/tandemesh/internal/ptyhost"
	"github.com/OpenSlash/tandemesh/internal/termstatus"
)

type terminalLease struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspaceId"`
	Shell       string `json:"shell"`
	Cwd         string `json:"cwd"`
	Cols        int    `json:"cols"`
	Rows        int    `json:"rows"`
	// Starts tells this start of the terminal from the ones before it was
	// reopened; nil from an older plane.
	Starts *int `json:"starts"`
	// Run is typed once the shell is at its prompt.
	Run string `json:"run"`
}

// shellID names one start of a terminal: the host keeps its shell under it,
// and what agentd says about it carries the start, so that a shell from
// before a reopening never passes for the one after.
func (t terminalLease) shellID() string {
	if t.Starts == nil {
		return t.ID
	}
	return t.ID + "." + strconv.Itoa(*t.Starts)
}

// leaseOf is the reverse; a shell of an older agentd or plane has no start.
func leaseOf(shellID string) terminalLease {
	if id, start, ok := strings.Cut(shellID, "."); ok {
		if n, err := strconv.Atoi(start); err == nil {
			return terminalLease{ID: id, Starts: &n}
		}
	}
	return terminalLease{ID: shellID}
}

func (t terminalLease) newerThan(other terminalLease) bool {
	return t.Starts != nil && (other.Starts == nil || *t.Starts > *other.Starts)
}

// terminalURL is where the plane hears about the shell.
func terminalURL(plane, shellID, what string) string {
	t := leaseOf(shellID)
	u := strings.TrimRight(plane, "/") + "/api/v1/agentd/terminals/" + t.ID + "/" + what
	if t.Starts != nil {
		u += "?starts=" + strconv.Itoa(*t.Starts)
	}
	return u
}

type terminalInputChunk struct {
	Seq  int    `json:"seq"`
	Data string `json:"data"`
}

// terminalPoll is one input poll: pending input and the size the viewer
// wants (zero from a plane that does not send it).
type terminalPoll struct {
	Inputs []terminalInputChunk `json:"inputs"`
	Cols   int                  `json:"cols"`
	Rows   int                  `json:"rows"`
	// CloseIfIdle: the terminal's session was archived.
	CloseIfIdle bool `json:"closeIfIdle,omitempty"`
}

type terminalSize struct{ cols, rows int }

// terminalLoop starts shells for terminals the plane opens on this
// machine, and first resumes relaying the ones the host kept while agentd
// was away. It returns once every relay has let go of its shell.
func terminalLoop(ctx context.Context, c *http.Client, plane, machineID string, th *terminalHost, kept []ptyhost.Shell, log *slog.Logger) {
	type relay struct {
		lease terminalLease
		stop  context.CancelFunc
		done  chan struct{}
	}
	var mu sync.Mutex
	active := map[string]*relay{}
	var relays sync.WaitGroup
	defer relays.Wait()
	start := func(t terminalLease, resume bool, offset int64) {
		mu.Lock()
		defer mu.Unlock()
		before := active[t.ID]
		if before != nil && !t.newerThan(before.lease) {
			return
		}
		rctx, stop := context.WithCancel(ctx)
		r := &relay{lease: t, stop: stop, done: make(chan struct{})}
		active[t.ID] = r
		relays.Go(func() {
			defer func() {
				stop()
				close(r.done)
				mu.Lock()
				if active[t.ID] == r {
					delete(active, t.ID)
				}
				mu.Unlock()
			}()
			if before != nil {
				// Reopened before its old shell was seen to end.
				before.stop()
				<-before.done
			}
			runTerminal(rctx, c, plane, t, th, resume, offset, log)
		})
	}
	th.offsets.keepOnly(kept)
	for _, sh := range kept {
		// Without a saved offset, resume at the end: replaying the buffer
		// would repeat output the plane already has.
		offset, ok := th.offsets.get(sh.ID)
		if !ok {
			offset = sh.End
		}
		start(leaseOf(sh.ID), true, offset)
	}
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			req, _ := http.NewRequestWithContext(ctx, http.MethodGet, plane+"/api/v1/agentd/terminals?machineId="+machineID, nil)
			resp, err := c.Do(req)
			if err != nil {
				continue
			}
			var body struct {
				Items []terminalLease `json:"items"`
			}
			err = json.NewDecoder(resp.Body).Decode(&body)
			resp.Body.Close()
			if err != nil {
				continue
			}
			for _, t := range body.Items {
				start(t, false, 0)
			}
		}
	}
}

// hostShell is a terminal's shell in the host, through the stream that
// follows it; the stream is replaced when agentd reattaches.
type hostShell struct {
	mu     sync.Mutex
	stream *ptyhost.Stream
}

func (h *hostShell) current() *ptyhost.Stream {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.stream
}

func (h *hostShell) swap(s *ptyhost.Stream) {
	h.mu.Lock()
	h.stream = s
	h.mu.Unlock()
}

func (h *hostShell) Write(p []byte) error { return h.current().Input(p) }
func (h *hostShell) Close() error         { return h.current().Close() }
func (h *hostShell) CloseIfIdle() error   { return h.current().CloseIfIdle() }
func (h *hostShell) Resize(cols, rows uint16) error {
	return h.current().Resize(int(cols), int(rows))
}

// truncatedNote marks, in the terminal's history, output the host could
// not keep while agentd was away.
const truncatedNote = "\r\n\x1b[2m[Tandemesh: some output from while the terminal was disconnected is missing]\x1b[0m\r\n"

// runTerminal relays one shell between the host and the plane. A resumed
// terminal reattaches at offset instead of starting a shell. When agentd
// stops, the shell stays in the host; it ends when the plane closes the
// terminal or the shell exits.
func runTerminal(ctx context.Context, c *http.Client, plane string, t terminalLease, th *terminalHost, resume bool, offset int64, log *slog.Logger) {
	id := t.shellID()
	host, err := th.ensure()
	var stream *ptyhost.Stream
	if err == nil {
		if resume {
			stream, err = host.Attach(id, offset)
		} else {
			shell := strings.TrimSpace(t.Shell)
			if shell == "" {
				shell = defaultShell()
			}
			cwd := terminalDir(t.Cwd)
			stream, err = host.Open(id, terminalCommand(shell), cwd, t.Cols, t.Rows)
			if err == nil {
				log.Info("terminal started", "terminal", t.ID, "shell", shell, "cwd", cwd)
			}
		}
	}
	if err != nil {
		log.Warn("terminal start", "terminal", t.ID, "resume", resume, "err", err)
		terminalState(ctx, c, plane, t, "exited", intPtr(1))
		return
	}
	go th.dropOld(ctx, host, t)
	if resume {
		log.Info("terminal resumed", "terminal", t.ID, "offset", offset)
	} else {
		terminalState(ctx, c, plane, t, "running", nil)
	}

	sh := &hostShell{stream: stream}
	link := newTerminalLink(c, plane, id, log)
	inputCtx, stopInput := context.WithCancel(ctx)
	defer stopInput()
	go link.serveInput(inputCtx, sh, terminalSize{t.Cols, t.Rows}, sh.Write)
	// Stopping agentd only lets go of the shell.
	go func() {
		<-ctx.Done()
		_ = sh.current().Detach()
	}()

	var prompt *atPrompt
	if t.Run != "" && !resume {
		prompt = newAtPrompt(func() {
			if err := sh.Write([]byte(t.Run + "\r")); err != nil {
				log.Warn("continue the terminal's agent", "terminal", t.ID, "err", err)
			}
		})
		defer prompt.stop()
	}
	var status termstatus.Parser
	for {
		f, err := sh.current().Recv()
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			// The host cut this follower off, or went away: follow again
			// from the last offset relayed. A host that is gone took the
			// shell with it.
			next, _ := th.offsets.get(id)
			again, attachErr := host.Attach(id, next)
			if attachErr != nil {
				log.Warn("terminal lost", "terminal", t.ID, "err", err, "reattach", attachErr)
				th.offsets.forget(id)
				terminalState(ctx, c, plane, t, "exited", nil)
				return
			}
			sh.swap(again)
			continue
		}
		switch f.Type {
		case "output":
			if prompt != nil {
				prompt.output()
			}
			if err := relayTerminalOutput(ctx, link, th.offsets, id, f, &status, sh.Write); err != nil {
				if errors.Is(err, errTerminalClosed) {
					_ = sh.Close()
				}
				return
			}
		case "exited":
			stopInput()
			th.offsets.forget(id)
			if err := host.Forget(id); err != nil {
				log.Debug("forget shell", "terminal", t.ID, "err", err)
			}
			terminalState(ctx, c, plane, t, "exited", f.Code)
			return
		case "idle":
			log.Info("terminal of an archived session", "terminal", t.ID, "closed", f.Closed)
		}
	}
}

// A replay may be the entire host ring rather than a small live read.
// Bound JSON frames (including escaped control characters) and remember
// progress after each confirmed chunk, not after an unconfirmed write.
func relayTerminalOutput(ctx context.Context, link *terminalLink, offsets *terminalOffsets, id string, f ptyhost.Frame, status *termstatus.Parser, write func([]byte) error) error {
	if f.Truncated {
		if err := link.sendOutput(ctx, truncatedNote); err != nil {
			return err
		}
		offsets.set(id, f.Offset)
	}
	at := f.Offset
	for len(f.Data) > 0 {
		n := min(32<<10, len(f.Data))
		if n < len(f.Data) {
			for n > 0 && !utf8.RuneStart(f.Data[n]) {
				n--
			}
			if n == 0 {
				n = min(32<<10, len(f.Data))
			}
		}
		data := f.Data[:n]
		if err := link.sendOutput(ctx, string(data)); err != nil {
			return err
		}
		at += int64(n)
		offsets.set(id, at)
		// Sent output is not sent again, so its status goes along even when stopping.
		settle, done := outlast(ctx, stopGrace)
		reportProgramStatus(settle, link.c, link.plane, id, status.Feed(data), write, link.log)
		done()
		f.Data = f.Data[n:]
	}
	return nil
}

func terminalCommand(shell string) string {
	fields := strings.Fields(shell)
	if len(fields) == 0 {
		return shell
	}
	base := strings.Trim(fields[0], `"`)
	if strings.HasSuffix(strings.ToLower(base), ".exe") {
		// A bare name would be looked up in the working directory, not on PATH.
		if !filepath.IsAbs(base) {
			if path, err := exec.LookPath(base); err == nil {
				return `"` + path + `"` + strings.TrimPrefix(strings.TrimSpace(shell), fields[0])
			}
		}
		return shell
	}
	if path, err := exec.LookPath(base); err == nil && strings.HasSuffix(strings.ToLower(path), ".exe") {
		return shell
	}
	cmdPath, err := exec.LookPath("cmd.exe")
	if err != nil {
		return shell
	}
	return `"` + cmdPath + `" /k ` + shell
}
func defaultShell() string {
	if runtime.GOOS == "windows" {
		for _, name := range []string{"cmd.exe", "pwsh.exe", "powershell.exe"} {
			if path, err := exec.LookPath(name); err == nil {
				if name == "cmd.exe" {
					return path + " /k chcp 65001>nul"
				}
				return path
			}
		}
		return "cmd.exe"
	}
	if sh := os.Getenv("SHELL"); sh != "" {
		return sh
	}
	return "/bin/sh"
}

func terminalInputs(ctx context.Context, c *http.Client, plane, id string) (terminalPoll, bool, error) {
	var poll terminalPoll
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, terminalURL(plane, id, "input"), nil)
	resp, err := c.Do(req)
	if err != nil {
		return poll, false, err
	}
	defer resp.Body.Close()
	// Gone: closed. Not found: the plane no longer knows it.
	if resp.StatusCode == http.StatusGone || resp.StatusCode == http.StatusNotFound {
		return poll, true, nil
	}
	if resp.StatusCode != http.StatusOK {
		return poll, false, fmt.Errorf("status %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(&poll); err != nil {
		return poll, false, err
	}
	return poll, false, nil
}

func terminalOutput(ctx context.Context, c *http.Client, plane, id string, frame terminalLinkFrame) error {
	payload := struct {
		Data    string `json:"data"`
		Receipt string `json:"receipt,omitempty"`
	}{frame.Data, frame.Receipt}
	for {
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, terminalURL(plane, id, "output"), bytes.NewReader(raw))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := c.Do(req)
		if err != nil {
			return err
		}
		if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
			resp.Body.Close()
			return errTerminalClosed
		}
		if resp.StatusCode == http.StatusBadRequest && payload.Receipt != "" {
			var failure struct {
				Error struct {
					Code    string `json:"code"`
					Message string `json:"message"`
				} `json:"error"`
			}
			err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&failure)
			resp.Body.Close()
			// Older planes reject unknown fields before writing anything. Only
			// this precise response permits retry without a receipt.
			if err == nil && failure.Error.Code == "E_BODY" && failure.Error.Message == `json: unknown field "receipt"` {
				payload.Receipt = ""
				continue
			}
			return fmt.Errorf("terminal output status %d", resp.StatusCode)
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return fmt.Errorf("terminal output status %d", resp.StatusCode)
		}
		_, err = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		return err
	}
}

// reportProgramStatus answers status probes in the terminal and sends the
// reports and prompt marks to the plane, in the order they appeared.
func reportProgramStatus(ctx context.Context, c *http.Client, plane, id string, events []termstatus.Event,
	write func([]byte) error, log *slog.Logger) {
	var updates []termstatus.Event
	for _, e := range events {
		if e.Probe {
			if err := write([]byte(termstatus.ProbeReply)); err != nil {
				log.Debug("terminal status probe reply", "terminal", id, "err", err)
			}
			continue
		}
		updates = append(updates, e)
	}
	if len(updates) == 0 {
		return
	}
	raw, err := json.Marshal(map[string]any{"events": updates})
	if err != nil {
		return
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, terminalURL(plane, id, "status"), bytes.NewReader(raw))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		// Status is best-effort; the output itself already went through.
		log.Debug("terminal status", "terminal", id, "err", err)
		return
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
}

func terminalState(ctx context.Context, c *http.Client, plane string, t terminalLease, status string, code *int) {
	raw, _ := json.Marshal(map[string]any{"status": status, "exitCode": code})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, terminalURL(plane, t.shellID(), "state"), bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		return
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
}

func intPtr(v int) *int { return &v }

// terminalDir is the requested directory when it exists here, else the home
// directory, as a new terminal window opens.
func terminalDir(requested string) string {
	if dir := strings.TrimSpace(requested); dir != "" {
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			return dir
		}
	}
	home, _ := os.UserHomeDir() // empty keeps the daemon's own directory
	return home
}
