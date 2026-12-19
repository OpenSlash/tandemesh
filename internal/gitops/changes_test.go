package gitops

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func changesRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("needs git")
	}
	root := t.TempDir()
	git(t, root, "init", "-b", "topic")
	git(t, root, "config", "user.email", "test@example.com")
	git(t, root, "config", "user.name", "Test")
	git(t, root, "config", "commit.gpgSign", "false")
	return root
}

func changeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func readChanges(t *testing.T, dir, file string) *Changes {
	t.Helper()
	got, err := (&Service{Git: "git"}).FolderChanges(t.Context(), dir, file)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestFolderChangesScopedStages(t *testing.T) {
	root := changesRepo(t)
	dir := filepath.Join(root, "inside")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	const file = "--[a] 代码.txt"
	changeFile(t, root, "outside", "before\n")
	changeFile(t, dir, file, "one\n")
	git(t, root, "add", ".")
	git(t, root, "commit", "-m", "init")
	changeFile(t, dir, file, "two\n")
	git(t, dir, "add", ".")
	changeFile(t, dir, file, "three\n")
	changeFile(t, root, "outside", "after\n")
	got := readChanges(t, dir, file)
	if got.Branch != "topic" || got.Head == "" || len(got.Files) != 1 || got.Files[0] != (Change{file, "MM"}) || got.Patch == nil || !strings.Contains(got.Patch.Staged, "+two") || !strings.Contains(got.Patch.Unstaged, "+three") {
		t.Fatalf("changes %+v, patch %+v", got, got.Patch)
	}
	for _, name := range []string{"", "../outside", ":(glob)**", "outside"} {
		if readChanges(t, dir, name).Patch != nil {
			t.Errorf("unexpected patch for %q", name)
		}
	}
	git(t, root, "checkout", "--detach")
	if got := readChanges(t, dir, ""); got.Branch != "" || got.Head == "" {
		t.Fatalf("detached %+v", got)
	}
}

func TestFolderChangesUnborn(t *testing.T) {
	root := changesRepo(t)
	changeFile(t, root, "new file", "hello\n")
	if got := readChanges(t, root, "new file"); !got.Repository || got.Branch != "topic" || got.Head != "" || len(got.Files) != 1 || got.Files[0].Status != "??" || got.Patch != nil {
		t.Fatalf("untracked %+v", got)
	}
	git(t, root, "add", ".")
	got := readChanges(t, root, "new file")
	if got.Patch == nil || !strings.Contains(got.Patch.Staged, "+hello") {
		t.Fatalf("unborn patch %+v", got.Patch)
	}
}

func TestFolderChangesPreviewLimit(t *testing.T) {
	root := changesRepo(t)
	changeFile(t, root, "big", strings.Repeat("text\n", patchLimit))
	git(t, root, "add", ".")
	got := readChanges(t, root, "big")
	if got.Patch == nil || !got.Patch.Truncated || len(got.Patch.Staged) != patchLimit {
		t.Fatal("preview not capped")
	}
}

func TestFolderChangesNoRepository(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("needs git")
	}
	dir := t.TempDir()
	if got := readChanges(t, dir, ""); got.Repository || got.CWD != dir || got.Files == nil {
		t.Fatalf("not a repo %+v", got)
	}
}
