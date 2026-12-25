//go:build !windows

package termcli

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

func itoa(n int) string { return strconv.Itoa(n) }

// Running lists the processes of this machine.
func Running(ctx context.Context) (*Processes, error) {
	short, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(short, "ps", "-axo", "pid=,ppid=,pgid=,tpgid=,args=").Output()
	if err != nil {
		return nil, fmt.Errorf("list processes: %w", err)
	}
	p := newProcesses(parsePS(string(out)), func(pid int) ([]string, bool) { return openFiles(ctx, pid) })
	p.argv = argv
	return p, nil
}

func parsePS(out string) []process {
	var all []process
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		var n [4]int
		bad := false
		for i := range n {
			v, err := strconv.Atoi(fields[i])
			n[i], bad = v, bad || err != nil
		}
		if bad {
			continue
		}
		all = append(all, process{pid: n[0], parent: n[1], foreground: n[2] == n[3], args: fields[4:]})
	}
	return all
}

func openFiles(ctx context.Context, pid int) ([]string, bool) {
	if runtime.GOOS == "linux" {
		dir := filepath.Join("/proc", itoa(pid), "fd")
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, false
		}
		var paths []string
		for _, entry := range entries {
			if path, err := os.Readlink(filepath.Join(dir, entry.Name())); err == nil {
				paths = append(paths, path)
			}
		}
		return paths, true
	}
	lsof, err := exec.LookPath("lsof")
	if err != nil {
		lsof = "/usr/sbin/lsof" // a service's PATH may leave it out
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	// It exits with an error for a file it cannot name, having listed the rest.
	out, _ := exec.CommandContext(ctx, lsof, "-n", "-P", "-w", "-p", itoa(pid), "-Fn").Output()
	if len(out) == 0 {
		return nil, false
	}
	var paths []string
	for _, line := range strings.Split(string(out), "\n") {
		if path, ok := strings.CutPrefix(line, "n/"); ok {
			paths = append(paths, "/"+path)
		}
	}
	return paths, true
}
