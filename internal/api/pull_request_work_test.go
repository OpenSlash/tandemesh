package api

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/store"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func TestPullRequestCheckout(t *testing.T) {
	own := domain.Task{
		WorkType: domain.WorkPullRequest, Provider: "github", Instance: "acme/site", WorkID: "7",
		URL: "https://github.com/acme/site/pull/7", PlatformState: "open", HeadBranch: "fix", HeadRepo: "Acme/Site", BaseBranch: "main",
	}
	with := func(change func(*domain.Task)) domain.Task { c := own; change(&c); return c }
	cases := map[string]struct {
		task domain.Task
		want prCheckout
	}{
		"own branch": {own, prCheckout{"acme/site", "origin/fix", "fix"}},
		"fork":       {with(func(p *domain.Task) { p.HeadRepo = "eve/site" }), prCheckout{"acme/site", "origin/pull/7/head", ""}},
		"fork gone":  {with(func(p *domain.Task) { p.HeadRepo = "" }), prCheckout{"acme/site", "origin/pull/7/head", ""}},
		"closed":     {with(func(p *domain.Task) { p.PlatformState = "closed" }), prCheckout{"acme/site", "origin/pull/7/head", ""}},
		"merged":     {with(func(p *domain.Task) { p.PlatformState = "merged" }), prCheckout{"acme/site", "origin/main", ""}},
		"gitlab fork": {with(func(p *domain.Task) {
			p.Provider, p.URL, p.HeadRepo = "gitlab", "https://git.acme.test/acme/site/-/merge_requests/7", "eve/site"
		}), prCheckout{"https://git.acme.test/acme/site.git", "origin/merge-requests/7/head", ""}},
	}
	for name, tc := range cases {
		got, err := pullRequestCheckout(&tc.task)
		if err != nil || got != tc.want {
			t.Errorf("%s: got %+v, %v; want %+v", name, got, err, tc.want)
		}
	}
	unknown := with(func(p *domain.Task) { p.HeadBranch = "" })
	if _, err := pullRequestCheckout(&unknown); err == nil {
		t.Error("an unknown branch was checked out")
	}
}

// Tasks imported before branches were recorded learn theirs on a poll.
func TestPullRequestTaskLearnsItsBranch(t *testing.T) {
	srv, st, reader, _ := deployFixture(t)
	ctx := t.Context()
	reader.pulls = []integration.PullRequest{deployPR(2, "a1")}
	srv.SyncPullRequestEvents(ctx)
	task := pullRequestTask(t, st, "2")
	if task.HeadBranch != "home" || task.HeadRepo != "acme/site" || task.BaseBranch != "main" {
		t.Fatalf("new task = %+v", task)
	}
	if err := st.SetTaskBranches(ctx, task.ID, "", "", ""); err != nil {
		t.Fatal(err)
	}
	srv.SyncPullRequestEvents(ctx)
	if task = pullRequestTask(t, st, "2"); task.HeadBranch != "home" || task.BaseBranch != "main" {
		t.Fatalf("known task = %+v", task)
	}
}

func TestAgentWorksOnThePullRequestsBranch(t *testing.T) {
	srv, st, reader, _ := deployFixture(t)
	ctx := t.Context()
	reader.pulls = []integration.PullRequest{deployPR(2, "a1")}
	srv.SyncPullRequestEvents(ctx)
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	task := pullRequestTask(t, st, "2")
	run := postJSON[domain.Run](t, ts.URL+"/api/v1/tasks/"+task.ID+"/runs", map[string]any{"agentId": "claude", "prompt": "Fix the typo."})
	if run.Repo != "https://github.test/acme/site.git" || run.Base != "origin/home" || run.Branch != "home" {
		t.Fatalf("run = %s %s %s", run.Repo, run.Base, run.Branch)
	}
	for _, want := range []string{"its branch, home", "git diff origin/main...HEAD", "Fix the typo."} {
		if !strings.Contains(run.Prompt, want) {
			t.Fatalf("prompt lacks %q:\n%s", want, run.Prompt)
		}
	}
}

