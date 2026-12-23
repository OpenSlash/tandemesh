//go:build darwin

package main

import (
	"os/exec"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

var (
	// darwinCPU is the last sample, in hundredths of a percent.
	darwinCPU         atomic.Int64
	darwinCPUSampling atomic.Bool
)

func collectMetrics(dataDir string) *domain.MachineMetrics {
	metrics := &domain.MachineMetrics{
		CPUPercent:  darwinCPUPercent(),
		CollectedAt: time.Now().UTC(),
	}
	if total, err := sysctlUint64("hw.memsize"); err == nil {
		metrics.MemoryTotal = total
		if available, err := darwinAvailableMemory(); err == nil {
			metrics.MemoryUsed = total - available
		}
	}
	path := existingDir(dataDir)
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err == nil {
		metrics.DiskTotal = stat.Blocks * uint64(stat.Bsize)
		metrics.DiskUsed = (stat.Blocks - stat.Bavail) * uint64(stat.Bsize)
	}
	return metrics
}

// darwinCPUPercent returns the last sample and starts the next one. macOS has
// no CPU counters to read without cgo, and iostat takes a second to measure.
func darwinCPUPercent() float64 {
	if darwinCPUSampling.CompareAndSwap(false, true) {
		go func() {
			defer darwinCPUSampling.Store(false)
			raw, err := exec.Command("iostat", "-n", "0", "-w", "1", "-c", "2").Output()
			if err != nil {
				return // Keep the last sample; the next heartbeat tries again.
			}
			if busy, ok := iostatBusy(string(raw)); ok {
				darwinCPU.Store(int64(busy * 100))
			}
		}()
	}
	return float64(darwinCPU.Load()) / 100
}

// iostatBusy reads the last line of iostat, whose third column is the idle
// percentage. The first line is the average since boot.
func iostatBusy(out string) (float64, bool) {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	fields := strings.Fields(lines[len(lines)-1])
	if len(lines) < 4 || len(fields) < 3 {
		return 0, false
	}
	idle, err := strconv.ParseFloat(fields[2], 64)
	if err != nil || idle < 0 || idle > 100 {
		return 0, false
	}
	return 100 - idle, true
}

func sysctlUint64(name string) (uint64, error) {
	raw, err := exec.Command("sysctl", "-n", name).Output()
	if err != nil {
		return 0, err
	}
	return strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64)
}

func darwinAvailableMemory() (uint64, error) {
	raw, err := exec.Command("vm_stat").Output()
	if err != nil {
		return 0, err
	}
	pageSize := uint64(4096)
	available := uint64(0)
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.Contains(line, "page size of") {
			fields := strings.Fields(line)
			for i, field := range fields {
				if field == "of" && i+1 < len(fields) {
					if size, err := strconv.ParseUint(fields[i+1], 10, 64); err == nil {
						pageSize = size
					}
				}
			}
			continue
		}
		for _, key := range []string{"Pages free:", "Pages inactive:", "Pages speculative:"} {
			if strings.HasPrefix(strings.TrimSpace(line), key) {
				fields := strings.Fields(line)
				if len(fields) >= 3 {
					if value, err := strconv.ParseUint(strings.TrimSuffix(fields[len(fields)-1], "."), 10, 64); err == nil {
						available += value
					}
				}
			}
		}
	}
	return available * pageSize, nil
}
