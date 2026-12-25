package ports

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// listeners reads /proc rather than run ss or lsof, which a small image
// does not have. Other users' programs have no readable descriptors and are
// left out.
func listeners(ctx context.Context) ([]listener, error) {
	sockets := map[string]int{}
	var failed error
	for _, name := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		data, err := os.ReadFile(name)
		if err != nil {
			failed = err // a kernel without IPv6 has only the first
			continue
		}
		parseProcNet(string(data), sockets)
	}
	if len(sockets) == 0 {
		return nil, failed
	}
	procs, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	var found []listener
	for _, proc := range procs {
		pid, err := strconv.Atoi(proc.Name())
		if err != nil {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		dir := filepath.Join("/proc", proc.Name())
		fds, err := os.ReadDir(filepath.Join(dir, "fd"))
		if err != nil {
			continue
		}
		for _, fd := range fds {
			link, err := os.Readlink(filepath.Join(dir, "fd", fd.Name()))
			if err != nil {
				continue
			}
			if port, ok := sockets[link]; ok {
				name, _ := os.ReadFile(filepath.Join(dir, "comm")) // only a label
				found = append(found, listener{pid: pid, port: port, process: strings.TrimSpace(string(name))})
			}
		}
	}
	return found, nil
}

// parseProcNet adds the listening sockets of a /proc/net/tcp table, keyed
// the way a descriptor links to them.
func parseProcNet(table string, sockets map[string]int) {
	for _, line := range strings.Split(table, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 10 || fields[3] != "0A" {
			continue
		}
		_, hex, ok := strings.Cut(fields[1], ":")
		if port, err := strconv.ParseInt(hex, 16, 32); ok && err == nil {
			sockets["socket:["+fields[9]+"]"] = int(port)
		}
	}
}

func under(_ context.Context, found []listener, cwd string) map[int]bool {
	here := map[int]bool{}
	cwd = resolve(cwd)
	for _, l := range found {
		if dir, err := os.Readlink(filepath.Join("/proc", strconv.Itoa(l.pid), "cwd")); err == nil && inside(cwd, dir) {
			here[l.pid] = true
		}
	}
	return here
}
