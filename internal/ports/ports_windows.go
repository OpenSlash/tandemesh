package ports

import (
	"context"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/OpenSlash/tandemesh/internal/termcli"
)

func listeners(ctx context.Context) ([]listener, error) {
	cmd := exec.CommandContext(ctx, "netstat", "-a", "-n", "-o")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	found := parseNetstat(string(out))
	names := map[int]string{}
	for i, l := range found {
		name, known := names[l.pid]
		if !known {
			if args := termcli.Argv(l.pid); len(args) > 0 {
				name = strings.TrimSuffix(filepath.Base(args[0]), ".exe")
			}
			names[l.pid] = name
		}
		found[i].process = name
	}
	return found, nil
}

// under goes by the command line: Windows does not tell cheaply which
// folder a program works in, and dev servers run from the project's own
// node_modules or build folder.
func under(_ context.Context, found []listener, cwd string) map[int]bool {
	here := map[int]bool{}
	if cwd == "" {
		return here
	}
	folder := strings.ToLower(filepath.Clean(cwd))
	for _, l := range found {
		if _, known := here[l.pid]; known {
			continue
		}
		here[l.pid] = false
		for _, arg := range termcli.Argv(l.pid) {
			if filepath.IsAbs(arg) && inside(folder, filepath.Clean(arg)) {
				here[l.pid] = true
			}
		}
	}
	return here
}

// parseNetstat goes by the foreign address, as the state is translated.
func parseNetstat(out string) []listener {
	var found []listener
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || fields[0] != "TCP" || (fields[2] != "0.0.0.0:0" && fields[2] != "[::]:0") {
			continue
		}
		pid, err := strconv.Atoi(fields[len(fields)-1])
		if port := portOf(fields[1]); err == nil && port > 0 {
			found = append(found, listener{pid: pid, port: port})
		}
	}
	return found
}
