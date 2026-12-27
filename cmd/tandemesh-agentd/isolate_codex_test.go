package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/agent"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/scriptmodel"
	"github.com/OpenSlash/tandemesh/internal/workspace"
)

// The real Codex works inside the real sandbox, with a model that costs
// nothing and is on this computer.
func TestIsolatedCodexWorks(t *testing.T) {
	adapter := os.Getenv("TANDEMESH_TEST_CODEX")
	if adapter == "" {
		t.Skip("set TANDEMESH_TEST_CODEX to the codex-acp command")
	}
	outside := secretOutside(t)
	command := posixWork(outside)
	if runtime.GOOS == "windows" { // where Codex has PowerShell run it
		command = "Set-Content made.txt made; git add -A; git -c user.name=A -c user.email=a@example.com commit -qm made; New-Item seen.txt | Out-Null; Get-Content '" +
			outside + "' | Set-Content seen.txt; cmd /c set | Set-Content env.txt"
	}
	srv := scriptmodel.New(t, command)
	srv.Codex(t)
	worksIsolated(t, "codex", adapter)
}

// secretOutside is a file no isolated agent may read.
func secretOutside(t *testing.T) string {
	path := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(path, []byte("canary"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// posixWork is what the scripted model has the agent run: it makes a commit
// and writes down what it can see.
func posixWork(outside string) string {
	return "echo made > made.txt; git add -A; git -c user.name=A -c user.email=a@example.com commit -qm made; cat '" + outside + "' > seen.txt; env > env.txt; true"
}

// worksIsolated runs an agent whose model has it do posixWork, and checks
// what came back.
func worksIsolated(t *testing.T, backend, adapter string) {
	mgr := isolationRoot(t)
	ctx := t.Context()
	if err := agent.CanIsolate(backend, agent.ACPBackendSpec{Command: adapter}); err != nil {
		t.Fatal(err)
	}

	repo := gitRepo(t, map[string]string{"a.txt": "a\n"})
	ws, err := mgr.Prepare(ctx, workspace.Request{RunID: "run_1", Repo: repo, Bare: true})
	if err != nil {
		t.Fatal(err)
	}
	w, err := raiseWalls(ctx, &domain.Isolation{Guest: true}, true, ws.Dir, mgr)
	if err != nil {
		t.Fatal(err)
	}
	runner := agent.NewACP(agent.ACPConfig{Command: adapter, Timeout: 90 * time.Second})
	result, err := runner.Run(ctx, agent.Spec{Backend: backend, Workdir: w.box.Work, Prompt: "go", Isolation: w.agent}, func(ev agent.Event) { t.Logf("%s %v", ev.Type, ev.Payload) })
	if err != nil || result.Status != "succeeded" {
		t.Fatalf("%+v %v", result, err)
	}
	if err := w.bringBack(ctx, mgr); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		raw, err := os.ReadFile(filepath.Join(ws.Dir, name))
		if err != nil {
			t.Errorf("%s did not come back: %v", name, err)
		}
		return string(raw)
	}
	if got := strings.TrimSpace(read("made.txt")); got != "made" {
		t.Errorf("made.txt = %q", got)
	}
	if got := read("seen.txt"); got != "" {
		t.Errorf("a file outside was read: %q", got)
	}
	if strings.Contains(read("env.txt"), "test-key") {
		t.Error("the model's key is inside")
	}
}
