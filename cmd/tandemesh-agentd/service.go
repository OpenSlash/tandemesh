package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

// The installer (internal/api/install.go) registers agentd under these
// names; the subcommands below manage what it set up.
const (
	launchdLabel = "dev.tandemesh.agentd"
	systemdUnit  = "tandemesh-agentd.service"
	windowsTask  = "Tandemesh agentd"
)

// runSubcommand handles `tandemesh-agentd status|logs|uninstall`. It
// reports false for anything else, which is the daemon's own flags.
func runSubcommand(args []string, stdout, stderr io.Writer) (bool, int) {
	if len(args) == 0 {
		return false, 0
	}
	switch args[0] {
	case "status":
		return true, cmdStatus(stdout)
	case "logs":
		return true, cmdLogs(stdout, stderr)
	case "wait":
		return true, cmdWait(args[1:], stdout, stderr)
	case "uninstall":
		return true, cmdUninstall(stdout, stderr)
	case "mcp-bridge":
		// Started by agents, not people: relays the plane's MCP server over stdio.
		return true, runMCPBridge(args[1:], os.Stdin, stdout, stderr)
	case "approve-tool":
		// Started by Codex before each tool of a run that asks for approval.
		return true, runApproveTool(args[1:], os.Stdin, stdout, stderr)
	case "live":
		// Started by agentd for a live conversation; also runs one by hand.
		return true, runLive(args[1:], stderr)
	case "pty-host":
		// Started by agentd: holds terminal shells across its restarts.
		return true, runPTYHost(args[1:], stderr)
	case "terminals":
		return true, runTerminals(args[1:], stdout, stderr)
	case "stop-terminals":
		return true, runStopTerminals(args[1:], stdout, stderr)
	case "setup-isolation":
		return true, runSetupIsolation(args[1:], stdout, stderr)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, `tandemesh-agentd runs this machine's agents for a Tandemesh plane.

Usage:
  tandemesh-agentd [flags]     run the daemon (see -help for flags)
  tandemesh-agentd status      show the service and the planes it joined
  tandemesh-agentd logs        follow the service log
  tandemesh-agentd wait        wait until the service has joined, showing any sign-in link
  tandemesh-agentd uninstall   stop and remove the service and saved tokens
  tandemesh-agentd live        run one agent session on a local WebSocket
  tandemesh-agentd setup-isolation  let agents run isolated on this Windows computer
  tandemesh-agentd stop-terminals  end every terminal shell (a restart keeps them)

To join another plane, run the connect command from that plane again.
`)
		return true, 0
	}
	return false, 0
}

func launchdPlist() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", launchdLabel+".plist")
}

func launchdLog() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "Logs", "tandemesh-agentd.log")
}

func systemdUnitPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "systemd", "user", systemdUnit)
}

// serviceState describes the installed service in one line.
func serviceState() (string, bool) {
	switch runtime.GOOS {
	case "darwin":
		if _, err := os.Stat(launchdPlist()); err != nil {
			return "no login service installed", false
		}
		out, err := exec.Command("launchctl", "print", fmt.Sprintf("gui/%d/%s", os.Getuid(), launchdLabel)).Output()
		if err != nil {
			return "login service installed but not loaded (" + launchdPlist() + ")", true
		}
		state, pid := "", ""
		for _, line := range strings.Split(string(out), "\n") {
			line = strings.TrimSpace(line)
			if v, ok := strings.CutPrefix(line, "state = "); ok && state == "" {
				state = v
			}
			if v, ok := strings.CutPrefix(line, "pid = "); ok && pid == "" {
				pid = v
			}
		}
		if pid != "" {
			return fmt.Sprintf("login service %s (pid %s)", state, pid), true
		}
		return "login service " + state, true
	case "linux":
		if _, err := os.Stat(systemdUnitPath()); err != nil {
			return "no user service installed", false
		}
		out, _ := exec.Command("systemctl", "--user", "is-active", systemdUnit).Output()
		return "user service " + strings.TrimSpace(string(out)), true
	case "windows":
		out, err := exec.Command("schtasks", "/Query", "/TN", windowsTask, "/FO", "LIST").Output()
		if err != nil {
			return "no logon task installed", false
		}
		for _, line := range strings.Split(string(out), "\n") {
			if v, ok := strings.CutPrefix(strings.TrimSpace(line), "Status:"); ok {
				return "logon task " + strings.ToLower(strings.TrimSpace(v)), true
			}
		}
		return "logon task installed", true
	}
	return "services are not managed on " + runtime.GOOS, false
}

