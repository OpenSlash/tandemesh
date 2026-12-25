package ports

import (
	"context"
	"errors"
	"os/exec"
	"strconv"
	"strings"
)

func lsof(ctx context.Context, args ...string) string {
	path, err := exec.LookPath("lsof")
	if err != nil {
		path = "/usr/sbin/lsof" // a service's PATH may leave it out
	}
	// It exits with an error when it could not read something, or found
	// nothing, having listed the rest.
	out, _ := exec.CommandContext(ctx, path, append([]string{"-n", "-P", "-w"}, args...)...).Output()
	return string(out)
}

func listeners(ctx context.Context) ([]listener, error) {
	out := lsof(ctx, "-iTCP", "-sTCP:LISTEN", "-Fpcn")
	if err := ctx.Err(); err != nil {
		return nil, errors.New("lsof took too long")
	}
	return parseLsof(out), nil
}

func parseLsof(out string) []listener {
	var found []listener
	var now listener
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		switch value := line[1:]; line[0] {
		case 'p':
			pid, _ := strconv.Atoi(value) // lsof writes only numbers here
			now = listener{pid: pid}
		case 'c':
			now.process = value
		case 'n':
			if now.port = portOf(value); now.port > 0 {
				found = append(found, now)
			}
		}
	}
	return found
}

func under(ctx context.Context, found []listener, cwd string) map[int]bool {
	here := map[int]bool{}
	if cwd = resolve(cwd); cwd == "" || len(found) == 0 {
		return here
	}
	var pids []string
	for _, l := range found {
		pids = append(pids, strconv.Itoa(l.pid))
	}
	pid := 0
	for _, line := range strings.Split(lsof(ctx, "-a", "-d", "cwd", "-p", strings.Join(pids, ","), "-Fpn"), "\n") {
		if value, ok := strings.CutPrefix(line, "p"); ok {
			pid, _ = strconv.Atoi(value) // as above
		} else if dir, ok := strings.CutPrefix(line, "n"); ok && inside(cwd, dir) {
			here[pid] = true
		}
	}
	return here
}
