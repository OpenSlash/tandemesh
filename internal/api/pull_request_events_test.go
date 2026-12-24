package api

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/store"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// pullsReader serves whatever pull requests a test sets.
type pullsReader struct{ pulls []integration.PullRequest }

func (*pullsReader) ListAssigned(context.Context, integration.Credential, integration.ListOptions) ([]integration.WorkItem, error) {
	return nil, nil
}

func (p *pullsReader) ListPullRequests(context.Context, integration.Credential, string) ([]integration.PullRequest, error) {
	return append([]integration.PullRequest(nil), p.pulls...), nil
}

// deployFixture is a bound repository with a pull request automation.
func deployFixture(t *testing.T) (*Server, *store.Store, *pullsReader, *domain.Automation) {
	t.Helper()
	ctx := t.Context()
	st, err := store.Open(filepath.Join(t.TempDir(), "pr.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	conn := &domain.Connection{ID: "conn_gh", Provider: "github", Instance: "acme", Status: "connected", Enabled: true}
	if err := st.UpsertConnection(ctx, conn); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertBinding(ctx, &domain.ResourceBinding{ID: "bind_gh", WorkspaceID: "ws_default", ConnectionID: conn.ID, Provider: "github", ExternalID: "acme/site", Direction: "read_write", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	a := &domain.Automation{
		ID: "auto_deploy", WorkspaceID: "ws_default", Name: "deploy", Provider: "github", Instance: "acme",
		TriggerKind: domain.TriggerPullRequest, TriggerValue: "deploy, 部署", AgentID: "claude",
		Prompt: "Deploy it.", Enabled: true, CreatedAt: time.Now().Add(-time.Hour),
	}
	if err := st.UpsertAutomation(ctx, a); err != nil {
		t.Fatal(err)
	}
	reader := &pullsReader{}
	reg := testRegistry()
	gh, _ := reg.Get("github")
	gh.Reader = reader
	srv := New(config.Config{User: "alice", GitHubAppWebhookSecret: "secret"}, st, nil, hub.New(), reg, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	return srv, st, reader, a
}

func deployPR(number int, sha string) integration.PullRequest {
	return integration.PullRequest{
		Number: number, URL: "https://github.test/acme/site/pull/1", Title: "deploy: new home page", State: "open",
		Branch: "home", Base: "main", HeadSHA: sha, HeadRepo: "acme/site", Author: "alice",
	}
}

func TestPollingStartsARunForEachChange(t *testing.T) {
	srv, st, reader, _ := deployFixture(t)
	ctx := t.Context()
	poll := func(want int, why string) {
		t.Helper()
		if got := srv.SyncPullRequestEvents(ctx); got != want {
			t.Fatalf("%s: started %d runs, want %d", why, got, want)
		}
	}
	old := deployPR(1, "old")
	reader.pulls = []integration.PullRequest{old}
	poll(0, "what was there when the repository was bound")
	pr := deployPR(2, "a1")
	reader.pulls = []integration.PullRequest{pr, old}
	poll(1, "a new pull request")
	poll(0, "nothing changed")
	pr.HeadSHA = "a2"
	reader.pulls = []integration.PullRequest{pr, old}
	poll(1, "a push")
	pr.State, pr.MergedAt, pr.MergeSHA = "closed", time.Now(), "m1"
	reader.pulls = []integration.PullRequest{pr, old}
	poll(1, "a merge")
	poll(0, "still merged")

	runs, err := st.ListRuns(ctx, "", "", 10)
	if err != nil || len(runs) != 3 {
		t.Fatalf("runs = %d, err = %v", len(runs), err)
	}
	var merged *domain.Run
	for i := range runs {
		if runs[i].Work.Revision == "m1" {
			merged = runs[i]
		}
	}
	if merged == nil || merged.Work.Type != "pull_request" || merged.Work.ID != "2" || merged.AutomationID != "auto_deploy" {
		t.Fatalf("merged run = %+v", merged)
	}
	for _, want := range []string{"Deploy it.", "Number: 2", "Head commit: a2", "Merge commit: m1", "State: merged"} {
		if !strings.Contains(merged.Prompt, want) {
			t.Fatalf("prompt lacks %q:\n%s", want, merged.Prompt)
		}
	}
}

func TestMergedTriggerWaitsForTheMerge(t *testing.T) {
	srv, st, reader, a := deployFixture(t)
	a.TriggerKind = domain.TriggerPullRequestMerged
	if err := st.UpsertAutomation(t.Context(), a); err != nil {
		t.Fatal(err)
	}
	// Open before the automation first looked: merging it still counts.
	pr := deployPR(2, "a1")
	reader.pulls = []integration.PullRequest{pr}
	srv.SyncPullRequestEvents(t.Context())
	reader.pulls[0].HeadSHA = "a2"
	if n := srv.SyncPullRequestEvents(t.Context()); n != 0 {
		t.Fatalf("open pull request started %d runs", n)
	}
	reader.pulls[0].State, reader.pulls[0].MergedAt, reader.pulls[0].MergeSHA = "closed", time.Now(), "m1"
	if n := srv.SyncPullRequestEvents(t.Context()); n != 1 {
		t.Fatalf("merge started %d runs", n)
	}
}

func TestPullRequestsThatDoNotStartRuns(t *testing.T) {
	cases := map[string]func(*integration.PullRequest){
		"draft":                 func(p *integration.PullRequest) { p.Draft = true },
		"closed unmerged":       func(p *integration.PullRequest) { p.State = "closed" },
		"a stranger's fork":     func(p *integration.PullRequest) { p.HeadRepo = "mallory/site"; p.AuthorAssociation = "NONE" },
		"word within a word":    func(p *integration.PullRequest) { p.Title = "fix deployment docs" },
		"merged long ago":       func(p *integration.PullRequest) { p.MergedAt = time.Now().AddDate(-1, 0, 0) },
		"no commit to point at": func(p *integration.PullRequest) { p.HeadSHA = "" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			srv, _, reader, _ := deployFixture(t)
			srv.SyncPullRequestEvents(t.Context())
			pr := deployPR(2, "a1")
			change(&pr)
			reader.pulls = []integration.PullRequest{pr}
			if n := srv.SyncPullRequestEvents(t.Context()); n != 0 {
				t.Fatalf("started %d runs", n)
			}
		})
	}
}

func TestLateLabelStartsARun(t *testing.T) {
	srv, _, reader, _ := deployFixture(t)
	pr := deployPR(2, "a1")
	pr.Title = "new home page"
	reader.pulls = []integration.PullRequest{pr}
	srv.SyncPullRequestEvents(t.Context())
	if n := srv.SyncPullRequestEvents(t.Context()); n != 0 {
		t.Fatalf("unlabelled started %d runs", n)
	}
	reader.pulls[0].Labels = []string{"部署"}
	if n := srv.SyncPullRequestEvents(t.Context()); n != 1 {
		t.Fatalf("labelled started %d runs", n)
	}
}

func TestEnablingAnAutomationSkipsItsBacklog(t *testing.T) {
	srv, st, reader, a := deployFixture(t)
	srv.SyncPullRequestEvents(t.Context())
	a.Enabled = false
	if err := st.UpsertAutomation(t.Context(), a); err != nil {
		t.Fatal(err)
	}
	reader.pulls = []integration.PullRequest{deployPR(2, "a1")}
	srv.SyncPullRequestEvents(t.Context())
	a.Enabled = true
	if err := st.UpsertAutomation(t.Context(), a); err != nil {
		t.Fatal(err)
	}
	if n := srv.SyncPullRequestEvents(t.Context()); n != 0 {
		t.Fatalf("backlog started %d runs", n)
	}
}

func TestWebhookAndPollStartOneRun(t *testing.T) {
	srv, st, reader, _ := deployFixture(t)
	srv.SyncPullRequestEvents(t.Context())
	ts := httptest.NewServer(srv.Router())
	defer ts.Close()
	post := func(action string) {
		t.Helper()
		body := `{"action":"` + action + `","repository":{"full_name":"acme/site"},"pull_request":{"number":2,"html_url":"https://github.test/acme/site/pull/2","title":"deploy: home","state":"open","merged_at":null,"head":{"ref":"home","sha":"a1","repo":{"full_name":"acme/site"}},"base":{"ref":"main"},"user":{"login":"alice"}}}`
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/webhooks/github/app", strings.NewReader(body))
		req.Header.Set("X-Hub-Signature-256", signGitHub("secret", body))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusAccepted {
			t.Fatalf("status = %d", resp.StatusCode)
		}
	}
	count := func() int {
		runs, err := st.ListRuns(t.Context(), "", "", 10)
		if err != nil {
			t.Fatal(err)
		}
		return len(runs)
	}
	post("assigned")
	if count() != 0 {
		t.Fatal("an unrelated action started a run")
	}
	post("opened")
	reader.pulls = []integration.PullRequest{deployPR(2, "a1")}
	srv.SyncPullRequestEvents(t.Context())
	if n := count(); n != 1 {
		t.Fatalf("runs = %d, want 1", n)
	}
}

func TestIssueEventsDoNotStartPullRequestAutomations(t *testing.T) {
	_, _, _, a := deployFixture(t)
	in := inboundEvent{ev: integration.Event{Kind: "opened"}, work: domain.WorkRef{Instance: "acme/site"}}
	if skip := automationSkip(a, in); skip != "SKIP_TRIGGER" {
		t.Fatalf("skip = %q", skip)
	}
}

func signGitHub(secret, body string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func pullRequestTask(t *testing.T, st *store.Store, number string) *domain.Task {
	t.Helper()
	task, err := st.GetTask(t.Context(), store.TaskID(domain.WorkRef{Provider: "github", Instance: "acme/site", Type: domain.WorkPullRequest, ID: number}))
	if err != nil {
		t.Fatal(err)
	}
	return task
}

func TestOpenPullRequestsBecomeTasks(t *testing.T) {
	srv, st, reader, _ := deployFixture(t)
	ctx := t.Context()
	closed := deployPR(1, "old")
	closed.State = "closed"
	draft := deployPR(2, "a1")
	draft.Draft = true
	reader.pulls = []integration.PullRequest{draft, closed}
	srv.SyncPullRequestEvents(ctx)
	if pullRequestTask(t, st, "1") != nil {
		t.Fatal("a closed pull request was imported")
	}
	task := pullRequestTask(t, st, "2")
	if task == nil || task.PlatformState != "draft" || task.Status != domain.TaskOpen || task.WorkType != domain.WorkPullRequest {
		t.Fatalf("draft = %+v", task)
	}

	// Work in progress here survives a push; the merge finishes it.
	if err := st.SetTaskStatus(ctx, task.ID, domain.TaskInProgress); err != nil {
		t.Fatal(err)
	}
	reader.pulls[0].HeadSHA = "a2"
	srv.SyncPullRequestEvents(ctx)
	if got := pullRequestTask(t, st, "2"); got.Status != domain.TaskInProgress || got.Revision != "a2" {
		t.Fatalf("after a push: %s %s", got.Status, got.Revision)
	}
	before := pullRequestTask(t, st, "2").UpdatedAt
	time.Sleep(5 * time.Millisecond)
	srv.SyncPullRequestEvents(ctx)
	if got := pullRequestTask(t, st, "2"); !got.UpdatedAt.Equal(before) {
		t.Fatal("an unchanged pull request was written again")
	}
	reader.pulls[0].Draft, reader.pulls[0].State, reader.pulls[0].MergedAt = false, "closed", time.Now()
	srv.SyncPullRequestEvents(ctx)
	if got := pullRequestTask(t, st, "2"); got.Status != domain.TaskDone || got.PlatformState != "merged" {
		t.Fatalf("after the merge: %s %s", got.Status, got.PlatformState)
	}
}

func TestPullRequestsClosedSinceBindingBecomeTasks(t *testing.T) {
	srv, st, reader, _ := deployFixture(t)
	closed := func(number int, at time.Time, merged bool) integration.PullRequest {
		pr := deployPR(number, "sha"+strconv.Itoa(number))
		pr.State, pr.ClosedAt = "closed", at
		if merged {
			pr.MergedAt = at
		}
		return pr
	}
	since, before := time.Now().Add(time.Second), time.Now().Add(-time.Hour)
	reader.pulls = []integration.PullRequest{
		closed(1, since, true), closed(2, since, false), closed(3, before, true), closed(4, before, false), closed(5, time.Time{}, false),
	}
	srv.SyncPullRequestEvents(t.Context())
	for number, want := range map[string]string{"1": domain.TaskDone, "2": domain.TaskCancelled, "3": "", "4": "", "5": ""} {
		got := ""
		if task := pullRequestTask(t, st, number); task != nil {
			got = task.Status
		}
		if got != want {
			t.Errorf("pull request %s: status %q, want %q", number, got, want)
		}
	}
}

func TestAPullRequestThatStartsARunIsATask(t *testing.T) {
	srv, st, reader, _ := deployFixture(t)
	ctx := t.Context()
	pr := deployPR(1, "a1")
	pr.Title, pr.State, pr.MergeSHA = "new home page", "closed", "m1"
	pr.MergedAt = time.Now().Add(-time.Minute) // after the automation, before the binding
	pr.ClosedAt = pr.MergedAt
	reader.pulls = []integration.PullRequest{pr}
	srv.SyncPullRequestEvents(ctx)
	if pullRequestTask(t, st, "1") != nil {
		t.Fatal("imported before it started anything")
	}
	reader.pulls[0].Labels = []string{"deploy"}
	if n := srv.SyncPullRequestEvents(ctx); n != 1 {
		t.Fatalf("started %d runs", n)
	}
	task := pullRequestTask(t, st, "1")
	if task == nil || task.Status != domain.TaskDone {
		t.Fatalf("task = %+v", task)
	}
	runs, err := st.ListRuns(ctx, "ws_default", "", 10)
	if err != nil || len(runs) != 1 || runs[0].TaskID != task.ID {
		t.Fatalf("runs = %+v, %v", runs, err)
	}

	// The automation names no connection: its result goes out on the one
	// the repository is bound through.
	runs[0].Status = domain.RunSucceeded
	guests := *runs[0]
	guests.CreatedBy = domain.GuestActor("gst_1")
	srv.enqueueWritebacks(ctx, &guests)
	due, err := st.DueWritebacks(ctx, time.Now().Add(time.Minute), 10)
	if err != nil || len(due) != 0 {
		t.Fatalf("a guest's run is published: %+v, %v", due, err)
	}
	srv.enqueueWritebacks(ctx, runs[0])
	due, err = st.DueWritebacks(ctx, time.Now().Add(time.Minute), 10)
	if err != nil || len(due) != 1 || due[0].ConnectionID != "conn_gh" {
		t.Fatalf("writebacks = %+v, %v", due, err)
	}
}

func TestClosedUnmergedPullRequestIsCancelled(t *testing.T) {
	srv, st, reader, _ := deployFixture(t)
	reader.pulls = []integration.PullRequest{deployPR(2, "a1")}
	srv.SyncPullRequestEvents(t.Context())
	reader.pulls[0].State = "closed"
	srv.SyncPullRequestEvents(t.Context())
	if got := pullRequestTask(t, st, "2"); got.Status != domain.TaskCancelled {
		t.Fatalf("status = %s", got.Status)
	}
}

func TestPullRequestIsASubtaskOfItsIssue(t *testing.T) {
	srv, st, reader, _ := deployFixture(t)
	ctx := t.Context()
	issue := func(id string) *domain.Task {
		task, err := st.EnsureTaskIn(ctx, "ws_default", domain.WorkRef{Provider: "github", Instance: "acme/site", Type: "issue", ID: id}, domain.Snapshot{Title: "issue " + id})
		if err != nil {
			t.Fatal(err)
		}
		return task
	}
	seven, eight := issue("7"), issue("8")
	if err := st.CreateRun(ctx, &domain.Run{ID: "run_x", WorkspaceID: "ws_default", TaskID: eight.ID, Repo: "acme/site", Branch: "tandemesh/X", Status: domain.RunSucceeded}); err != nil {
		t.Fatal(err)
	}
	one, two, made, fork := deployPR(21, "a"), deployPR(22, "b"), deployPR(23, "c"), deployPR(24, "d")
	one.Body = "fixes #7"
	two.Body = "see #7 and #8"
	made.Branch = "tandemesh/X"
	fork.Branch, fork.HeadRepo = "tandemesh/X", "mallory/site"
	reader.pulls = []integration.PullRequest{one, two, made, fork}
	srv.SyncPullRequestEvents(ctx)
	for number, want := range map[string]string{"21": seven.ID, "22": "", "23": eight.ID, "24": ""} {
		if got := pullRequestTask(t, st, number); got.ParentID != want {
			t.Errorf("#%s: parent = %q, want %q", number, got.ParentID, want)
		}
	}
}

// An agent's own pull request must not start the next agent, and finishing
// a pull request's task here must not close it on the platform.
func TestPullRequestTasksStartAndCloseNothing(t *testing.T) {
	srv, st, reader, _ := deployFixture(t)
	ctx := t.Context()
	if err := st.UpsertAssignmentRule(ctx, &domain.AssignmentRule{ID: "rule_all", WorkspaceID: "ws_default", AgentID: "claude", AutoDispatch: true, Policy: "always", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertBinding(ctx, &domain.ResourceBinding{ID: "bind_gh", WorkspaceID: "ws_default", ConnectionID: "conn_gh", Provider: "github", ExternalID: "acme/site", Direction: "read_write", Enabled: true, Settings: map[string]string{settingWritebackStatus: "true"}}); err != nil {
		t.Fatal(err)
	}
	reader.pulls = []integration.PullRequest{deployPR(2, "a1")}
	srv.SyncPullRequestEvents(ctx)
	task := pullRequestTask(t, st, "2")
	if run := srv.applyAssignmentRules(ctx, task); run != nil || task.AssigneeAgentID != "" {
		t.Fatalf("run = %+v, assignee = %q", run, task.AssigneeAgentID)
	}
	srv.enqueueStatusWriteback(ctx, task, domain.TaskDone)
	if due, err := st.DueWritebacks(ctx, time.Now().Add(time.Hour), 10); err != nil || len(due) != 0 {
		t.Fatalf("writebacks = %+v, err = %v", due, err)
	}
}
