package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/store"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// fakeMerger is a platform whose pull request a test describes.
type fakeMerger struct {
	integration.WorkWriter
	status integration.MergeStatus
	merged string
	ready  bool
}

func (f *fakeMerger) MergeStatus(context.Context, integration.Credential, string, int) (integration.MergeStatus, error) {
	return f.status, nil
}

func (f *fakeMerger) MarkReady(context.Context, integration.Credential, string, int) error {
	f.ready = true
	return nil
}

func (f *fakeMerger) Merge(_ context.Context, _ integration.Credential, _ string, _ int, head, method string) error {
	f.merged = head + " " + method
	return nil
}

func mergeFixture(t *testing.T) (*Server, *store.Store, *httptest.Server, *fakeMerger, *domain.Task) {
	t.Helper()
	srv, st, reader, _ := deployFixture(t)
	reader.pulls = []integration.PullRequest{deployPR(2, "a1")}
	srv.SyncPullRequestEvents(t.Context())
	merger := &fakeMerger{status: integration.MergeStatus{State: "open", HeadSHA: "a1", Base: "main", Merge: "clean", Checks: "passing", FailedChecks: []string{}, Methods: []string{"merge", "squash"}}}
	gh, _ := srv.integrations.Get("github")
	gh.Work = merger
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	return srv, st, ts, merger, pullRequestTask(t, st, "2")
}

func mergeRequest(t *testing.T, method, url, body string, header ...string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var raw json.RawMessage
	_ = json.NewDecoder(resp.Body).Decode(&raw)
	return resp.StatusCode, string(raw)
}

func TestMergeStatusNamesWhatItStarts(t *testing.T) {
	_, _, ts, _, task := mergeFixture(t)
	code, body := mergeRequest(t, http.MethodGet, ts.URL+"/api/v1/tasks/"+task.ID+"/merge", "")
	if code != http.StatusOK || !strings.Contains(body, `"automations":["deploy"]`) || !strings.Contains(body, `"check":null`) {
		t.Fatalf("%d %s", code, body)
	}
}

func TestPersonMergesWhatTheyLookedAt(t *testing.T) {
	_, st, ts, merger, task := mergeFixture(t)
	url := ts.URL + "/api/v1/tasks/" + task.ID + "/merge"
	post := func(body string, header ...string) int {
		t.Helper()
		code, _ := mergeRequest(t, http.MethodPost, url, body, header...)
		return code
	}
	if code := post(`{"headSha":"a1"}`, "X-Tandemesh-Via", "mcp"); code != http.StatusForbidden {
		t.Fatalf("an agent's tool: %d", code)
	}
	if code := post(`{"headSha":"a0"}`); code != http.StatusConflict {
		t.Fatalf("pushed to since: %d", code)
	}
	if code := post(`{"method":"squash"}`); code != http.StatusBadRequest {
		t.Fatalf("no commit named: %d", code)
	}
	if code := post(`{"headSha":"a1","method":"rebase"}`); code != http.StatusBadRequest {
		t.Fatalf("method not allowed: %d", code)
	}
	merger.status.State = "draft"
	if code := post(`{"headSha":"a1"}`); code != http.StatusConflict {
		t.Fatalf("draft: %d", code)
	}
	merger.status.State, merger.status.Merge = "open", "conflict"
	if code := post(`{"headSha":"a1"}`); code != http.StatusConflict {
		t.Fatalf("conflict: %d", code)
	}
	merger.status.Merge = "clean"
	binding, _ := st.FindBinding(t.Context(), "github", "acme/site")
	binding.Direction = "read"
	if err := st.UpsertBinding(t.Context(), binding); err != nil {
		t.Fatal(err)
	}
	if code := post(`{"headSha":"a1"}`); code != http.StatusConflict {
		t.Fatalf("read-only: %d", code)
	}
	binding.Direction = "read_write"
	if err := st.UpsertBinding(t.Context(), binding); err != nil {
		t.Fatal(err)
	}
	if merger.merged != "" {
		t.Fatalf("merged %q", merger.merged)
	}
	if code := post(`{"headSha":"a1","method":"squash"}`); code != http.StatusNoContent || merger.merged != "a1 squash" {
		t.Fatalf("%d, merged %q", code, merger.merged)
	}
}

func TestDraftIsMadeReady(t *testing.T) {
	_, _, ts, merger, task := mergeFixture(t)
	if code, body := mergeRequest(t, http.MethodPost, ts.URL+"/api/v1/tasks/"+task.ID+"/merge/ready", ""); code != http.StatusNoContent || !merger.ready {
		t.Fatalf("%d %s", code, body)
	}
}

func TestAgentChecksReadiness(t *testing.T) {
	srv, st, ts, merger, task := mergeFixture(t)
	ctx := t.Context()
	url := ts.URL + "/api/v1/tasks/" + task.ID + "/merge/check"
	if code, _ := mergeRequest(t, http.MethodPost, url, `{}`); code != http.StatusBadRequest {
		t.Fatalf("nobody assigned: %d", code)
	}
	if err := st.UpsertAgent(ctx, &domain.Agent{ID: "claude", WorkspaceID: "ws_default", Name: "claude", Backend: "claude"}); err != nil {
		t.Fatal(err)
	}
	run := postJSON[domain.Run](t, url, map[string]any{"agentId": "claude"})
	if run.Branch != "home" || !strings.Contains(run.Prompt, "VERDICT: NOT READY") {
		t.Fatalf("run on %s: %s", run.Branch, run.Prompt)
	}
	finishRun(t, st, run.ID, domain.RunSucceeded, "先看一遍。\nREPORT: 缺少回归测试。\nVERDICT: NOT READY")
	check := srv.lastMergeCheck(ctx, task, "a1")
	if check == nil || check.Ready == nil || *check.Ready || check.Report != "缺少回归测试。" || check.Stale {
		t.Fatalf("check = %+v", check)
	}
	if check = srv.lastMergeCheck(ctx, task, "a2"); !check.Stale {
		t.Fatal("a check of an older commit counts as current")
	}
	if merger.merged != "" {
		t.Fatal("checking merged it")
	}
}
