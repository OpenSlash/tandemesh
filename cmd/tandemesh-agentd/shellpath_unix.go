//go:build !windows

package main

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const pathMarker = "__TANDEMESH_PATH__"

// inheritLoginShellPath gives agentd the PATH a terminal would have. A
// login service (launchd, systemd) starts with a bare PATH, as does a shell
// over ssh, which hides agent CLIs installed by npm, Homebrew or a version
// manager. Reading it at every start also finds CLIs installed later.
// The desktop app does the same for the agentd it starts.
func inheritLoginShellPath() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// Interactive and login, so both .zprofile and .zshrc (nvm, fnm, ...) run.
	out, err := exec.CommandContext(ctx, loginShell(), "-ilc", `printf '`+pathMarker+`%s`+pathMarker+`' "$PATH"`).Output()
	if err != nil {
		return err
	}
	parts := strings.Split(string(out), pathMarker)
	if len(parts) < 3 || parts[1] == "" {
		return nil
	}
	return os.Setenv("PATH", mergePathLists(parts[1], os.Getenv("PATH")))
}

// loginShell is the user's shell; services often start without $SHELL.
func loginShell() string {
	if shell := os.Getenv("SHELL"); shell != "" {
		return shell
	}
	switch runtime.GOOS {
	case "darwin":
		if out, err := exec.Command("dscl", ".", "-read", "/Users/"+os.Getenv("USER"), "UserShell").Output(); err == nil {
			if f := strings.Fields(string(out)); len(f) == 2 {
				return f[1]
			}
		}
		return "/bin/zsh"
	case "linux":
		if f, err := os.Open("/etc/passwd"); err == nil {
			defer f.Close()
			uid := strconv.Itoa(os.Getuid())
			scanner := bufio.NewScanner(f)
			for scanner.Scan() {
				fields := strings.Split(scanner.Text(), ":")
				if len(fields) == 7 && fields[2] == uid && fields[6] != "" {
					return fields[6]
				}
			}
		}
	}
	return "/bin/sh"
}

func mergePathLists(primary, extra string) string {
	seen := map[string]bool{}
	var out []string
	for _, list := range []string{primary, extra} {
		for _, dir := range filepath.SplitList(list) {
			if dir == "" || seen[dir] {
				continue
			}
			seen[dir] = true
			out = append(out, dir)
		}
	}
	return strings.Join(out, string(os.PathListSeparator))
}
