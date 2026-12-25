package workspace

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func copiedFolder(t *testing.T, script string) (*Manager, string, *Box) {
	t.Helper()
	m := New(t.TempDir(), gitBin(t), time.Hour, nil)
	dir := t.TempDir()
	sh(t, dir, script)
	b, err := m.CopyFolder(t.Context(), dir, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.Release)
	return m, dir, b
}

func TestBoxedFolderWithoutGitComesBackWithoutGit(t *testing.T) {
	m, dir, b := copiedFolder(t, `printf 'a\r\n' > a.txt && echo gone > gone.txt && echo 'secret.txt' > .gitignore && echo s > secret.txt &&
		echo '* text=auto eol=lf filter=lfs' > .gitattributes && mkdir -p 'my sub' && git init -q 'my sub' && echo in > 'my sub/in.txt'`)
	if got := sh(t, b.Work, "cat secret.txt 'my sub/in.txt'; od -An -c a.txt | tr -d ' \n'; echo; ls -d 'my sub/.git' 2>/dev/null || echo none"); got != "s\nin\na\\r\\n\nnone" {
		t.Fatalf("copy: %q", got)
	}
	sh(t, b.Work, `git add -A && git commit -qm mine; rm gone.txt; printf 'b\r\n' > a.txt; echo t > secret.txt; echo out > 'my sub/out.txt'
		git init -q cloned && echo c > cloned/c.txt && git -C cloned add . && git -C cloned commit -qm c; mkdir -p x && echo 'gitdir: ../y' > x/.git && echo x > x/x.txt`)
	if err := m.CopyBack(t.Context(), b, inBox(b)); err != nil {
		t.Fatal(err)
	}
	if got := sh(t, dir, `od -An -c a.txt | tr -d ' \n'; echo; cat secret.txt 'my sub/in.txt' 'my sub/out.txt' cloned/c.txt x/x.txt; test -e gone.txt || echo removed; find . -name .git`); got != "b\\r\\n\nt\nin\nout\nc\nx\nremoved\n./my sub/.git" {
		t.Fatalf("folder: %q", got)
	}
	b.Release()
	again, err := m.CopyFolder(t.Context(), dir, false)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Release()
	if again.Copy != b.Copy || again.Pending {
		t.Fatalf("a folder left alone was copied anew: %+v", again)
	}
}

func TestBoxedFolderKeepsWhatTheUserChangedMeanwhile(t *testing.T) {
	m, dir, b := copiedFolder(t, "echo a > a.txt")
	sh(t, b.Work, "echo agent > a.txt")
	sh(t, dir, "echo user > b.txt")
	err := m.CopyBack(t.Context(), b, inBox(b))
	if err == nil || !strings.Contains(err.Error(), "is kept in") {
		t.Fatalf("got %v", err)
	}
	if got := sh(t, dir, "cat a.txt b.txt"); got != "a\nuser" {
		t.Fatalf("folder: %q", got)
	}
}

func TestBoxedFolderKeepsARepositoryTheAgentReplaced(t *testing.T) {
	m, dir, b := copiedFolder(t, "git init -q sub && echo a > sub/a.txt")
	sh(t, b.Work, "rm -rf sub && echo file > sub")
	if err := m.CopyBack(t.Context(), b, inBox(b)); err == nil {
		t.Fatal("accepted")
	}
	if got := sh(t, dir, "cat sub/a.txt && test -d sub/.git && echo git"); got != "a\ngit" {
		t.Fatalf("folder: %q", got)
	}
}

func TestBoxedCheckoutUsedAsAFolderKeepsItsCommitsAndIndex(t *testing.T) {
	m, dir, b := copiedFolder(t, `git init -q -b main . && echo a > a.txt && echo s > s.txt && git add . && git commit -qm first &&
		echo staged > s.txt && git add s.txt`)
	if got := sh(t, b.Work, "git log --format=%s; git status --porcelain"); got != "first\n M s.txt" {
		t.Fatalf("copy: %q", got)
	}
	sh(t, b.Work, "echo b > a.txt && git commit -qam agent && echo n > new.txt")
	if err := m.CopyBack(t.Context(), b, inBox(b)); err != nil {
		t.Fatal(err)
	}
	if got := sh(t, dir, "git log --format=%s; git status --porcelain; cat a.txt"); got != "first\n M a.txt\nM  s.txt\n?? new.txt\nb" {
		t.Fatalf("folder: %q", got)
	}
}

func TestBoxedRunsInOneFolderTakeTurns(t *testing.T) {
	m, dir, b := copiedFolder(t, "echo a > a.txt")
	short, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := m.CopyFolder(short, dir, false); err == nil {
		t.Fatal("two agents got one copy")
	}
	b.Release()
	next, err := m.CopyFolder(t.Context(), dir, false)
	if err != nil {
		t.Fatal(err)
	}
	next.Release()
}

func TestBoxedEmptyFolder(t *testing.T) {
	m, dir, b := copiedFolder(t, "true")
	sh(t, b.Work, "echo a > a.txt")
	if err := m.CopyBack(t.Context(), b, inBox(b)); err != nil {
		t.Fatal(err)
	}
	if raw, err := os.ReadFile(filepath.Join(dir, "a.txt")); err != nil || string(raw) != "a\n" {
		t.Fatalf("%q %v", raw, err)
	}
}
