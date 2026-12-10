package main

import (
	"context"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"
)

// agentdStopWait bounds how long quitting waits for agentd to hand its runs
// back; it starts with -drain 0, so this is only the interrupt reports.
const agentdStopWait = 10 * time.Second

type localAgentd struct {
	cmd *exec.Cmd
}

func findAgentdBinary() string {
	if value := os.Getenv("TANDEMESH_AGENTD_BIN"); value != "" {
		return value
	}
	name := "tandemesh-agentd"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	candidates := []string{
		filepath.Join(filepath.Dir(os.Args[0]), name),
		filepath.Join("..", "..", "bin", name),
	}
	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return ""
}

// agentdHostname is the machine name agentd picks for itself: macOS
// reports the Bonjour name, whose suffix agentd drops.
func agentdHostname() string {
	h, err := os.Hostname()
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(h, ".local")
}

func dataDirPath() string {
	home, err := os.UserConfigDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, "Tandemesh")
}

// desktopAgentdState is the file where the desktop's agentd keeps its machine
// tokens. It used to be agentd's default file, which a standalone agentd on
// the same computer shares: that agentd then registered as the desktop's
// machine. The first launch with its own file takes the tokens along, and
// leaves the shared file to a standalone agentd if one is installed.
func desktopAgentdState(dataDir string) string {
	own := filepath.Join(dataDir, "desktop-agentd.json")
	if _, err := os.Stat(own); err == nil {
		return own
	}
	shared := sharedAgentdState()
	raw, err := os.ReadFile(shared)
	if err != nil {
		return own // nothing to take along: a first launch
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		log.Printf("agentd state: %v; keeping the shared file", err)
		return shared
	}
	if err := os.WriteFile(own, raw, 0o600); err != nil {
		log.Printf("agentd state: %v; keeping the shared file", err)
		return shared
	}
	if !standaloneAgentdInstalled() {
		_ = os.Remove(shared) // the tokens now live in own; a leftover would only be taken by a future standalone agentd
	}
	return own
}

// standaloneAgentdInstalled reports whether the installer put agentd on this
// computer (scripts/install-agentd.sh and .ps1 choose these paths).
func standaloneAgentdInstalled() bool {
	var path string
	if runtime.GOOS == "windows" {
		path = filepath.Join(os.Getenv("LOCALAPPDATA"), "Tandemesh", "tandemesh-agentd.exe")
	} else {
		home, err := os.UserHomeDir()
		if err != nil {
			return true // cannot tell: keep the shared file
		}
		path = filepath.Join(home, ".local", "bin", "tandemesh-agentd")
	}
	_, err := os.Stat(path)
	return err == nil
}

// sharedAgentdState is agentd's own default state file.
func sharedAgentdState() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "tandemesh", "agentd.json")
}

// env carries the credentials agentd registers with.
func startAgentd(planeURL, dataDir string, env []string) *localAgentd {
	binary := findAgentdBinary()
	if binary == "" {
		log.Printf("tandemesh-agentd not found; desktop will run without a local execution host")
		return nil
	}
	workdir := filepath.Join(dataDir, "work")
	_ = os.MkdirAll(workdir, 0o755)
	// Backends and their launchers come from agentd's own detection, so the
	// host reports exactly what it can run. The host is named after the
	// computer; the "desktop" label lets the UI call it "this computer".
	cmd := exec.Command(binary,
		"-plane", planeURL,
		"-labels", "os="+runtime.GOOS+",desktop",
		"-runner", "acp",
		"-workdir", workdir,
		// Tasks that name a repository get their own clone and worktree under
		// ~/.tandemesh instead of running without the code.
		"-workspace",
		"-state", desktopAgentdState(dataDir),
		// Quitting should not wait for runs to finish: they are handed back
		// at once and resume on the next launch.
		"-drain", "0s",
	)
	// Passed through the environment so the tokens stay out of process listings.
	cmd.Env = append(childEnv, env...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	hideConsole(cmd)
	if err := cmd.Start(); err != nil {
		log.Printf("start agentd: %v", err)
		return nil
	}
	if err := attachToJob(cmd); err != nil {
		log.Printf("attach agentd job: %v", err)
	}
	return &localAgentd{cmd: cmd}
}

// keepTerminals is set by the update paths before they quit: the app comes
// back at once, and terminals and the programs in them carry on. Every
// other quit ends them (ADR 0008).
var keepTerminals atomic.Bool

// stopTerminalsOnQuit ends the shells agentd's terminal host keeps, unless
// the app quits to update. A person who quits expects their machine to
// stop running things.
func stopTerminalsOnQuit(dataDir string) {
	if keepTerminals.Load() {
		return
	}
	binary := findAgentdBinary()
	if binary == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "stop-terminals", "-state", desktopAgentdState(dataDir))
	cmd.Env = childEnv
	hideConsole(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		log.Printf("stop terminals: %v: %s", err, out)
	}
}

func (a *localAgentd) Stop() {
	if a == nil || a.cmd == nil || a.cmd.Process == nil {
		return
	}
	done := make(chan struct{})
	go func() {
		_ = a.cmd.Wait() // a non-zero exit is expected after Kill
		close(done)
	}()
	// An interrupt lets agentd hand its runs back, so they resume on the
	// next launch instead of waiting out their lease. Windows cannot send
	// one to another process: agentd is killed there, and the plane takes
	// its runs back when it registers again.
	if err := a.cmd.Process.Signal(os.Interrupt); err == nil {
		select {
		case <-done:
			return
		case <-time.After(agentdStopWait):
			log.Printf("agentd did not stop in %s; killing it", agentdStopWait)
		}
	}
	_ = a.cmd.Process.Kill()
	<-done
}
