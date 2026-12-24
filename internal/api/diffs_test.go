package api

import (
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/hub"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestDiffStat(t *testing.T) {
	cases := []struct {
		name string
		diff string
		want domain.DiffStat
	}{
		{"empty", "", domain.DiffStat{}},
		{"one file", "diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -1,2 +1,2 @@\n ctx\n-old\n+new\n+more\n",
			domain.DiffStat{Files: 1, Additions: 2, Deletions: 1}},
		// A removed line that starts with "--" is a change, not a header.
		{"removed dashes", "diff --git a/x.sql b/x.sql\n--- a/x.sql\n+++ b/x.sql\n@@ -1 +0,0 @@\n--- a comment\n",
			domain.DiffStat{Files: 1, Deletions: 1}},
		{"two files", "diff --git a/a b/a\n--- a/a\n+++ b/a\n@@ -0,0 +1 @@\n+x\ndiff --git a/b b/b\n--- a/b\n+++ b/b\n@@ -1 +0,0 @@\n-y\n",
			domain.DiffStat{Files: 2, Additions: 1, Deletions: 1}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := diffStat(c.diff); got != c.want {
				t.Fatalf("diffStat = %+v, want %+v", got, c.want)
			}
		})
	}
}

// A task's runs say how much code each changed, so the activity can show it
// without loading every diff; a run without a diff says nothing.
func TestTaskRunsCarryTheirDiffStat(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	task := mustTask(t, st, "d", "Task D")
	changed := postJSON[domain.Run](t, ts.URL+"/api/v1/tasks/"+task.ID+"/runs", map[string]any{"agentId": "claude"})
	finishRun(t, st, changed.ID, domain.RunSucceeded, "done")
	quiet := postJSON[domain.Run](t, ts.URL+"/api/v1/tasks/"+task.ID+"/runs", map[string]any{"agentId": "claude"})
	if _, err := st.AppendEvent(t.Context(), changed.ID, "workspace.diff", map[string]any{
		"diff": "diff --git a/a b/a\n--- a/a\n+++ b/a\n@@ -1 +1 @@\n-x\n+y\n",
	}); err != nil {
		t.Fatal(err)
	}
	got := getAt[struct {
		Runs []domain.Run `json:"runs"`
	}](t, ts.URL+"/api/v1/tasks/"+task.ID)
	stats := map[string]*domain.DiffStat{}
	for _, run := range got.Runs {
		stats[run.ID] = run.DiffStat
	}
	if s := stats[changed.ID]; s == nil || *s != (domain.DiffStat{Files: 1, Additions: 1, Deletions: 1}) {
		t.Fatalf("changed run stat = %+v", s)
	}
	if s, ok := stats[quiet.ID]; !ok || s != nil {
		t.Fatalf("quiet run stat = %+v (listed %v)", s, ok)
	}
}

// An image only the platform's users can open reaches the agent as a pointer
// to the original task, not as a link it cannot fetch.
func TestTaskPromptPointsAtPlatformImages(t *testing.T) {
	_, st := newTestServerWithStore(t)
	task := mustTask(t, st, "img", "Broken chart")
	task.Body = "Looks wrong:\n![image](asset:7f0c)\n![image](https://cdn.example.com/a.png)"
	srv := New(config.Config{}, st, nil, hub.New(), testRegistry(), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	prompt, err := srv.taskPrompt(t.Context(), task, "")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(prompt, "asset:") || !strings.Contains(prompt, "[image: see the original task]") {
		t.Fatalf("prompt = %q", prompt)
	}
	if !strings.Contains(prompt, "https://cdn.example.com/a.png") {
		t.Fatalf("a public image was dropped: %q", prompt)
	}
}

func TestRunDiffIsTheLastReported(t *testing.T) {
	f := newGuestFixture(t, "")
	if err := f.st.CreateRun(t.Context(), &domain.Run{ID: "run_1", WorkspaceID: "ws_default", Status: domain.RunQueued}); err != nil {
		t.Fatal(err)
	}
	add := func(typ string, payload map[string]any) {
		if _, err := f.st.AppendEvent(t.Context(), "run_1", typ, payload); err != nil {
			t.Fatal(err)
		}
	}
	add("workspace.diff", map[string]any{"diff": "first"})
	add("workspace.diff", map[string]any{"diff": "second"})
	for range 201 {
		add("agent.message", map[string]any{"text": "x"})
	}
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/runs/run_1/diff", nil))
	if !strings.Contains(rec.Body.String(), `"diff":"second"`) {
		t.Fatalf("diff: %d %s", rec.Code, rec.Body)
	}
}
