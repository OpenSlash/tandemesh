package sandbox

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestNodeSuits(t *testing.T) {
	for version, want := range map[string]bool{
		"v22.12.0\n": true, "v24.14.1": true, "v22.11.9": false, "v20.19.0": false, "": false, "vx.y": false,
	} {
		if got := nodeSuits(version); got != want {
			t.Errorf("nodeSuits(%q) = %v", version, got)
		}
	}
}

func TestValidDomain(t *testing.T) {
	for domain, want := range map[string]bool{
		"api.example.com": true, "api.example.com:443": true, "*.example.com": true,
		"*": false, "*.com": false, "localhost": false, "https://example.com": false, "a b.com": false, "": false,
	} {
		if got := ValidDomain(domain); got != want {
			t.Errorf("ValidDomain(%q) = %v", domain, got)
		}
	}
}

func TestWrapWritesTheRules(t *testing.T) {
	work, settings := t.TempDir(), filepath.Join(t.TempDir(), "rules.json")
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "vendor", "seccomp"), 0o755); err != nil {
		t.Fatal(err)
	}
	cli := filepath.Join(root, "dist", "cli.js")
	tool := &Tool{node: "node", cli: cli}
	argv, clean, err := tool.Wrap(Rules{Write: []string{work}, Domains: []string{"api.example.com:443"}}, settings, []string{"agent", "a b"})
	if err != nil {
		t.Fatal(err)
	}
	defer clean()
	if want := []string{"node", cli, "--settings", settings, "--", "agent", "a b"}; len(argv) < len(want) || !slices.Equal(argv[len(argv)-len(want):], want) {
		t.Fatalf("argv %q", argv)
	}
	raw, _ := os.ReadFile(settings)
	var got struct {
		Network    struct{ AllowedDomains []string }
		Filesystem struct{ DenyRead, AllowRead, AllowWrite []string }
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	real, _ := filepath.EvalSymlinks(work)
	if !slices.Equal(got.Filesystem.AllowWrite, []string{real}) || got.Filesystem.AllowRead[0] != real ||
		!slices.Equal(got.Filesystem.DenyRead, denied()) || len(denied()) < 2 || !slices.Equal(got.Network.AllowedDomains, []string{"api.example.com:443"}) {
		t.Fatalf("settings %s", raw)
	}
}

