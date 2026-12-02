package main

import (
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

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
	_ = a.cmd.Process.Kill()
	_, _ = a.cmd.Process.Wait()
}
