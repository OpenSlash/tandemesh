package main

import (
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestDirectWorktreeExpired(t *testing.T) {
	job := machineJob{Kind: domain.MachineJobDirectWorktree, Payload: []byte(`{"cwd":"/src","deadline":"2020-01-01T00:00:00Z"}`)}
	if _, err := runMachineJob(t.Context(), job, nil, nil); err == nil || !strings.Contains(err.Error(), "expired") {
		t.Fatalf("expected expired job: %v", err)
	}
}