func cmdStatus(stdout io.Writer) int {
	state, _ := serviceState()
	fmt.Fprintf(stdout, "Service:  %s\n", state)
	path := agentdStatePath()
	if p, ok := readProgress(progressPath(path)); ok {
		fmt.Fprintf(stdout, "Progress: %s (%s)\n", describeProgress(p), time.UnixMilli(p.UpdatedAt).Format(time.DateTime))
	}
	planes := make([]string, 0)
	for plane := range loadState(path).Planes {
		planes = append(planes, plane)
	}
	sort.Strings(planes)
	if len(planes) == 0 {
		fmt.Fprintln(stdout, "Planes:   none joined yet")
		return 0
	}
	fmt.Fprintln(stdout, "Planes:")
	client := &http.Client{Timeout: 5 * time.Second}
	for _, plane := range planes {
		fmt.Fprintf(stdout, "  %s  %s\n", plane, planeReachability(client, plane))
	}
	return 0
}

// planeReachability only checks the plane answers; the machine token
// authorizes daemon routes, not reads of the machine list.
func planeReachability(c *http.Client, plane string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, plane+"/api/v1/system/info", nil)
	if err != nil {
		return "invalid address"
	}
	resp, err := c.Do(req)
	if err != nil {
		return "unreachable: " + err.Error()
	}
	resp.Body.Close()
	return "reachable"
}

func cmdLogs(stdout, stderr io.Writer) int {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("tail", "-n", "200", "-F", launchdLog())
	case "linux":
		cmd = exec.Command("journalctl", "--user", "-u", systemdUnit, "-n", "200", "-f")
	case "windows":
		stop := make(chan struct{})
		signals := make(chan os.Signal, 1)
		signal.Notify(signals, os.Interrupt)
		go func() { <-signals; close(stop) }()
		if err := followFile(windowsLogFile(), 200, stdout, stop); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	default:
		fmt.Fprintln(stderr, "no service log on "+runtime.GOOS)
		return 1
	}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func cmdUninstall(stdout, stderr io.Writer) int {
	run := func(name string, args ...string) {
		// The service may already be gone; removing it is what matters.
		_ = exec.Command(name, args...).Run()
	}
	switch runtime.GOOS {
	case "darwin":
		run("launchctl", "bootout", fmt.Sprintf("gui/%d/%s", os.Getuid(), launchdLabel))
		removeFile(stdout, launchdPlist())
	case "linux":
		run("systemctl", "--user", "disable", "--now", systemdUnit)
		removeFile(stdout, systemdUnitPath())
		run("systemctl", "--user", "daemon-reload")
	case "windows":
		run("schtasks", "/End", "/TN", windowsTask)
		run("schtasks", "/Delete", "/TN", windowsTask, "/F")
		fmt.Fprintln(stdout, "removed the logon task")
	}
	removeState(stdout, agentdStatePath())
	// Only the copy the installer placed; a desktop app bundles its own.
	if exe, err := os.Executable(); err == nil && exe == installedBinary() {
		removeFile(stdout, exe)
	}
	fmt.Fprintln(stdout, "The plane still lists this machine; remove it on the Hosts page.")
	return 0
}

// removeState removes what agentd keeps next to its state file: the machine
// tokens, the join progress and the default Tailscale node. A node kept with
// -tailscale-dir elsewhere is left alone; agentd does not know it here.
func removeState(stdout io.Writer, path string) {
	if path == "" {
		return
	}
	removeFile(stdout, path)
	removeFile(stdout, progressPath(path))
	node := filepath.Join(filepath.Dir(path), "tailscale-agentd")
	if _, err := os.Stat(node); err == nil {
		if err := os.RemoveAll(node); err != nil {
			fmt.Fprintln(stdout, "could not remove", node+":", err)
		} else {
			fmt.Fprintln(stdout, "removed", node)
		}
	}
}

func removeFile(stdout io.Writer, path string) {
	if path == "" {
		return
	}
	if err := os.Remove(path); err == nil {
		fmt.Fprintln(stdout, "removed", path)
	}
}

// installedBinary is where scripts/install-agentd.* put agentd.
func installedBinary() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("LOCALAPPDATA"), "Tandemesh", "tandemesh-agentd.exe")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "bin", "tandemesh-agentd")
}