func TestWrapRefusesUnsafeRules(t *testing.T) {
	work := t.TempDir()
	outside := filepath.Join(t.TempDir(), "rules.json")
	for name, c := range map[string]struct {
		rules    Rules
		settings string
	}{
		"settings the program can change": {Rules{Write: []string{work}}, filepath.Join(work, "rules.json")},
		"the whole disk":                  {Rules{Write: []string{"/"}}, outside},
		"a relative path":                 {Rules{Write: []string{"work"}}, outside},
		"a missing folder":                {Rules{Read: []string{filepath.Join(work, "none")}}, outside},
		"every site":                      {Rules{Write: []string{work}, Domains: []string{"*"}}, outside},
	} {
		if _, _, err := (&Tool{}).Wrap(c.rules, c.settings, []string{"true"}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestEnvironLeavesKeysOut(t *testing.T) {
	t.Setenv("EXAMPLE_API_KEY", "secret")
	t.Setenv("SSH_AUTH_SOCK", "/tmp/agent")
	t.Setenv("LC_ALL", "C")
	env := strings.Join(Environ(), "\n")
	if strings.Contains(env, "secret") || strings.Contains(env, "SSH_AUTH_SOCK") || !strings.Contains(env, "LC_ALL=C") {
		t.Fatal("wrong environment")
	}
}

// installed returns the real sandbox, or skips: tests must not download it.
func installed(t *testing.T) *Tool {
	t.Helper()
	root := os.Getenv("TANDEMESH_TEST_SANDBOX")
	if _, err := os.Stat(filepath.Join(root, Version, "node_modules")); root == "" || err != nil {
		t.Skip("set TANDEMESH_TEST_SANDBOX to a folder agentd installed the sandbox in, <data dir>/sandbox")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	tool, err := Install(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	return tool
}

func TestWalls(t *testing.T) {
	tool := installed(t)
	root, private := t.TempDir(), t.TempDir()
	work := filepath.Join(root, "workspace")
	if err := os.Mkdir(work, 0o755); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(private, "secret.txt")
	if err := os.WriteFile(secret, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(work, "link")); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "init", "-q", work).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	home, _ := os.UserHomeDir()
	// Linux shows an empty home, macOS none.
	seen, err := os.MkdirTemp(home, ".tandemesh-test-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(seen)
	settings := filepath.Join(root, "rules.json")
	quoted := func(path string) string { return "'" + filepath.ToSlash(path) + "'" }
	host, port, _ := net.SplitHostPort(listener.Addr().String())
	connect := "nc -z -w 2 " + host + " " + port
	if runtime.GOOS == "windows" {
		connect = "echo > /dev/tcp/" + host + "/" + port
	}

	// On Windows the program may change these; git never runs on its folder
	// from outside.
	guarded := runtime.GOOS != "windows"
	for name, c := range map[string]struct {
		script string
		works  bool
	}{
		"writes its folder":          {"echo x > made.txt && cat made.txt", true},
		"reads another folder":       {"cat " + quoted(secret), false},
		"follows a link out":         {"cat link", false},
		"writes another folder":      {"echo x > " + quoted(filepath.Join(private, "new")), false},
		"sees what is in the home":   {"ls " + quoted(seen), false},
		"adds all files to git":      {"git add -A", true},
		"reads its own rules":        {"cat " + quoted(settings), false},
		"adds a git hook":            {"echo x > .git/hooks/pre-commit", !guarded},
		"changes the git settings":   {"git config core.fsmonitor x", !guarded},
		"connects to a local port":   {connect, false},
		"reaches a site not allowed": {"curl -fsm 5 https://example.com", false},
	} {
		t.Run(name, func(t *testing.T) {
			rules := settings
			if c.script != "cat "+quoted(settings) {
				rules = filepath.Join(root, strings.ReplaceAll(name, " ", "-")+".json")
			}
			command, err := Shell(c.script)
			if err != nil {
				t.Fatal(err)
			}
			argv, clean, err := tool.Wrap(Rules{Dir: work, Write: []string{work}, Env: []string{"HOME=" + work}}, rules, command)
			if err != nil {
				t.Fatal(err)
			}
			defer clean()
			ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
			cmd.Dir, cmd.Env = work, append(Environ(), "HOME="+work)
			OwnGroup(cmd)
			out, err := cmd.CombinedOutput()
			if ctx.Err() != nil {
				t.Fatal("timed out")
			}
			if (err == nil) != c.works {
				t.Fatalf("err %v: %s", err, out)
			}
		})
	}
}

func TestStoppingEndsTheProgram(t *testing.T) {
	tool := installed(t)
	work := t.TempDir()
	command, err := Shell("set -m; (while :; do date > beat; sleep 0.1; done) & wait")
	if err != nil {
		t.Fatal(err)
	}
	argv, clean, err := tool.Wrap(Rules{Dir: work, Write: []string{work}}, filepath.Join(t.TempDir(), "rules.json"), command)
	if err != nil {
		t.Fatal(err)
	}
	defer clean()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir, cmd.Env = work, append(Environ(), "HOME="+work)
	OwnGroup(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	beat := filepath.Join(work, "beat")
	for i := 0; ; i++ {
		if _, err := os.Stat(beat); err == nil {
			break
		}
		if i > 300 {
			t.Fatal("never started")
		}
		time.Sleep(100 * time.Millisecond)
	}
	cancel()
	_ = cmd.Wait()
	time.Sleep(300 * time.Millisecond)
	before, _ := os.Stat(beat)
	time.Sleep(500 * time.Millisecond)
	after, _ := os.Stat(beat)
	if !before.ModTime().Equal(after.ModTime()) {
		t.Fatal("still running")
	}
}

func TestWriteInsideRefusesLinksOut(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	if err := WriteInside(dir, "a/b.txt", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "out")); err != nil {
		t.Fatal(err)
	}
	if err := WriteInside(dir, "out/b.txt", []byte("x")); err == nil {
		t.Fatal("wrote through a link")
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatal("wrote outside")
	}
}

func TestLoginShellsKeepThePath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no login shells")
	}
	home := t.TempDir()
	if err := PrepareHome(home); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("/bin/sh", "-lc", `echo "$PATH"`)
	cmd.Env = append(Environ(), "HOME="+home)
	out, err := cmd.Output()
	if err != nil || strings.TrimSpace(string(out)) != path() {
		t.Fatalf("PATH = %s, %v", out, err)
	}
}
