package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/OpenSlash/tandemesh/internal/pty"
	"github.com/OpenSlash/tandemesh/internal/termstatus"
)

type terminalLease struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspaceId"`
	Shell       string `json:"shell"`
	Cwd         string `json:"cwd"`
	Cols        int    `json:"cols"`
	Rows        int    `json:"rows"`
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
}

type terminalSize struct{ cols, rows int }

func terminalLoop(ctx context.Context, c *http.Client, plane, machineID string, log *slog.Logger) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	var active sync.Map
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
				if _, loaded := active.LoadOrStore(t.ID, true); loaded {
					continue
				}
				go func(t terminalLease) {
					defer active.Delete(t.ID)
					runTerminal(ctx, c, plane, machineID, t, log)
				}(t)
			}
		}
	}
}

func runTerminal(ctx context.Context, c *http.Client, plane, machineID string, t terminalLease, log *slog.Logger) {
	shell := strings.TrimSpace(t.Shell)
	if shell == "" {
		shell = defaultShell()
	}
	cwd := terminalDir(t.Cwd)
	sess, err := pty.Start(terminalCommand(shell), cwd, uint16(t.Cols), uint16(t.Rows))
	if err != nil {
		log.Warn("terminal start", "terminal", t.ID, "err", err)
		terminalState(ctx, c, plane, t.ID, "exited", intPtr(1))
		return
	}
	log.Info("terminal started", "terminal", t.ID, "shell", shell, "cwd", cwd)
	terminalState(ctx, c, plane, t.ID, "running", nil)

	// Input and probe replies both write to the PTY.
	var writeMu sync.Mutex
	write := func(data []byte) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		_, err := sess.Write(data)
		return err
	}

	link := newTerminalLink(c, plane, t.ID, log)
	outputDone := make(chan struct{})
	go func() {
		defer close(outputDone)
		var status termstatus.Parser
		buf := make([]byte, 32*1024)
		for {
			n, err := sess.Read(buf)
			if n > 0 {
				link.sendOutput(ctx, string(buf[:n]))
				reportProgramStatus(ctx, c, plane, t.ID, status.Feed(buf[:n]), write, log)
			}
			if err != nil {
				return
			}
		}
	}()

	// Input stops with the shell: its output ending means it is gone.
	inputCtx, stopInput := context.WithCancel(ctx)
	go func() {
		select {
		case <-outputDone:
		case <-ctx.Done():
			_ = sess.Close()
		}
		stopInput()
	}()
	go link.serveInput(inputCtx, sess, terminalSize{t.Cols, t.Rows}, write)

	code, waitErr := sess.Wait()
	<-outputDone
	if waitErr != nil {
		log.Warn("terminal wait", "terminal", t.ID, "err", waitErr)
	}
	terminalState(ctx, c, plane, t.ID, "exited", &code)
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
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, plane+"/api/v1/agentd/terminals/"+id+"/input", nil)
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

func terminalOutput(ctx context.Context, c *http.Client, plane, id, data string) {
	raw, _ := json.Marshal(map[string]any{"data": data})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, plane+"/api/v1/agentd/terminals/"+id+"/output", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		return
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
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
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, plane+"/api/v1/agentd/terminals/"+id+"/status", bytes.NewReader(raw))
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

func terminalState(ctx context.Context, c *http.Client, plane, id, status string, code *int) {
	raw, _ := json.Marshal(map[string]any{"status": status, "exitCode": code})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, plane+"/api/v1/agentd/terminals/"+id+"/state", bytes.NewReader(raw))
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
