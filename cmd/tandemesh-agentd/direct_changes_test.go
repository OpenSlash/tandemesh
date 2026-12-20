package main

import (
	"encoding/json"
	"os/exec"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/gitops"
)

func TestDirectChangesJob(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("needs git")
	}
	dir := t.TempDir()
	raw, err := json.Marshal(domain.DirectChangesRequest{CWD: dir})
	if err != nil {
		t.Fatal(err)
	}
	job := machineJob{Kind: domain.MachineJobDirectChanges, Payload: raw}
	result, err := runMachineJob(t.Context(), job, &runtimeHost{gitPath: git}, nil)
	if err != nil {
		t.Fatal(err)
	}
	changes, ok := result.(*gitops.Changes)
	if !concurrentJob(job.Kind) || !ok || changes.CWD != dir || changes.Repository {
		t.Fatalf("job: %+v", result)
	}
}
