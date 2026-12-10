package gitops

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

func TestShipCommitsAndPushes(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	root := t.TempDir()
	remote := filepath.Join(root, "remote.git")
	work := filepath.Join(root, "work")
	git(t, root, "init", "--bare", remote)
	if err := os.Mkdir(work, 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, work, "init", "-b", "main")
	git(t, work, "config", "user.name", "Test")
	git(t, work, "config", "user.email", "test@example.com")
	git(t, work, "remote", "add", "origin", remote)
	if err := os.WriteFile(filepath.Join(work, "README.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, work, "add", ".")
	git(t, work, "commit", "-m", "init")
	git(t, work, "push", "-u", "origin", "main")
	if err := os.WriteFile(filepath.Join(work, "README.md"), []byte("hello world\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := New()
	status, err := svc.Inspect(context.Background(), work)
	if err != nil || status.Clean {
		t.Fatalf("status = %+v err=%v", status, err)
	}
	shipped, err := svc.Ship(context.Background(), work, "update readme")
	if err != nil {
		t.Fatalf("ship: %v", err)
	}
	if !shipped.Clean {
		t.Fatalf("ship status = %+v", shipped)
	}
}

func TestGitLabRemoteDetection(t *testing.T) {
	cases := map[string]bool{
		"git@gitlab.com:acme/api.git":             true,
		"https://gitlab.example.com/acme/api.git": true,
		"git@github.com:acme/api.git":             false,
		"https://bitbucket.org/acme/api.git":      false,
	}
	for remote, want := range cases {
		if got := isGitLabRemote(remote); got != want {
			t.Fatalf("%s: got %v", remote, got)
		}
	}
}

func TestBitbucketRepo(t *testing.T) {
	cases := []struct {
		remote    string
		workspace string
		repo      string
		ok        bool
	}{
		{"git@bitbucket.org:acme/api.git", "acme", "api", true},
		{"https://bitbucket.org/acme/api.git", "acme", "api", true},
		{"git@github.com:acme/api.git", "", "", false},
	}
	for _, tc := range cases {
		workspace, repo, ok := bitbucketRepo(tc.remote)
		if workspace != tc.workspace || repo != tc.repo || ok != tc.ok {
			t.Fatalf("%s: got %q %q %v", tc.remote, workspace, repo, ok)
		}
	}
}

// Pull requests open as drafts: a person decides when one is ready.
func TestCreatePROpensADraft(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh not available")
	}
	root := t.TempDir()
	work := filepath.Join(root, "work")
	if err := os.Mkdir(work, 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, work, "init", "-b", "feature")
	git(t, work, "config", "user.name", "Test")
	git(t, work, "config", "user.email", "test@example.com")
	git(t, work, "remote", "add", "origin", "https://github.com/acme/api.git")
	if err := os.WriteFile(filepath.Join(work, "README.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, work, "add", ".")
	git(t, work, "commit", "-m", "init")
	argsFile := filepath.Join(root, "args")
	gh := filepath.Join(root, "gh")
	if err := os.WriteFile(gh, []byte("#!/bin/sh\necho \"$@\" > "+argsFile+"\necho https://github.com/acme/api/pull/1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	svc := New()
	svc.GH = gh
	url, err := svc.CreatePR(context.Background(), work)
	if err != nil || url != "https://github.com/acme/api/pull/1" {
		t.Fatalf("create = %q, %v", url, err)
	}
	raw, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	if args := string(raw); !strings.Contains(args, "pr create --draft") {
		t.Fatalf("gh args = %q", args)
	}
}

func TestLastURLSkipsWarnings(t *testing.T) {
	out := "Warning: 2 uncommitted changes\n\nhttps://github.com/acme/api/pull/9\n"
	if got := lastURL(out); got != "https://github.com/acme/api/pull/9" {
		t.Fatalf("lastURL = %q", got)
	}
}

func TestCreatePRReusesAnOpenPullRequest(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	root := t.TempDir()
	work := filepath.Join(root, "work")
	if err := os.Mkdir(work, 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, work, "init", "-b", "feature")
	git(t, work, "config", "user.name", "Test")
	git(t, work, "config", "user.email", "test@example.com")
	git(t, work, "remote", "add", "origin", "https://github.com/acme/api.git")
	git(t, work, "commit", "--allow-empty", "-m", "init")
	gh := filepath.Join(root, "gh")
	script := "#!/bin/sh\necho 'a pull request for branch \"feature\" into branch \"main\" already exists:'\necho https://github.com/acme/api/pull/7\nexit 1\n"
	if err := os.WriteFile(gh, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	svc := New()
	svc.GH = gh
	if url, err := svc.CreateDraftPR(context.Background(), work, "Fix paging", "根因"); err != nil || url != "https://github.com/acme/api/pull/7" {
		t.Fatalf("create = %q, %v", url, err)
	}
}

func TestCreateDraftPRUsesTheGivenDescription(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	root := t.TempDir()
	work := filepath.Join(root, "work")
	if err := os.Mkdir(work, 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, work, "init", "-b", "feature")
	git(t, work, "config", "user.name", "Test")
	git(t, work, "config", "user.email", "test@example.com")
	git(t, work, "remote", "add", "origin", "https://github.com/acme/api.git")
	git(t, work, "commit", "--allow-empty", "-m", "init")
	argsFile := filepath.Join(root, "args")
	gh := filepath.Join(root, "gh")
	script := "#!/bin/sh\nfor a in \"$@\"; do echo \"$a\"; done > " + argsFile + "\necho https://github.com/acme/api/pull/3\n"
	if err := os.WriteFile(gh, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	svc := New()
	svc.GH = gh
	if _, err := svc.CreateDraftPR(context.Background(), work, "Fix paging", "根因：偏移量\n测试：通过"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	args := string(raw)
	if !strings.Contains(args, "--title\nFix paging\n--body\n根因：偏移量\n测试：通过") || strings.Contains(args, "--fill") {
		t.Fatalf("gh args = %q", args)
	}
}
