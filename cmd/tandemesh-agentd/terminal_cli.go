package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/termcli"
)

const (
	terminalCLIEvery = 5 * time.Second
	// terminalCLIGone is how many looks in a row must miss a CLI before its
	// terminal is said to have none. One being resumed takes a moment to
	// start, and a computer shutting down ends it before its shell.
	terminalCLIGone = 3
)

// terminalCLIs remembers what the plane was told runs in each terminal.
type terminalCLIs struct {
	told   map[string]string
	missed map[string]int
}

// changed says whether the plane should hear about what was seen.
func (c *terminalCLIs) changed(id string, seen *domain.TerminalCLI) bool {
	key := ""
	if seen != nil {
		key = fmt.Sprintf("%+v", *seen)
	}
	told, known := c.told[id]
	if known && told == key {
		delete(c.missed, id)
		return false
	}
	if seen == nil {
		if c.missed[id]++; c.missed[id] < terminalCLIGone {
			return false
		}
	}
	delete(c.missed, id)
	c.told[id] = key
	return true
}

// terminalCLILoop tells the plane which agent CLI runs in each terminal and
// on which conversation, while it runs: a crash or a restart of the computer
// leaves no time for it.
func terminalCLILoop(ctx context.Context, c *http.Client, plane string, th *terminalHost, log *slog.Logger) {
	state := terminalCLIs{told: map[string]string{}, missed: map[string]int{}}
	ticker := time.NewTicker(terminalCLIEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		pids := map[string]int{}
		for _, sh := range th.kept() {
			if !sh.Exited && sh.Pid > 0 {
				pids[sh.ID] = sh.Pid
			}
		}
		for id := range state.told {
			if pids[id] == 0 {
				delete(state.told, id)
			}
		}
		if len(pids) == 0 {
			continue
		}
		running, err := termcli.Running(ctx)
		if err != nil {
			log.Debug("look for agent CLIs in terminals", "err", err)
			continue
		}
		for id, pid := range pids {
			seen := running.CLI(pid)
			if !state.changed(id, seen) {
				continue
			}
			if err := reportTerminalCLI(ctx, c, plane, id, seen); err != nil {
				log.Debug("report a terminal's agent CLI", "terminal", id, "err", err)
				delete(state.told, id)
			}
		}
	}
}

func reportTerminalCLI(ctx context.Context, c *http.Client, plane, id string, cli *domain.TerminalCLI) error {
	raw, err := json.Marshal(map[string]any{"cli": cli})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, terminalURL(plane, id, "cli"), bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	// An older plane has no such route; asking again would not help.
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNotFound {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return nil
}

// atPrompt runs do once, when a new shell's output pauses: it then waits at
// its prompt. A shell that prints nothing gets it after a while anyway.
type atPrompt struct {
	mu    sync.Mutex
	timer *time.Timer
	done  bool
}

func newAtPrompt(do func()) *atPrompt {
	a := &atPrompt{}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.timer = time.AfterFunc(8*time.Second, func() {
		a.mu.Lock()
		again := a.done
		a.done = true
		a.mu.Unlock()
		if !again {
			do()
		}
	})
	return a
}

func (a *atPrompt) output() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.done {
		a.timer.Reset(500 * time.Millisecond)
	}
}

func (a *atPrompt) stop() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.done = true
	a.timer.Stop()
}
