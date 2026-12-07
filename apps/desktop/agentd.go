package main

import (
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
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
		// Quitting should not wait for runs to finish: they are handed back
		// at once and resume on the next launch.
		"-drain", "0s",
	)
	// Passed through the environment so the tokens stay out of process listings.
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		log.Printf("start agentd: %v", err)
		return nil
	}
	if err := attachToJob(cmd); err != nil {
		log.Printf("attach agentd job: %v", err)
	}
	return &localAgentd{cmd: cmd}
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
