package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/scriptmodel"
)

// worksOverACP has a real agent do a run whose model has it make a file.
func worksOverACP(t *testing.T, backend string, launcher ACPBackendSpec) {
	t.Helper()
	dir := scriptmodel.Dir(t)
	runner := NewACP(ACPConfig{Command: launcher.Command, Args: launcher.Args, Env: launcher.Env, Timeout: 90 * time.Second})
	var said strings.Builder
	result, err := runner.Run(t.Context(), Spec{Backend: backend, Workdir: dir, Prompt: "make the file"}, func(ev Event) {
		t.Logf("%s %v", ev.Type, ev.Payload)
		if text, ok := ev.Payload["text"].(string); ok && ev.Type == "agent.message" {
			said.WriteString(text)
		}
	})
	if err != nil || result.Status != "succeeded" {
		t.Fatalf("%+v %v", result, err)
	}
	if !strings.Contains(said.String(), scriptmodel.Reply) {
		t.Errorf("the reply is missing: %q", said.String())
	}
	if raw, err := os.ReadFile(filepath.Join(dir, "made.txt")); err != nil || strings.TrimSpace(string(raw)) != "made" {
		t.Errorf("made.txt = %q, %v", raw, err)
	}
}

// The real Codex, over ACP, with a model on this computer.
func TestCodexACPWorks(t *testing.T) {
	command := os.Getenv("TANDEMESH_TEST_CODEX")
	if command == "" {
		t.Skip("set TANDEMESH_TEST_CODEX to the codex-acp command")
	}
	scriptmodel.New(t, "echo made > made.txt").Codex(t)
	worksOverACP(t, "codex", ACPBackendSpec{Command: command})
}
