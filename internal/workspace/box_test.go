package workspace

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// inBox runs scripts in the copy without walls, which have their own tests.
func inBox(b *Box) RunGit {
	return func(ctx context.Context, script string) (string, error) {
		cmd := exec.CommandContext(ctx, "sh", "-c", script)
		cmd.Dir, cmd.Env = b.Work, append(os.Environ(), "TMPDIR="+b.Tmp)
		out, err := cmd.Output()
		return string(out), err
	}
}

func boxed(t *testing.T) (*Manager, string, *Box) {
	t.Helper()
	git := gitBin(t)
	src := t.TempDir()
	initRepo(t, git, src)
	m := New(t.TempDir(), git, time.Hour, nil)
	ws, err := m.Prepare(context.Background(), Request{RunID: "run_box", Repo: src, Bare: true})
	if err != nil {
		t.Fatal(err)
	}
	b, err := m.CopyOut(context.Background(), ws.Dir, false)
	if err != nil {
		t.Fatal(err)
	}
	return m, ws.Dir, b
}

func sh(t *testing.T, dir, script string) string {
	t.Helper()
	cmd := exec.Command("sh", "-c", script)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v: %s", script, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestBoxBringsBackCommitsAndChanges(t *testing.T) {
	m, dir, b := boxed(t)
	branch := sh(t, dir, "git branch --show-current")
	sh(t, b.Work, "echo one > one.txt && git add . && git commit -qm one && echo two > two.txt && git rm -q --cached one.txt && rm one.txt")
	if err := m.CopyBack(context.Background(), b, inBox(b)); err != nil {
		t.Fatal(err)
	}
	if got := sh(t, dir, "git log -1 --format=%s; git branch --show-current; git status --porcelain"); got != "one\n"+branch+"\n D one.txt\n?? two.txt" {
		t.Fatalf("worktree: %q", got)
	}
	if refs := sh(t, dir, "git for-each-ref refs/tandemesh"); refs != "" {
		t.Fatalf("left refs: %s", refs)
	}
}

