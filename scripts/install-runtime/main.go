// Command install-runtime installs an agent the way agentd does, or with npm
// when the ACP Registry has none, and writes down how to start it. CI tests
// the real agents with it:
//
//	go run ./scripts/install-runtime kimi-code /tmp/kimi > runtime.json
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/OpenSlash/tandemesh/internal/agent"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: install-runtime <backend> <folder>")
		os.Exit(2)
	}
	install, err := install(context.Background(), os.Args[1], os.Args[2])
	if err == nil {
		fmt.Fprintf(os.Stderr, "%s %s: %s %v\n", install.ID, install.Version, install.Command, install.Args)
		err = json.NewEncoder(os.Stdout).Encode(install)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func install(ctx context.Context, backend, dir string) (*agent.ACPInstall, error) {
	i := slices.IndexFunc(agent.RuntimeCatalog, func(r agent.Runtime) bool { return r.ID == backend })
	if i < 0 {
		return nil, fmt.Errorf("no runtime %q in the catalog", backend)
	}
	dir, err := filepath.Abs(dir) // the command is started from elsewhere
	if err != nil {
		return nil, err
	}
	runtime, launcher := agent.RuntimeCatalog[i], agent.DefaultACPBackends[backend]
	if runtime.RegistryID != "" {
		install, err := agent.InstallACP(ctx, runtime.RegistryID, dir)
		if err != nil {
			return nil, err
		}
		install.ID = backend
		if runtime.NeedsCLI {
			return install, installCLI(ctx, runtime, dir)
		}
		return install, nil
	}
	if err := installCLI(ctx, runtime, dir); err != nil {
		return nil, err
	}
	return &agent.ACPInstall{ID: backend, Command: filepath.Join(dir, "node_modules", ".bin", launcher.Command), Args: launcher.Args}, nil
}

// installCLI puts the agent's own CLI in node_modules/.bin of the folder.
func installCLI(ctx context.Context, runtime agent.Runtime, dir string) error {
	pkg, ok := strings.CutPrefix(runtime.Install, "npm install -g ")
	if !ok {
		return fmt.Errorf("do not know how to install %s", runtime.Name)
	}
	cmd := exec.CommandContext(ctx, "npm", "install", "--prefix", dir, "--no-audit", "--no-fund", pkg)
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("npm install %s: %w", pkg, err)
	}
	return nil
}
