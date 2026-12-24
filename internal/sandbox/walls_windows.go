package sandbox

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"sync"

	"github.com/tailscale/go-winio"
)

// The account sandbox-runtime runs programs as, and the group it is in.
const (
	account = "srt-sandbox"
	group   = "sandbox-runtime-users"
)

// systemEnv are the variables Windows programs need to find the system's
// folders. The sandbox itself gets them; what runs in it has its own.
var systemEnv = []string{
	"SYSTEMROOT", "SYSTEMDRIVE", "WINDIR", "COMSPEC", "PATHEXT", "PROGRAMDATA", "PROGRAMFILES", "USERPROFILE",
	"HOMEDRIVE", "HOMEPATH", "APPDATA", "LOCALAPPDATA", "TEMP", "TMP", "USERDOMAIN", "COMPUTERNAME", "USERNAME",
}

// windowsWalls says why Windows cannot put up the walls, or nil.
func windowsWalls() error {
	if _, err := user.LookupGroup(group); err != nil {
		self, err := os.Executable()
		if err != nil {
			self = "tandemesh-agentd"
		}
		return fmt.Errorf(`isolation needs a one-time setup on this computer: run "%s" setup-isolation there`, self)
	}
	_, err := gitShell()
	return err
}

// Setup installs the sandbox under root and lets it add its account and
// firewall rules. Windows asks for an administrator's consent.
func Setup(ctx context.Context, root string) error {
	tool, err := install(ctx, root)
	if err != nil {
		return err
	}
	// Without the grant that would open the user's profile to the sandbox.
	cmd := exec.CommandContext(ctx, tool.node, tool.cli, "windows-install", "--skip-profile-grant")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("set up the sandbox: %w", err)
	}
	return nil
}

var granted sync.Map // paths the account was let at

// grant lets the sandbox's account at path, once.
func grant(path, rights string) error {
	if _, done := granted.Load(path); done {
		return nil
	}
	if out, err := exec.Command("icacls", path, "/grant", group+":"+rights).CombinedOutput(); err != nil {
		return fmt.Errorf("%w: %s", err, lastLines(string(out), 2))
	}
	granted.Store(path, true)
	return nil
}

// openHelper lets the account start the sandbox's helper, which starts
// everything else as that account. It lies in the user's folder.
func (t *Tool) openHelper() error {
	helpers, err := filepath.Glob(filepath.Join(filepath.Dir(filepath.Dir(t.cli)), "vendor", "srt-win", "*", "srt-win.exe"))
	if err != nil {
		return err
	}
	for _, helper := range helpers {
		if err := grant(helper, "(RX)"); err != nil {
			return fmt.Errorf("let the sandbox start: %w", err)
		}
	}
	return nil
}

// openFolders returns which of read the account needs a grant for: outside
// the user's folder all accounts may read. It also lets the account see that
// the folders above exist, not what is in them: programs look at each part of
// their path.
func openFolders(write, read []string) ([]string, error) {
	home, err := os.UserHomeDir()
	if err == nil {
		home, err = filepath.EvalSymlinks(home)
	}
	if err != nil {
		return nil, err
	}
	own := []string{}
	for _, path := range read {
		if inside(path, home) {
			own = append(own, path)
		}
	}
	for _, path := range append(append([]string{}, write...), own...) {
		for dir := filepath.Dir(path); dir != home && inside(dir, home); dir = filepath.Dir(dir) {
			if err := grant(dir, "(RA,S)"); err != nil {
				return nil, fmt.Errorf("open the way to %s: %w", path, err)
			}
		}
	}
	return own, nil
}

// gitShell finds the shell that comes with Git for Windows.
var gitShell = sync.OnceValues(func() (string, error) {
	git, err := exec.LookPath("git")
	if err != nil {
		return "", errors.New("isolation needs Git for Windows")
	}
	out, err := exec.Command(git, "--exec-path").Output()
	if err != nil {
		return "", fmt.Errorf("find the shell of Git for Windows: %w", err)
	}
	// From <Git>/mingw64/libexec/git-core. This one also finds the tools
	// that come with it.
	sh := filepath.Join(filepath.FromSlash(strings.TrimSpace(string(out))), "..", "..", "..", "bin", "sh.exe")
	if _, err := os.Stat(sh); err != nil {
		return "", errors.New("isolation needs the shell that comes with Git for Windows")
	}
	return sh, nil
})