func TestBoxIsKeptUntilTheWorktreeChanges(t *testing.T) {
	m, dir, b := boxed(t)
	sh(t, b.Work, "echo x > made.txt && mkdir -p installed && echo installed > .gitignore && touch installed/dep")
	if err := m.CopyBack(context.Background(), b, inBox(b)); err != nil {
		t.Fatal(err)
	}
	again, err := m.CopyOut(context.Background(), dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(again.Work, "installed", "dep")); err != nil || again.Copy != b.Copy {
		t.Fatalf("copied again: %v", err)
	}
	// What the user commits here reaches the next run, uncommitted work too.
	sh(t, dir, "git add -A && git commit -qm shipped && echo more >> made.txt")
	again, err = m.CopyOut(context.Background(), dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := sh(t, again.Work, "git log -1 --format=%s; git status --porcelain"); again.Copy == b.Copy || got != "shipped\n M made.txt" {
		t.Fatalf("copy: %q", got)
	}
}

func TestBoxDoesNotOverwriteNewerWork(t *testing.T) {
	m, dir, b := boxed(t)
	sh(t, b.Work, "echo agent > f.txt")
	sh(t, dir, "echo user > f.txt")
	if err := m.CopyBack(context.Background(), b, inBox(b)); err == nil {
		t.Fatal("overwrote the user's change")
	}
	if got := sh(t, dir, "cat f.txt"); got != "user" {
		t.Fatalf("f.txt = %q", got)
	}
	if got := sh(t, b.root, "cat kept-*/f.txt"); got != "agent" {
		t.Fatalf("kept %q", got)
	}
}

func TestBoxDoesNotOverwriteWorkDoneWhilePacking(t *testing.T) {
	m, dir, b := boxed(t)
	sh(t, b.Work, "echo agent > f.txt")
	err := m.CopyBack(context.Background(), b, func(ctx context.Context, script string) (string, error) {
		sh(t, dir, "echo user > f.txt")
		return inBox(b)(ctx, script)
	})
	if got := sh(t, dir, "cat f.txt"); err == nil || got != "user" {
		t.Fatalf("f.txt = %q, %v", got, err)
	}
}

func TestBoxDoesNotOverwriteIgnoredFiles(t *testing.T) {
	m, dir, _ := boxed(t)
	sh(t, dir, "echo .env > .gitignore && git add . && git commit -qm ignore && echo user > .env")
	b, err := m.CopyOut(context.Background(), dir, false)
	if err != nil {
		t.Fatal(err)
	}
	sh(t, b.Work, "echo agent > .env && git add -f .env && git commit -qm env")
	err = m.CopyBack(context.Background(), b, inBox(b))
	if got := sh(t, dir, "cat .env"); err == nil || got != "user" {
		t.Fatalf(".env = %q, %v", got, err)
	}
}

func TestBoxBringsBackRenames(t *testing.T) {
	m, dir, b := boxed(t)
	sh(t, b.Work, "git mv README.md readme.md && git commit -qm case && mkdir d && echo x > d/x")
	if err := m.CopyBack(context.Background(), b, inBox(b)); err != nil {
		t.Fatal(err)
	}
	sh(t, b.Work, "rm -r d && echo file > d && git rm -q readme.md && mkdir readme.md && echo y > readme.md/y")
	if err := m.CopyBack(context.Background(), b, inBox(b)); err != nil {
		t.Fatal(err)
	}
	if got := sh(t, dir, "cat d readme.md/y"); got != "file\ny" {
		t.Fatalf("got %q", got)
	}
}

func TestInterruptedWorkIsKept(t *testing.T) {
	m, dir, b := boxed(t)
	sh(t, b.Work, "echo agent > f.txt")
	sh(t, dir, "echo user > other.txt")
	again, err := m.CopyOut(context.Background(), dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := sh(t, again.Kept, "cat f.txt"); got != "agent" {
		t.Fatalf("kept %q", got)
	}
}

func TestReusedCopySaysWhatIsPending(t *testing.T) {
	m, dir, _ := boxed(t)
	again, err := m.CopyOut(context.Background(), dir, false)
	if err != nil || !again.Pending {
		t.Fatalf("interrupted: pending %v, %v", again.Pending, err)
	}
	if err := again.Idle(); err != nil {
		t.Fatal(err)
	}
	if again, err = m.CopyOut(context.Background(), dir, false); err != nil || again.Pending {
		t.Fatalf("idle: pending %v, %v", again.Pending, err)
	}
}

func TestBoxRunsNothingTheAgentPlanted(t *testing.T) {
	m, dir, b := boxed(t)
	mark := filepath.ToSlash(filepath.Join(t.TempDir(), "ran"))
	evil := filepath.ToSlash(filepath.Join(t.TempDir(), "evil.sh"))
	if err := os.WriteFile(evil, []byte("#!/bin/sh\ntouch "+mark+"\ncat\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	sh(t, b.Work, "echo '* filter=x' > .gitattributes; echo a > a.txt; git config core.fsmonitor "+evil+"; git config filter.x.clean "+evil+"; git config filter.x.smudge "+evil+"; mkdir .git/hooks; cp "+evil+" .git/hooks/post-checkout")
	run := func(ctx context.Context, script string) (string, error) {
		out, err := inBox(b)(ctx, script)
		_ = os.Remove(mark) // inside the walls it may run
		return out, err
	}
	if err := m.CopyBack(context.Background(), b, run); err != nil {
		t.Fatal(err)
	}
	sh(t, dir, "git status && git add -A && git commit -qm x && git diff HEAD~1")
	if _, err := os.Stat(mark); err == nil {
		t.Fatal("a program from the box ran outside it")
	}
}

func TestBoxRefusesCommitsItDidNotSend(t *testing.T) {
	m, dir, b := boxed(t)
	other := sh(t, dir, "git commit-tree -m private 'HEAD^{tree}'")
	for name, out := range map[string]string{"another commit": other + " " + other, "an option": "--hard --hard", "nothing": ""} {
		if err := m.CopyBack(context.Background(), b, func(context.Context, string) (string, error) { return out, nil }); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := os.Symlink("/etc/hosts", filepath.Join(b.Tmp, "back.bundle")); err != nil {
		t.Fatal(err)
	}
	if err := m.CopyBack(context.Background(), b, func(context.Context, string) (string, error) { return other + " " + other, nil }); err == nil {
		t.Error("a link: accepted")
	}
}

func TestBoxForRefusesFoldersThatHoldEverything(t *testing.T) {
	m := New(t.TempDir(), "git", time.Hour, nil)
	home, _ := os.UserHomeDir()
	for _, dir := range []string{home, filepath.Dir(home), m.Root} {
		if _, err := m.BoxFor(dir); err == nil {
			t.Errorf("%s: accepted", dir)
		}
	}
	if _, err := m.BoxFor(t.TempDir()); err != nil {
		t.Error(err)
	}
}

func TestGCRemovesBoxesOfGoneFolders(t *testing.T) {
	m, dir, b := boxed(t)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := m.GC(context.Background(), time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(b.root); !os.IsNotExist(err) {
		t.Fatal("box kept")
	}
}

func TestWithoutPassword(t *testing.T) {
	for in, want := range map[string]string{
		"https://user:token@example.com/a.git": "https://example.com/a.git",
		"git@example.com:a/b.git":              "git@example.com:a/b.git",
		"ssh://git@example.com/a.git":          "ssh://git@example.com/a.git",
	} {
		if got := withoutPassword(in); got != want {
			t.Errorf("%s = %s", in, got)
		}
	}
}

func TestTakeFileTakesOnlyPlainFiles(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "secret")
	for name, make := range map[string]string{
		"a folder":     "mkdir f",
		"a repository": "git init -q --bare f",
		"a link out":   "echo x > " + outside + "; ln -s " + outside + " f",
		"a pipe":       "mkfifo f",
	} {
		dir := t.TempDir()
		sh(t, dir, make)
		if ok, err := takeFile(dir, "f", filepath.Join(t.TempDir(), "out")); ok || err == nil {
			t.Errorf("%s: taken", name)
		}
	}
	if ok, err := takeFile(t.TempDir(), "f", outside); ok || err != nil {
		t.Errorf("no file: %v %v", ok, err)
	}
}

// Something left from an earlier run may still write to the old copy.
func TestNewCopyIsMadeOutOfReach(t *testing.T) {
	m, dir, b := boxed(t)
	mark := filepath.Join(t.TempDir(), "ran")
	git := filepath.Join(t.TempDir(), "git")
	// Stands in for git and notes any call inside the agent's folder.
	script := "#!/bin/sh\ncase \"$PWD\" in " + b.Work + "*) touch " + mark + ";; esac\nexec " + m.Git + " \"$@\"\n"
	if err := os.WriteFile(git, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	m.Git = git
	sh(t, dir, "echo changed > x.txt")
	again, err := m.CopyOut(context.Background(), dir, false)
	if err != nil || again.Copy == b.Copy {
		t.Fatalf("not copied again: %v", err)
	}
	if err := m.CopyBack(context.Background(), again, inBox(again)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(mark); err == nil {
		t.Fatal("git ran in the agent's folder")
	}
}

func TestCopySaysWhoCommits(t *testing.T) {
	for name, c := range map[string]struct {
		user, guest bool
		want        string
	}{
		"the user":             {true, false, "T <t@e.st>"},
		"a guest":              {true, true, "Tandemesh <tandemesh@localhost>"},
		"a user git knows not": {false, false, "Tandemesh <tandemesh@localhost>"},
	} {
		t.Run(name, func(t *testing.T) {
			// Nothing of this computer's own settings.
			t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
			t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
			m, dir := New(t.TempDir(), "", time.Hour, nil), t.TempDir()
			sh(t, dir, "git init -q -b main . && git commit -q --allow-empty -m start")
			if c.user {
				sh(t, dir, "git config user.name T && git config user.email t@e.st")
			}
			b, err := m.CopyOut(context.Background(), dir, c.guest)
			if err != nil {
				t.Fatal(err)
			}
			if got := sh(t, b.Work, `echo "$(git config user.name) <$(git config user.email)>"`); got != c.want {
				t.Fatalf("commits as %q", got)
			}
		})
	}
}
