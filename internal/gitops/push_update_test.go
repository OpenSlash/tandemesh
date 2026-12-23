package gitops

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// publishedRepo is a checkout on branch "work", pushed to a bare origin.
func publishedRepo(t *testing.T) (work, remote string) {
	t.Helper()
	root := t.TempDir()
	remote, work = filepath.Join(root, "remote.git"), filepath.Join(root, "work")
	git(t, root, "init", "--bare", "-b", "main", remote)
	git(t, root, "init", "-b", "main", work)
	git(t, work, "config", "user.name", "Test")
	git(t, work, "config", "user.email", "test@example.com")
	git(t, work, "commit", "--allow-empty", "-m", "init")
	git(t, work, "remote", "add", "origin", remote)
	git(t, work, "push", "-u", "origin", "main")
	git(t, work, "remote", "set-head", "origin", "main")
	git(t, work, "checkout", "-b", "work")
	return work, remote
}

func writeWork(t *testing.T, dir, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "new.txt"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// ghSaying is a stand-in for gh that reports a pull request in state.
func ghSaying(t *testing.T, state string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell script")
	}
	path := filepath.Join(t.TempDir(), "gh")
	script := "#!/bin/sh\necho '{\"url\":\"https://example.test/pull/1\",\"state\":\"" + state + "\"}'\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func remoteLog(t *testing.T, remote string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", remote, "log", "--format=%s", "work").CombinedOutput()
	if err != nil {
		t.Fatalf("remote log: %v: %s", err, out)
	}
	return string(out)
}

func TestPublishedBranchAndUnpushed(t *testing.T) {
	work, _ := publishedRepo(t)
	svc, ctx := New(), t.Context()
	if got := svc.PublishedBranch(ctx, work); got != "" {
		t.Fatalf("a branch never pushed is published as %q", got)
	}
	git(t, work, "push", "origin", "HEAD")
	if got := svc.PublishedBranch(ctx, work); got != "work" {
		t.Fatalf("published branch = %q", got)
	}
	unpushed := func() bool {
		t.Helper()
		got, err := svc.Unpushed(ctx, work, "work")
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if unpushed() {
		t.Fatal("nothing changed, yet something is unpushed")
	}
	writeWork(t, work, "one")
	if !unpushed() {
		t.Fatal("a new file is not seen")
	}
	git(t, work, "add", ".")
	git(t, work, "commit", "-m", "one")
	if !unpushed() {
		t.Fatal("a commit is not seen")
	}
	git(t, work, "checkout", "main")
	if got := svc.PublishedBranch(ctx, work); got != "" {
		t.Fatalf("the default branch counts as published work: %q", got)
	}
}

func TestPushUpdate(t *testing.T) {
	for _, tc := range []struct {
		name, state string
		pushed      bool
	}{
		{"open", "OPEN", true},
		{"merged", "MERGED", false},
		{"closed", "CLOSED", false},
		{"unknown", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			work, remote := publishedRepo(t)
			git(t, work, "push", "origin", "HEAD")
			writeWork(t, work, "redone")
			svc := New()
			svc.GH = filepath.Join(t.TempDir(), "no-gh")
			if tc.state != "" {
				svc.GH = ghSaying(t, tc.state)
			}
			_, _, err := svc.PushUpdate(t.Context(), work, "work", "redo")
			if (err == nil) != tc.pushed {
				t.Fatalf("err = %v", err)
			}
			if got := strings.Contains(remoteLog(t, remote), "redo"); got != tc.pushed {
				t.Fatalf("pushed = %v", got)
			}
		})
	}
}

func TestPushUpdateDoesNotOverwriteOthers(t *testing.T) {
	work, remote := publishedRepo(t)
	git(t, work, "push", "origin", "HEAD")
	other := filepath.Join(t.TempDir(), "other")
	git(t, filepath.Dir(other), "clone", "-b", "work", remote, other)
	git(t, other, "-c", "user.name=O", "-c", "user.email=o@example.com", "commit", "--allow-empty", "-m", "theirs")
	git(t, other, "push", "origin", "HEAD")
	writeWork(t, work, "redone")
	svc := New()
	svc.GH = filepath.Join(t.TempDir(), "no-gh")
	if _, _, err := svc.PushUpdate(t.Context(), work, "work", "redo"); err == nil {
		t.Fatal("pushed over someone else's commit")
	}
	if log := remoteLog(t, remote); !strings.Contains(log, "theirs") {
		t.Fatalf("their commit is gone: %s", log)
	}
}

func TestPushUpdateKeepsToThePublishedBranch(t *testing.T) {
	head := func(remote, branch string) string {
		out, _ := exec.Command("git", "-C", remote, "rev-parse", "--verify", "--quiet", branch).Output()
		return strings.TrimSpace(string(out))
	}
	for _, tc := range []struct {
		name, branch string
		setup        func(t *testing.T, work, remote string)
	}{
		{"the agent switched to main", "work", func(t *testing.T, work, _ string) { git(t, work, "checkout", "main") }},
		{"the default branch", "main", func(t *testing.T, work, _ string) { git(t, work, "checkout", "main") }},
		{"the branch was deleted", "work", func(t *testing.T, _, remote string) { git(t, remote, "branch", "-D", "work") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			work, remote := publishedRepo(t)
			git(t, work, "push", "origin", "HEAD")
			tc.setup(t, work, remote)
			writeWork(t, work, "redone")
			mainBefore, workBefore := head(remote, "main"), head(remote, "work")
			svc := New()
			svc.GH = filepath.Join(t.TempDir(), "no-gh")
			if _, _, err := svc.PushUpdate(t.Context(), work, tc.branch, "redo"); err == nil {
				t.Fatal("pushed")
			}
			if head(remote, "main") != mainBefore || head(remote, "work") != workBefore {
				t.Fatal("origin changed")
			}
		})
	}
}

func TestBitbucketStatusSeesEndedPullRequests(t *testing.T) {
	for _, tc := range []struct{ name, values, want string }{
		{"merged", `{"state":"MERGED"}`, "merged"},
		{"opened again", `{"state":"DECLINED"},{"state":"OPEN"}`, "open"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if states := r.URL.Query()["state"]; len(states) != 4 {
					t.Errorf("asked for states %v", states)
				}
				fmt.Fprintf(w, `{"values":[%s]}`, tc.values)
			}))
			defer srv.Close()
			work, _ := publishedRepo(t)
			git(t, work, "remote", "set-url", "origin", "https://bitbucket.org/acme/api.git")
			svc := New()
			svc.BitbucketAPI, svc.BitbucketUser, svc.BitbucketPass = srv.URL, "u", "p"
			pr, err := svc.PRStatus(t.Context(), work)
			if err != nil || pr.State != tc.want {
				t.Fatalf("status = %+v, %v", pr, err)
			}
		})
	}
}
