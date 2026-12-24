// Package sandbox runs a program so that it reaches only the files and sites
// it is given. The walls are the operating system's, set up by
// sandbox-runtime, which is installed at a fixed version. This package is the
// only one that knows its settings, so it can be replaced.
package sandbox

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Version is the sandbox-runtime release the lock file pins.
const Version = "0.0.84"

// The lock file carries the checksum of every package npm may install.
//
//go:embed npm/package.json npm/package-lock.json
var npmFiles embed.FS

// Rules are what a sandboxed program may use. Everything else of the user's
// is out of reach: their home, other volumes, temporary files, local
// services and all other sites. System files stay readable.
type Rules struct {
	// Dir is where the program starts; empty for where the sandbox does.
	Dir string
	// Env is set for the program, not for the sandbox itself.
	Env []string
	// Input is set for a program that reads its standard input.
	Input bool
	// Write lists folders it may read and change.
	Write []string
	// Read lists files and folders it may only read.
	Read []string
	// NoWrite lists paths inside Write that stay as they are.
	NoWrite []string
	// Domains lists the sites it may reach, as "host" or "host:port".
	Domains []string
	// RelayHost is a made-up site whose plain HTTP requests go to a program
	// outside, listening on the socket RelaySocket.
	RelayHost, RelaySocket string
}

// Tool is an installed sandbox.
type Tool struct {
	node, cli string
}

// Supported says why this computer cannot sandbox, or nil when it can.
func Supported() error {
	switch runtime.GOOS {
	case "darwin":
	case "linux":
		if err := linuxWalls(); err != nil {
			return err
		}
	case "windows":
		if err := windowsWalls(); err != nil {
			return err
		}
	default:
		return errors.New("isolation works only on macOS, Linux and Windows")
	}
	_, err := Node()
	return err
}

// GuardsPatterns reports whether NoWrite may hold patterns. On Linux and
// Windows the walls cover only paths that exist when they go up.
func GuardsPatterns() bool { return runtime.GOOS == "darwin" }

// linuxWalls says why Linux cannot put up the walls, or nil. sandbox-runtime
// goes on without the part that closes off local sockets where it has none
// for the processor, so that is refused here.
var linuxWalls = sync.OnceValue(func() error {
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		return errors.New("isolation on Linux needs an x86-64 or ARM64 processor")
	}
	var missing []string
	for program, pkg := range map[string]string{"bwrap": "bubblewrap", "socat": "socat", "rg": "ripgrep"} {
		if _, err := exec.LookPath(program); err != nil {
			missing = append(missing, pkg)
		}
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		return fmt.Errorf("isolation needs these packages: %s", strings.Join(missing, ", "))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "bwrap", "--unshare-user", "--unshare-net", "--unshare-pid", "--ro-bind", "/", "/", "--proc", "/proc", "--dev", "/dev",
		// The sandbox makes a second namespace inside the first, which
		// AppArmor's profile for bwrap on Ubuntu refuses.
		"unshare", "--user", "--map-root-user", "true").CombinedOutput()
	if err != nil {
		return fmt.Errorf("this Linux restricts the user namespaces isolation needs, see the documentation: %w: %s", err, lastLines(string(out), 2))
	}
	return nil
})

// Node returns the node to run the sandbox with. It needs 22.12.
var Node = sync.OnceValues(func() (string, error) {
	path, err := exec.LookPath("node")
	if err != nil {
		return "", errors.New("isolation needs Node.js 22.12 or later")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "--version").Output()
	if err != nil {
		return "", fmt.Errorf("check the Node.js version: %w", err)
	}
	if !nodeSuits(string(out)) {
		return "", fmt.Errorf("isolation needs Node.js 22.12 or later, found %s", strings.TrimSpace(string(out)))
	}
	return filepath.EvalSymlinks(path)
})

func nodeSuits(version string) bool {
	parts := strings.SplitN(strings.TrimPrefix(strings.TrimSpace(version), "v"), ".", 3)
	if len(parts) < 2 {
		return false
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	return err1 == nil && err2 == nil && (major > 22 || (major == 22 && minor >= 12))
}

var installing sync.Mutex

// Install returns the sandbox under root, installing it when missing.
func Install(ctx context.Context, root string) (*Tool, error) {
	if err := Supported(); err != nil {
		return nil, err
	}
	return install(ctx, root)
}

func install(ctx context.Context, root string) (*Tool, error) {
	node, err := Node()
	if err != nil {
		return nil, err
	}
	installing.Lock()
	defer installing.Unlock()
	dir := filepath.Join(root, Version)
	tool := &Tool{node: node, cli: filepath.Join(dir, "node_modules", "@anthropic-ai", "sandbox-runtime", "dist", "cli.js")}
	if _, err := os.Stat(tool.cli); err == nil {
		return tool, nil
	}
	npm, err := exec.LookPath("npm")
	if err != nil {
		return nil, errors.New("isolation needs npm to install its sandbox")
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, err
	}
	// Built beside and moved into place, so a broken install is never used.
	tmp, err := os.MkdirTemp(root, "install-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	for _, name := range []string{"package.json", "package-lock.json"} {
		raw, err := npmFiles.ReadFile("npm/" + name)
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(tmp, name), raw, 0o644); err != nil {
			return nil, err
		}
	}
	cmd := exec.CommandContext(ctx, npm, "ci", "--ignore-scripts", "--no-audit", "--no-fund")
	cmd.Dir = tmp
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("install the sandbox: %w: %s", err, lastLines(string(out), 3))
	}
	if err := os.RemoveAll(dir); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, dir); err != nil {
		return nil, err
	}
	return tool, nil
}

