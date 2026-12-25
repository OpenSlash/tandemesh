package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// What quitting does with the terminals of this computer (ADR 0008). A
// shell at its prompt is always kept: it costs nothing.
const (
	quitAsk  = "ask" // about running programs only
	quitKeep = "keep"
	quitEnd  = "end"
)

var (
	// keepTerminals is set by the update paths before they quit: the app
	// comes back at once.
	keepTerminals atomic.Bool
	// endTerminals is set when the person asked, on quitting, to end them.
	endTerminals atomic.Bool
	asking       atomic.Bool
)

func quitModePath(dataDir string) string { return filepath.Join(dataDir, "terminals-on-quit") }

func quitMode(dataDir string) string {
	raw, err := os.ReadFile(quitModePath(dataDir))
	if mode := strings.TrimSpace(string(raw)); err == nil && slices.Contains([]string{quitKeep, quitEnd}, mode) {
		return mode
	}
	return quitAsk
}

// terminalsOnQuit reads or changes what quitting does with terminals.
func terminalsOnQuit(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPut {
		var body struct {
			Mode string `json:"mode"`
		}
		err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&body)
		if err == nil && !slices.Contains([]string{quitAsk, quitKeep, quitEnd}, body.Mode) {
			err = fmt.Errorf("unknown mode %q", body.Mode)
		}
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if err := os.WriteFile(quitModePath(dataDirPath()), []byte(body.Mode), 0o600); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"mode": quitMode(dataDirPath())})
}

func terminalHostCommand(dataDir string, timeout time.Duration, verb string) ([]byte, error) {
	binary := findAgentdBinary()
	if binary == "" {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, verb, "-state", desktopAgentdState(dataDir))
	cmd.Env = childEnv
	hideConsole(cmd)
	return cmd.Output()
}

// busyTerminals counts the terminals a program runs in.
func busyTerminals(dataDir string) int {
	out, err := terminalHostCommand(dataDir, 3*time.Second, "terminals")
	if err != nil {
		log.Printf("count terminals: %v", err)
		return 0
	}
	var count struct {
		Busy int `json:"busy"`
	}
	if len(out) > 0 && json.Unmarshal(out, &count) != nil {
		log.Printf("count terminals: unexpected answer")
	}
	return count.Busy
}

// stopTerminalsOnQuit ends the shells agentd's terminal host keeps, where
// the person wants that. They outlive the app otherwise.
func stopTerminalsOnQuit(dataDir string) {
	if keepTerminals.Load() || !endTerminals.Load() && quitMode(dataDir) != quitEnd {
		return
	}
	if _, err := terminalHostCommand(dataDir, 5*time.Second, "stop-terminals"); err != nil {
		log.Printf("stop terminals: %v", err)
	}
}

// quit is behind the app's own Quit items. It asks what becomes of programs
// running in terminals. Logging out or shutting the computer down does not
// come through here, so a question never holds that up.
func quit(app *application.App) {
	if quitMode(dataDirPath()) != quitAsk {
		app.Quit()
		return
	}
	if !asking.CompareAndSwap(false, true) {
		return
	}
	go func() {
		busy := busyTerminals(dataDirPath())
		if busy == 0 {
			app.Quit()
			return
		}
		question := app.Dialog.Question().SetTitle(text("quitTitle")).
			SetMessage(text("quitTerminals", "n", strconv.Itoa(busy)))
		question.AddButton(text("quitKeep")).SetAsDefault().OnClick(app.Quit)
		question.AddButton(text("quitEnd")).OnClick(func() {
			endTerminals.Store(true)
			app.Quit()
		})
		question.AddButton(text("cancel")).SetAsCancel().OnClick(func() { asking.Store(false) })
		question.Show()
	}()
}