// launcher starts a command from its first argument. Between the sandbox and
// the program there is cmd.exe, whose quoting cannot carry every argument.
// So it may hold no double quote, percent sign or caret.
const launcher = `const o=JSON.parse(Buffer.from(process.argv[1],'base64')),end=e=>{console.error(e.message);process.exit(127)};` +
	`Object.assign(process.env,o.env);if(o.dir)process.chdir(o.dir);` +
	`const c=require('child_process').spawn(o.argv[0],o.argv.slice(1),{stdio:[o.input?'pipe':'ignore','inherit','inherit'],windowsHide:true});` +
	`c.on('error',end);c.on('exit',s=>process.exit(s??1));` +
	`if(o.input){c.stdin.on('error',()=>{});require('net').connect(o.input).on('error',end).pipe(c.stdin)}`

// feeder sends the sandbox's own standard input to a pipe. It is loaded into
// the sandbox's process, before its program.
const feeder = `import net from 'node:net';process.stdin.pipe(net.connect('PIPE').on('error',()=>{}))`

// launch returns the command line that runs command inside.
func (t *Tool) launch(rules Rules, settings string, command []string) ([]string, func(), error) {
	if err := t.openHelper(); err != nil {
		return nil, nil, err
	}
	env := map[string]string{}
	for _, kv := range rules.Env {
		name, value, _ := strings.Cut(kv, "=")
		env[name] = value
		switch name {
		case "HOME":
			env["USERPROFILE"] = value
		case "TMPDIR":
			env["TEMP"], env["TMP"] = value, value
		}
	}
	argv, clean := []string{t.node}, func() {}
	input := ""
	if rules.Input {
		from, to, stop, err := inputPipes()
		if err != nil {
			return nil, nil, fmt.Errorf("open the way in: %w", err)
		}
		input, clean = to, stop
		script := strings.ReplaceAll(feeder, "PIPE", strings.ReplaceAll(from, `\`, `\\`))
		argv = append(argv, "--import", "data:text/javascript;base64,"+base64.StdEncoding.EncodeToString([]byte(script)))
	}
	raw, err := json.Marshal(map[string]any{"env": env, "dir": rules.Dir, "argv": command, "input": input})
	if err != nil {
		clean()
		return nil, nil, err
	}
	line := fmt.Sprintf(`"%s" -e "%s" %s`, t.node, launcher, base64.StdEncoding.EncodeToString(raw))
	if len(line) > 8000 {
		clean()
		return nil, nil, errors.New("the command and its environment are too long for Windows")
	}
	return append(argv, t.cli, "--settings", settings, "-c", line), clean, nil
}

// inputPipes carries standard input in, which sandbox-runtime does not on
// Windows: what is written to from can be read once from to, by the
// sandbox's account.
func inputPipes() (from, to string, stop func(), err error) {
	me, err := user.Current()
	if err != nil {
		return "", "", nil, err
	}
	inner, err := user.Lookup(account)
	if err != nil {
		return "", "", nil, err
	}
	from, to = `\\.\pipe\tandemesh-`+rand.Text(), `\\.\pipe\tandemesh-`+rand.Text()
	mine := "D:P(A;;GA;;;" + me.Uid + ")"
	in, err := winio.ListenPipe(from, &winio.PipeConfig{SecurityDescriptor: mine})
	if err != nil {
		return "", "", nil, err
	}
	// Reading, and an attribute Node.js asks for.
	out, err := winio.ListenPipe(to, &winio.PipeConfig{SecurityDescriptor: mine + "(A;;0x120189;;;" + inner.Uid + ")"})
	if err != nil {
		in.Close()
		return "", "", nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		defer cancel()
		src, err := in.Accept()
		if err != nil {
			return // stopped before it began
		}
		context.AfterFunc(ctx, func() { src.Close() })
		dst, err := out.Accept()
		if err != nil {
			return
		}
		context.AfterFunc(ctx, func() { dst.Close() })
		in.Close()
		out.Close()
		_, _ = io.Copy(dst, src) // ends with either side
	}()
	return from, to, func() {
		cancel()
		in.Close()
		out.Close()
	}, nil
}
