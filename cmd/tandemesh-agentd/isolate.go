package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/OpenSlash/tandemesh/internal/agent"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/sandbox"
	"github.com/OpenSlash/tandemesh/internal/workspace"
)

var errNoWorkFolders = errors.New("this machine keeps no work folders: start agentd with -workspace to isolate runs")

// walls is one isolated run: the box its agent works in and the sandbox
// around it.
type walls struct {
	box   *workspace.Box
	tool  *sandbox.Tool
	agent *agent.Isolation
	rules sandbox.Rules
}

// raiseWalls prepares isolated work in dir. The agent works in a copy of a
// repository's worktree; a folder without one is used directly.
func raiseWalls(ctx context.Context, isolation *domain.Isolation, repo bool, dir string, mgr *workspace.Manager) (*walls, error) {
	if mgr == nil {
		return nil, errNoWorkFolders
	}
	if !repo && !sandbox.GuardsPatterns() {
		// The agent could leave a git folder that runs programs of its choice
		// when the user runs git there.
		return nil, errors.New("isolation needs a Git repository here: a plain folder can be protected only on a Mac")
	}
	prepare, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	tool, err := sandbox.Install(prepare, filepath.Join(mgr.Root, "sandbox"))
	if err != nil {
		return nil, err
	}
	open := func(ctx context.Context, dir string) (*workspace.Box, error) {
		return mgr.CopyOut(ctx, dir, isolation.Guest)
	}
	if !repo {
		open = func(_ context.Context, dir string) (*workspace.Box, error) { return mgr.BoxFor(dir) }
	}
	box, err := open(prepare, dir)
	if err != nil {
		return nil, fmt.Errorf("prepare the isolated folder: %w", err)
	}
	if err := sandbox.PrepareHome(box.Home); err != nil {
		return nil, fmt.Errorf("prepare the isolated home: %w", err)
	}
	w := &walls{box: box, tool: tool, rules: sandbox.Rules{
		Dir:   box.Work,
		Write: []string{box.Work, box.Home, box.Tmp}, Read: []string{box.Given}, Domains: isolation.Domains,
	}}
	if err := w.warmUp(prepare); err != nil {
		return nil, fmt.Errorf("start the sandbox: %w", err)
	}
	if !repo {
		// The user may run git here later, and a git folder can name
		// programs for it to run.
		w.rules.NoWrite = []string{box.Work + "/.git", box.Work + "/**/.git", box.Work + "/**/.git/**"}
	} else if script := box.Setup(); script != "" {
		setup, cancel := context.WithTimeout(ctx, 10*time.Minute)
		defer cancel()
		if _, err := w.sh(setup, w.rules, script); err != nil {
			return nil, fmt.Errorf("the repository's setup script failed in isolation; it may need a site this workspace does not allow: %w", err)
		}
		if err := box.SetupDone(); err != nil {
			return nil, err
		}
	}
	w.agent = &agent.Isolation{Tool: tool, Rules: w.rules, Settings: box.Settings("agent"), Home: box.Home, Tmp: box.Tmp, Copy: box.Copy, Guest: isolation.Guest}
	return w, nil
}

var warm atomic.Bool

// warmUp starts the sandbox once before an agent does. The first start on
// Windows can take longer than an agent is given to answer.
func (w *walls) warmUp(ctx context.Context) error {
	if runtime.GOOS != "windows" || warm.Load() {
		return nil
	}
	rules := w.rules
	rules.Domains = nil
	if _, err := w.sh(ctx, rules, "exit 0"); err != nil {
		return err
	}
	warm.Store(true)
	return nil
}

// skillDir is where the run's skills go: the agent may read them only.
func (w *walls) skillDir(runID string) (string, func()) {
	dir := filepath.Join(w.box.Given, "skills", runID)
	return dir, func() { _ = os.RemoveAll(dir) }
}

// bringBack takes the agent's work to the run's worktree.
func (w *walls) bringBack(ctx context.Context, mgr *workspace.Manager) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	rules := w.rules
	rules.Domains = nil
	return mgr.CopyBack(ctx, w.box, func(ctx context.Context, script string) (string, error) {
		return w.sh(ctx, rules, script)
	})
}

// sh runs a script inside the walls, in the box's folder.
func (w *walls) sh(ctx context.Context, rules sandbox.Rules, script string) (string, error) {
	command, err := sandbox.Shell(script)
	if err != nil {
		return "", err
	}
	rules.Env = []string{"HOME=" + w.box.Home, "TMPDIR=" + w.box.Tmp}
	argv, clean, err := w.tool.Wrap(rules, w.box.Settings("script"), command)
	if err != nil {
		return "", err
	}
	defer clean()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir, cmd.Env, cmd.WaitDelay = w.box.Work, sandbox.Environ(), 3*time.Second
	sandbox.OwnGroup(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	if err != nil {
		text := strings.TrimSpace(stderr.String())
		return "", fmt.Errorf("%w: %s", err, text[max(0, len(text)-500):])
	}
	return stdout.String(), nil
}

// runSetupIsolation makes the one-time change Windows needs before agents
// can run isolated.
func runSetupIsolation(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("setup-isolation", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dataDir := flags.String("data-dir", os.Getenv("TANDEMESH_DATA_DIR"), "workspace data directory")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if runtime.GOOS != "windows" {
		fmt.Fprintln(stdout, "Only Windows needs this.")
		return 0
	}
	fmt.Fprintln(stdout, "This adds the local account srt-sandbox, which isolated agents run as, and firewall rules for that account only.\nWindows asks for an administrator's consent.")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	if err := sandbox.Setup(ctx, filepath.Join(workspace.New(*dataDir, "", 0, nil).Root, "sandbox")); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintln(stdout, "Done. Restart agentd, or check the machine again under Machines.")
	return 0
}
