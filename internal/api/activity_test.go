package api

import (
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestActivityPagination(t *testing.T) {
	ts := newTestServer(t)
	task := postJSON[domain.Task](t, ts.URL+"/api/v1/work/import", map[string]any{
		"provider": "github", "instance": "acme/api", "type": "issue", "id": "201",
		"title": "activity paging",
	})
	for _, body := range []string{"note one", "note two", "note three"} {
		postJSON[domain.TaskNote](t, ts.URL+"/api/v1/tasks/"+task.ID+"/notes", map[string]string{
			"body": body, "author": "alice",
		})
	}

	latest := getJSON[struct {
		Items   []taskActivityItem `json:"items"`
		Total   int                `json:"total"`
		Offset  int                `json:"offset"`
		HasMore bool               `json:"hasMore"`
	}](t, ts.URL+"/api/v1/tasks/"+task.ID+"/activity?limit=2")
	if latest.Total < 4 || len(latest.Items) != 2 || !latest.HasMore {
		t.Fatalf("latest page = %+v", latest)
	}

	oldest := getJSON[struct {
		Items   []taskActivityItem `json:"items"`
		HasMore bool               `json:"hasMore"`
	}](t, ts.URL+"/api/v1/tasks/"+task.ID+"/activity?limit=2&offset=0")
	if len(oldest.Items) != 2 || oldest.HasMore {
		t.Fatalf("oldest page = %+v", oldest)
	}
}

func TestActivityMilestonesSkipAgentOutput(t *testing.T) {
	ts, st, _ := newGroupTestServer(t)
	task := importTask(t, ts.URL, "202")
	run := postJSON[domain.Run](t, ts.URL+"/api/v1/tasks/"+task.ID+"/runs", map[string]any{"agentId": "claude"})
	for i := 0; i < 600; i++ {
		if _, err := st.AppendEvent(t.Context(), run.ID, "agent.message", map[string]any{"text": "chunk"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.AppendEvent(t.Context(), run.ID, domain.EventRunFinished, map[string]any{"status": "succeeded"}); err != nil {
		t.Fatal(err)
	}
	page := getJSON[struct {
		Items []taskActivityItem `json:"items"`
	}](t, ts.URL+"/api/v1/tasks/"+task.ID+"/activity?view=milestones&limit=50")
	var created, finished bool
	for _, item := range page.Items {
		switch item.Type {
		case "agent.message":
			t.Fatalf("milestones carry agent output: %+v", item)
		case domain.EventRunCreated:
			created = true
		case domain.EventRunFinished:
			finished = true
		}
	}
	if !created || !finished {
		t.Fatalf("milestones = %+v", page.Items)
	}
}

// A long answer is streamed in pieces and then recorded whole; the pieces
// must not push the steps before it out of the transcript.
func TestTranscriptKeepsStepsBeforeALongAnswer(t *testing.T) {
	ts, st, _ := newGroupTestServer(t)
	task := importTask(t, ts.URL, "203")
	run := postJSON[domain.Run](t, ts.URL+"/api/v1/tasks/"+task.ID+"/runs", map[string]any{"agentId": "claude"})
	add := func(typ string, payload map[string]any) {
		t.Helper()
		if _, err := st.AppendEvent(t.Context(), run.ID, typ, payload); err != nil {
			t.Fatal(err)
		}
	}
	add("tool.call", map[string]any{"name": "go test"})
	for range 200 {
		add("agent.message", map[string]any{"text": "x", "chunk": true})
	}
	add("agent.message.complete", map[string]any{"role": "assistant", "text": "done"})
	var kinds []string
	for _, block := range getJSON[struct {
		Items []transcriptBlock `json:"items"`
	}](t, ts.URL+"/api/v1/runs/"+run.ID+"/transcript").Items {
		kinds = append(kinds, block.Kind)
	}
	if strings.Join(kinds, " ") != "tool message" {
		t.Fatalf("transcript = %v", kinds)
	}
}