func lastLines(text string, n int) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	return strings.Join(lines[max(0, len(lines)-n):], " ")
}

// denied is the user's side of the computer.
var denied = sync.OnceValue(func() []string {
	if runtime.GOOS == "windows" {
		// The program runs as an account of its own, which other people's
		// folders are closed to.
		return nil
	}
	if runtime.GOOS != "linux" {
		return []string{"/Users", "/Volumes", "/private/tmp", "/private/var/folders"}
	}
	dirs := []string{"/home", "/root", "/media", "/mnt", "/srv", "/tmp", "/var/tmp", "/run/user"}
	// Some accounts live elsewhere.
	if home, err := os.UserHomeDir(); err == nil {
		if home, err = filepath.EvalSymlinks(home); err == nil && home != "/" {
			dirs = append(dirs, home)
		}
	}
	return slices.DeleteFunc(dirs, func(dir string) bool {
		_, err := os.Stat(dir)
		return errors.Is(err, os.ErrNotExist)
	})
})

var domainPattern = regexp.MustCompile(`^(\*\.)?[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?)*(:[0-9]{1,5})?$`)

// ValidDomain accepts "host", "*.host" and either with a port.
func ValidDomain(domain string) bool {
	host, _, _ := strings.Cut(domain, ":")
	return domainPattern.MatchString(domain) && strings.Contains(strings.TrimPrefix(host, "*."), ".")
}

// Wrap returns the command line that runs command under rules. It writes them
// to settings, which must be a file the program itself cannot reach. clean
// removes what the sandbox needed, once the program has ended.
func (t *Tool) Wrap(rules Rules, settings string, command []string) (argv []string, clean func(), err error) {
	if len(command) == 0 {
		return nil, nil, errors.New("no command to sandbox")
	}
	write, err := realPaths(rules.Write)
	if err != nil {
		return nil, nil, err
	}
	read, err := realPaths(rules.Read)
	if err != nil {
		return nil, nil, err
	}
	argv, clean = []string{t.node, t.cli, "--settings", settings, "--"}, func() {}
	if runtime.GOOS == "windows" {
		if read, err = openFolders(write, read); err != nil {
			return nil, nil, err
		}
	} else if len(rules.Env) > 0 {
		command = append(append([]string{"/usr/bin/env"}, rules.Env...), command...)
	}
	if runtime.GOOS == "linux" {
		// The program is started by a helper of the sandbox's, from inside.
		helper, err := realPaths([]string{filepath.Join(filepath.Dir(filepath.Dir(t.cli)), "vendor", "seccomp")})
		if err != nil {
			return nil, nil, err
		}
		// The way to the proxy is a socket in the sandbox's temporary folder,
		// which would be closed off with all others. The name of a socket
		// must be short, so this is not beside the settings.
		sockets, err := os.MkdirTemp("", "tdm-")
		if err != nil {
			return nil, nil, err
		}
		clean = func() { _ = os.RemoveAll(sockets) } // at worst an empty folder stays
		defer func() {
			if argv == nil {
				clean()
			}
		}()
		if sockets, err = filepath.EvalSymlinks(sockets); err != nil {
			return nil, nil, err
		}
		read = append(append(read, helper...), sockets)
		argv = append([]string{"/usr/bin/env", "TMPDIR=" + sockets}, argv...)
	}
	for _, dir := range write {
		if dir == "/" || within(settings, dir) {
			return nil, nil, fmt.Errorf("sandbox settings must be outside %s", dir)
		}
	}
	for _, domain := range rules.Domains {
		if !ValidDomain(domain) {
			return nil, nil, fmt.Errorf("%q is not a domain name", domain)
		}
	}
	list := func(items []string) []string { return append([]string{}, items...) } // [] in JSON, never null
	network := map[string]any{
		"allowedDomains":    list(rules.Domains),
		"deniedDomains":     []string{},
		"allowLocalBinding": false,
	}
	if rules.RelayHost != "" {
		network["allowedDomains"] = append(list(rules.Domains), rules.RelayHost)
		network["mitmProxy"] = map[string]any{"socketPath": rules.RelaySocket, "domains": []string{rules.RelayHost}}
	}
	raw, err := json.Marshal(map[string]any{
		"network": network,
		"filesystem": map[string]any{
			"denyRead":   list(denied()),
			"allowRead":  append(list(write), read...),
			"allowWrite": list(write),
			"denyWrite":  list(rules.NoWrite),
		},
	})
	if err != nil {
		return nil, nil, err
	}
	if err := os.WriteFile(settings, raw, 0o600); err != nil {
		return nil, nil, fmt.Errorf("write sandbox settings: %w", err)
	}
	if runtime.GOOS == "windows" {
		return t.launch(rules, settings, command)
	}
	if runtime.GOOS != "linux" || rules.Dir == "" {
		return append(argv, command...), clean, nil
	}
	// On Linux sandbox-runtime puts empty devices where files such as
	// .bashrc and .mcp.json could be made in the folder it starts in, and git
	// refuses to add a folder with those. So it starts beside its settings.
	return append(startIn(filepath.Dir(settings), argv), startIn(rules.Dir, command)...), clean, nil
}

