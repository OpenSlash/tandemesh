package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/assistant"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/store"
)

func taskRunWork() domain.WorkRef {
	return domain.WorkRef{Provider: "github", Instance: "acme/site", Type: domain.WorkPullRequest, ID: "1"}
}

// succeedRun reports, as a daemon does, that the run ended well.
func succeedRun(t *testing.T, srv *Server, st *store.Store, id string) {
	t.Helper()
	run := mustRun(t, st, id)
	raw, _ := json.Marshal(map[string]any{"status": "succeeded"})
	srv.handleDaemonMessage(t.Context(), "mch_a", hub.Message{Type: "run.finished", RunID: id, Fence: run.Fence, Payload: raw})
}

func runToken(t *testing.T, runID string) string {
	t.Helper()
	token, err := assistant.Issue([]byte("session-key"), assistant.Claims{User: "me", RunID: runID, Scope: assistant.ScopeRun, Workspace: "ws_default"}, time.Now(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

// A task run's token reports what came of that run through its MCP server
// and reaches nothing else.
func TestRunTokenReportsItsOwnOutcome(t *testing.T) {
	srv, st, _, _ := deployFixture(t)
	srv.cfg.SessionKey = "session-key"
	runningRun(t, st, &domain.Run{ID: "run_1", WorkspaceID: "ws_default", TaskID: "task_1", Work: taskRunWork()})
	runningRun(t, st, &domain.Run{ID: "run_2", WorkspaceID: "ws_default", TaskID: "task_1", Work: taskRunWork()})
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	token := runToken(t, "run_1")

	c := &mcpClient{t: t, url: ts.URL, token: token, path: assistant.RunMCPPath}
	_, list := c.post("tools/list", map[string]any{})
	var names []string
	for _, tool := range list["result"].(map[string]any)["tools"].([]any) {
		names = append(names, tool.(map[string]any)["name"].(string))
	}
	if strings.Join(names, ",") != "report_outcome" {
		t.Fatalf("tools = %v", names)
	}
	if _, errText := c.tool("report_outcome", map[string]any{"outcome": "skipped"}); errText == "" {
		t.Fatal("skipped without a reason was taken")
	}
	if _, errText := c.tool("report_outcome", map[string]any{"outcome": "skipped", "reason": "a repeated event"}); errText != "" {
		t.Fatal(errText)
	}
	if run := mustRun(t, st, "run_1"); run.Outcome != domain.RunOutcomeSkipped || run.OutcomeReason != "a repeated event" {
		t.Fatalf("run = %s %q", run.Outcome, run.OutcomeReason)
	}
	events, err := st.ListEventsOfTypes(t.Context(), "run_1", domain.EventRunOutcome)
	if err != nil || len(events) != 1 || events[0].Payload["outcome"] != domain.RunOutcomeSkipped {
		t.Fatalf("events = %+v, %v", events, err)
	}

	post := func(path string) int {
		req, _ := http.NewRequest(http.MethodPost, ts.URL+path, strings.NewReader(`{"outcome":"done"}`))
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := post("/api/v1/runs/run_2/outcome"); code != http.StatusUnauthorized {
		t.Fatalf("another run's outcome = %d", code)
	}
	if code := post("/api/v1/runs"); code != http.StatusUnauthorized {
		t.Fatalf("the run token started a run: %d", code)
	}
	succeedRun(t, srv, st, "run_1")
	if code := post("/api/v1/runs/run_1/outcome"); code != http.StatusConflict {
		t.Fatalf("outcome after the end = %d", code)
	}
}

// A run that is no task's has no outcome to report.
func TestOnlyTaskRunsReportAnOutcome(t *testing.T) {
	srv, st, _, _ := deployFixture(t)
	srv.cfg.SessionKey = "session-key"
	// A chat with no task, and a chat about a task: neither does the task's work.
	runningRun(t, st, &domain.Run{ID: "run_chat", WorkspaceID: "ws_default"})
	runningRun(t, st, &domain.Run{ID: "run_task_chat", WorkspaceID: "ws_default", TaskID: "task_1", Role: "chat", Work: taskRunWork()})
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	for _, id := range []string{"run_chat", "run_task_chat"} {
		c := &mcpClient{t: t, url: ts.URL, token: runToken(t, id), path: assistant.RunMCPPath}
		_, list := c.post("tools/list", map[string]any{})
		if tools := list["result"].(map[string]any)["tools"].([]any); len(tools) != 0 {
			t.Fatalf("%s tools = %v", id, tools)
		}
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/runs/"+id+"/outcome", strings.NewReader(`{"outcome":"done"}`))
		req.Header.Set("Authorization", "Bearer "+runToken(t, id))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusConflict {
			t.Fatalf("%s status = %d", id, resp.StatusCode)
		}
	}
}

// A task the agent skipped gets nothing posted and no notice; one handed
// back gets the comment and tells the person why.
func TestOutcomeDecidesWhatIsPosted(t *testing.T) {
	srv, st, _, automation := deployFixture(t)
	for _, tc := range []struct {
		outcome  string
		comments int
		notice   string
	}{
		{domain.RunOutcomeSkipped, 0, ""},
		{domain.RunOutcomeHandedBack, 1, noticeHandedBack},
		{domain.RunOutcomeDone, 1, noticeRunDone},
	} {
		t.Run(tc.outcome, func(t *testing.T) {
			id := "run_" + tc.outcome
			work := taskRunWork()
			work.ID = tc.outcome
			runningRun(t, st, &domain.Run{ID: id, WorkspaceID: "ws_default", AutomationID: automation.ID, TaskID: "task_" + tc.outcome, Work: work,
				Snapshot: domain.Snapshot{Title: tc.outcome}})
			if err := st.SetRunOutcome(t.Context(), id, tc.outcome, "why"); err != nil {
				t.Fatal(err)
			}
			succeedRun(t, srv, st, id)
			due, err := st.DueWritebacks(t.Context(), time.Now().Add(time.Minute), 50)
			if err != nil {
				t.Fatal(err)
			}
			comments := 0
			for _, w := range due {
				if w.RunID == id {
					if w.Action != "comment" {
						t.Fatalf("%s writeback %s", tc.outcome, w.Action)
					}
					if led := strings.HasPrefix(w.Markdown, "**Handed back:** why"); led != (tc.outcome == domain.RunOutcomeHandedBack) {
						t.Fatalf("%s comment = %q", tc.outcome, w.Markdown)
					}
					comments++
				}
			}
			if comments != tc.comments {
				t.Fatalf("%s comments = %d", tc.outcome, comments)
			}
			notices, _, err := st.ListNotifications(t.Context(), []string{"ws_default"}, "", false, store.Page{Limit: 50})
			if err != nil {
				t.Fatal(err)
			}
			got := ""
			for _, n := range notices {
				if n.Link == "/tasks/task_"+tc.outcome {
					got = n.Type
					if tc.outcome == domain.RunOutcomeHandedBack && n.Body != "why" {
						t.Fatalf("handed back notice body = %q", n.Body)
					}
				}
			}
			if got != tc.notice {
				t.Fatalf("%s notice = %q", tc.outcome, got)
			}
		})
	}
}
