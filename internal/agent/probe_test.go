package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func script(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func skipWithoutSh(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("uses shell scripts as agents")
	}
}

func TestProbeExplainsAnAgentThatExitsAtStartup(t *testing.T) {
	skipWithoutSh(t)
	dir := t.TempDir()
	tests := []struct {
		name, body string
		want       []string
	}{
		{"silent", "#!/bin/sh\nexit 0\n", []string{"silent exited during startup (exit status 0) without output"}},
		{"noisy", "#!/bin/sh\necho 'missing API key' >&2\nexit 3\n", []string{"exit status 3", "missing API key"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ProbeACP(context.Background(), ACPBackendSpec{Command: script(t, dir, tc.name, tc.body)}, 15*time.Second)
			if err == nil {
				t.Fatal("probe passed an agent that exited")
			}
			for _, want := range tc.want {
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("error %q lacks %q", err, want)
				}
			}
		})
	}
}

func TestProbePassesAnAgentThatAnswersOrIsStillStarting(t *testing.T) {
	skipWithoutSh(t)
	dir := t.TempDir()
	answers := script(t, dir, "answers", "#!/bin/sh\nread line\necho '{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"protocolVersion\":2}}'\nsleep 2\n")
	slow := script(t, dir, "slow", "#!/bin/sh\nsleep 2\n")
	for _, cmd := range []string{answers, slow} {
		if _, err := ProbeACP(context.Background(), ACPBackendSpec{Command: cmd}, time.Second); err != nil {
			t.Fatalf("%s: %v", filepath.Base(cmd), err)
		}
	}
}

func TestProbeNamesATooOldNodeJS(t *testing.T) {
	skipWithoutSh(t)
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	pkg := filepath.Join(dir, "lib", "node_modules", "dsh")
	for _, d := range []string{bin, filepath.Join(pkg, "lib")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// A node that, like an old one running a too-new package, exits quietly.
	script(t, bin, "node", "#!/bin/sh\n[ \"$1\" = --version ] && echo v18.20.8\nexit 0\n")
	script(t, pkg, "package.json", `{"name":"dsh","engines":{"node":">=24.9.0"}}`)
	entry := script(t, filepath.Join(pkg, "lib"), "bin.js", "#!/usr/bin/env node\n")
	link := filepath.Join(bin, "dsh")
	if err := os.Symlink(entry, link); err != nil {
		t.Fatal(err)
	}
	_, err := ProbeACP(context.Background(), ACPBackendSpec{Command: link, Env: []string{"PATH=" + bin + ":/usr/bin:/bin"}}, 15*time.Second)
	if err == nil || !strings.Contains(err.Error(), "needs Node.js >=24.9.0") || !strings.Contains(err.Error(), "v18.20.8") {
		t.Fatalf("error = %v", err)
	}
}

func TestSatisfiesMinimum(t *testing.T) {
	tests := []struct {
		have, need string
		want       bool
	}{
		{"v18.20.8", ">=24.9.0", false},
		{"v24.23.0", ">=24.9.0", true},
		{"v24.9.0", ">= 24.9.0", true},
		{"v20.1.0", "^18 || ^20", true}, // not a minimum: not judged
	}
	for _, tc := range tests {
		if got := satisfiesMinimum(tc.have, tc.need); got != tc.want {
			t.Errorf("satisfiesMinimum(%q, %q) = %v", tc.have, tc.need, got)
		}
	}
}

func TestDetectMarksALauncherThatCannotStartBroken(t *testing.T) {
	det := DetectRuntimes(context.Background(), DetectOptions{
		LookPath: fakeLookPath("dsh", "cursor-agent"),
		Version:  fakeVersion,
		Probe: func(_ context.Context, spec ACPBackendSpec) (ProbeResult, error) {
			if spec.Command == "/bin/dsh" {
				return ProbeResult{}, errors.New("dsh exited during startup")
			}
			return ProbeResult{}, nil
		},
	})
	if st := statusOf(t, det, "deepseek"); st.Status != domain.RuntimeBroken || st.Error == "" {
		t.Fatalf("deepseek = %+v", st)
	}
	if _, ok := det.Backends["deepseek"]; ok {
		t.Fatal("a broken backend still takes runs")
	}
	if st := statusOf(t, det, "cursor"); st.Status != domain.RuntimeReady {
		t.Fatalf("cursor = %+v", st)
	}
}

func TestRunReportsWhyTheAgentExitedAtStartup(t *testing.T) {
	skipWithoutSh(t)
	silent := script(t, t.TempDir(), "dsh", "#!/bin/sh\nexit 0\n")
	res, err := NewACP(ACPConfig{Command: silent, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}).
		Run(context.Background(), Spec{Timeout: 15 * time.Second}, func(Event) {})
	if err != nil || res.Code != "E_AGENT_START" || !strings.Contains(res.Message, "dsh exited during startup") {
		t.Fatalf("result = %+v, %v", res, err)
	}
}

// Probes that fail at once used to delete from Backends while the loop
// still read it, a concurrent map access that crashed agentd at start.
func TestProbesThatFailAtOnceDoNotRace(t *testing.T) {
	for range 20 {
		det := DetectRuntimes(context.Background(), DetectOptions{
			LookPath: fakeLookPath("claude-agent-acp", "codex-acp", "dsh", "gemini", "cursor-agent", "qwen", "opencode", "goose", "copilot", "kimi"),
			Version:  fakeVersion,
			Probe: func(context.Context, ACPBackendSpec) (ProbeResult, error) {
				return ProbeResult{}, errors.New("exits at once")
			},
		})
		if len(det.Backends) != 0 {
			t.Fatalf("backends left after every probe failed: %v", det.Backends)
		}
	}
}

func TestAgentGoneWhenItsPipeBroke(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	_ = r.Close()
	defer w.Close()
	if _, err := w.Write([]byte("x")); !agentGone(fmt.Errorf("initialize: %w", err)) {
		t.Fatalf("%v is not seen as the agent having gone", err)
	}
	if agentGone(errors.New("refused")) {
		t.Fatal("an answer is seen as the agent having gone")
	}
}