// groupOnPullRequest runs a group of one on pr until its member is done.
func groupOnPullRequest(t *testing.T, pr integration.PullRequest) (*Server, *store.Store, *pullsReader, *domain.Run, *domain.GroupRun) {
	t.Helper()
	srv, st, reader, _ := deployFixture(t)
	ctx := t.Context()
	pr.AuthorAssociation = "MEMBER"
	reader.pulls = []integration.PullRequest{pr}
	srv.SyncPullRequestEvents(ctx)
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"})
	task := pullRequestTask(t, st, "2")
	gr := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+task.ID+"/group-runs", map[string]any{"groupId": group.ID, "prompt": "Fix the typo."})
	run, err := st.GetRun(ctx, gr.Assignments[0].RunID)
	if err != nil || run == nil {
		t.Fatalf("member run: %v", err)
	}
	if _, ok, err := st.AssignRun(ctx, run.ID, "mac", time.Now().Add(time.Minute)); err != nil || !ok {
		t.Fatalf("assign: ok=%v err=%v", ok, err)
	}
	if err := st.MarkWorktreeReady(ctx, run.ID, "/runs/pr/workspace", run.Branch); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AppendEvent(ctx, run.ID, "agent.message.complete", map[string]any{"role": "assistant", "text": "REPORT: fixed the typo"}); err != nil {
		t.Fatal(err)
	}
	if ok, err := st.UpdateStatus(ctx, run.ID, domain.RunLeased, domain.RunSucceeded, "", ""); err != nil || !ok {
		t.Fatalf("finish: ok=%v err=%v", ok, err)
	}
	srv.AdvanceGroupRuns(ctx)
	done, _ := st.GetGroupRun(ctx, gr.ID)
	if done.Status != domain.GroupRunSucceeded {
		t.Fatalf("group run = %+v", done)
	}
	return srv, st, reader, run, done
}

func pullRequestComment(t *testing.T, st *store.Store, gr *domain.GroupRun) string {
	t.Helper()
	items, err := st.DueWritebacks(context.Background(), time.Now().Add(time.Minute), 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, wb := range items {
		if wb.ID == "wb_group_"+gr.ID {
			return wb.Markdown
		}
	}
	return ""
}

func TestGroupPushesToThePullRequest(t *testing.T) {
	for name, tc := range map[string]struct{ commit, want string }{
		"changed":   {"b2c3d4e fix the typo", "pushed its changes"},
		"unchanged": {"a1a1a1a new home page", "no code changed"},
	} {
		t.Run(name, func(t *testing.T) {
			srv, st, reader, run, gr := groupOnPullRequest(t, deployPR(2, "a1a1a1a1a1a1"))
			if run.Branch != "home" || !strings.Contains(run.Prompt, "Leave committing and pushing to Tandemesh") || !strings.Contains(run.Prompt, "Fix the typo.") {
				t.Fatalf("member run on %s: %s", run.Branch, run.Prompt)
			}
			job, _ := st.GetGitJob(t.Context(), gr.PublishJobID)
			if job == nil || job.Action != "update" || !strings.HasPrefix(job.Message, "fixed the typo\n") {
				t.Fatalf("job = %+v", job)
			}
			// The poll may see the push before the job reports it.
			commit, _, _ := strings.Cut(tc.commit, " ")
			reader.pulls[0].HeadSHA = commit
			srv.SyncPullRequestEvents(t.Context())
			srv.groupPublished(t.Context(), job, "succeeded", `{"lastCommit":"`+tc.commit+`"}`, "")
			if got, _ := st.GetGroupRun(t.Context(), gr.ID); got.PullRequest == "" || got.PublishError != "" {
				t.Fatalf("group run = %+v", got)
			}
			if got := pullRequestComment(t, st, gr); !strings.Contains(got, tc.want) || !strings.Contains(got, "fixed the typo") {
				t.Fatalf("comment = %q", got)
			}
		})
	}
}

func TestGroupOnlyReadsAFork(t *testing.T) {
	pr := deployPR(2, "a1")
	pr.HeadRepo = "eve/site"
	_, st, _, run, gr := groupOnPullRequest(t, pr)
	if run.Base != "origin/pull/2/head" || run.Branch == "home" || !strings.Contains(run.Prompt, "Change no files") {
		t.Fatalf("run %s %s: %s", run.Base, run.Branch, run.Prompt)
	}
	if gr.PublishJobID != "" || gr.PublishError != "" {
		t.Fatalf("published a fork: %+v", gr)
	}
	if got := pullRequestComment(t, st, gr); !strings.Contains(got, "fixed the typo") {
		t.Fatalf("comment = %q", got)
	}
}