func startIn(dir string, command []string) []string {
	return append([]string{"/bin/sh", "-c", `cd "$1" && shift && exec "$@"`, "sh", dir}, command...)
}

// Shell is the command that runs a script in a POSIX shell.
func Shell(script string) ([]string, error) {
	if runtime.GOOS != "windows" {
		return []string{"/bin/sh", "-c", script}, nil
	}
	sh, err := gitShell()
	return []string{sh, "-c", script}, err
}

// copyInside copies a folder's plain files into root.
func copyInside(root *os.Root, name, from string) error {
	return fs.WalkDir(os.DirFS(from), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return root.MkdirAll(filepath.Join(name, path), 0o700)
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(filepath.Join(from, path))
		if err != nil {
			return err
		}
		return root.WriteFile(filepath.Join(name, path), data, 0o600)
	})
}

// realPaths resolves links: the walls compare real paths.
func realPaths(paths []string) ([]string, error) {
	out := make([]string, 0, len(paths))
	for _, path := range paths {
		if !filepath.IsAbs(path) {
			return nil, fmt.Errorf("sandbox path %q is not absolute", path)
		}
		real, err := filepath.EvalSymlinks(path)
		if err != nil {
			return nil, fmt.Errorf("sandbox path: %w", err)
		}
		out = append(out, real)
	}
	return out, nil
}

func within(path, dir string) bool {
	if real, err := filepath.EvalSymlinks(filepath.Dir(path)); err == nil {
		path = filepath.Join(real, filepath.Base(path))
	}
	return inside(path, dir)
}

// inside reports whether path is dir or in it.
func inside(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && filepath.IsLocal(rel)
}

// Environ is the little of agentd's environment a sandboxed program gets.
// The rest may hold keys of the user's. Proxy settings are for the sandbox,
// which takes them over and gives the program its own.
func Environ() []string {
	env := []string{"PATH=" + path()}
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		switch strings.ToUpper(name) {
		case "LANG", "TERM", "TZ", "USER", "LOGNAME", "SHELL", "HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY":
			env = append(env, kv)
		default:
			if strings.HasPrefix(name, "LC_") || slices.Contains(systemEnv, strings.ToUpper(name)) {
				env = append(env, kv)
			}
		}
	}
	return env
}

// path puts Apple's developer tools before /usr/bin. What is there under
// their names looks the real one up and keeps the answer in a file the walls
// close off, so each git command would take seconds.
var path = sync.OnceValue(func() string {
	path := os.Getenv("PATH")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// Fails where no developer tools are installed.
	if out, err := exec.CommandContext(ctx, "/usr/bin/xcode-select", "-p").Output(); err == nil {
		path = filepath.Join(strings.TrimSpace(string(out)), "usr", "bin") + ":" + path
	}
	return path
})

// PrepareHome sets up a home folder for sandboxed programs: login shells put
// the system's folders first in PATH again, and these files undo that.
func PrepareHome(dir string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	line := "export PATH='" + strings.ReplaceAll(path(), "'", `'\''`) + "'\n"
	for _, name := range []string{".zprofile", ".profile"} {
		if err := WriteInside(dir, name, []byte(line)); err != nil {
			return err
		}
	}
	return nil
}

// WriteInside writes a file in a folder a sandboxed program can change. The
// program may have left links there that point out of it; those are refused.
func WriteInside(dir, name string, data []byte) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		return err
	}
	if err := root.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return root.WriteFile(name, data, 0o600)
}

// LinkInside replaces a folder a sandboxed program can change with one of
// links, by name, to folders outside. The rules must let it read those. On
// Windows, where links take a right most people lack, it holds copies.
func LinkInside(dir, name string, links map[string]string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.RemoveAll(name); err != nil {
		return err
	}
	if err := root.MkdirAll(name, 0o700); err != nil {
		return err
	}
	for link, target := range links {
		if runtime.GOOS == "windows" {
			if err := copyInside(root, filepath.Join(name, link), target); err != nil {
				return err
			}
			continue
		}
		if err := root.Symlink(target, filepath.Join(name, link)); err != nil {
			return err
		}
	}
	return nil
}
