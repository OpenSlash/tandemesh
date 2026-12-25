// Package ports finds the local TCP ports the programs of this machine
// listen on, to offer a dev server for a preview.
package ports

import (
	"cmp"
	"context"
	"fmt"
	"net"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// maxPorts bounds the answer; a machine listens on far fewer.
const maxPorts = 200

type listener struct {
	pid     int
	port    int
	process string
}

// List returns the listening ports, those of programs working under cwd
// first.
func List(ctx context.Context, cwd string) ([]domain.LocalPort, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	found, err := listeners(ctx)
	if err != nil {
		return nil, fmt.Errorf("list ports: %w", err)
	}
	return mark(found, under(ctx, found, cwd)), nil
}

// mark merges the listeners of one port, which is one per address family or
// worker process.
func mark(found []listener, here map[int]bool) []domain.LocalPort {
	byPort := map[int]domain.LocalPort{}
	for _, l := range found {
		old, seen := byPort[l.port]
		if !seen || (here[l.pid] && !old.Here) {
			byPort[l.port] = domain.LocalPort{Port: l.port, Process: l.process, Here: here[l.pid]}
		}
	}
	out := make([]domain.LocalPort, 0, len(byPort))
	for _, p := range byPort {
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b domain.LocalPort) int {
		if a.Here != b.Here {
			if a.Here {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.Port, b.Port)
	})
	return out[:min(len(out), maxPorts)]
}

// inside reports whether dir is folder or below it.
func inside(folder, dir string) bool {
	if folder == "" || dir == "" {
		return false
	}
	if runtime.GOOS == "windows" {
		folder, dir = strings.ToLower(folder), strings.ToLower(dir)
	}
	rel, err := filepath.Rel(folder, dir)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// resolve follows links, as the system reports a program's real folder.
func resolve(dir string) string {
	if dir == "" {
		return ""
	}
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		return real
	}
	return filepath.Clean(dir)
}

func portOf(address string) int {
	_, port, err := net.SplitHostPort(address)
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(port) // 0 is not a port and gets skipped
	return n
}
