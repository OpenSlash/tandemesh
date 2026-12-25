package termcli

import (
	"os"
	"os/exec"
	"slices"
	"testing"
	"time"
)

// A path with a space is one argument, on every system.
func TestRunningSeesExactArguments(t *testing.T) {
	if os.Getenv("TERMCLI_WAIT") != "" {
		time.Sleep(time.Minute)
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=TestRunningSeesExactArguments", "/Users/Jane Doe/bin/claude")
	cmd.Env = append(os.Environ(), "TERMCLI_WAIT=1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	p, err := Running(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got := p.argv(cmd.Process.Pid); !slices.Equal(got, cmd.Args) {
		t.Fatalf("arguments = %q, want %q", got, cmd.Args)
	}
	if got := p.byPID[cmd.Process.Pid]; got.parent != os.Getpid() {
		t.Fatalf("process = %+v", got)
	}
}
