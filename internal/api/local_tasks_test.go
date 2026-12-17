package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestLocalTaskCreateAndAssign(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	body := []byte(`{"workspaceId":"ws_default","title":"Local task","body":"do it","labels":["agent"]}`)
	resp, err := http.Post(ts.URL+"/api/v1/tasks", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create = %d", resp.StatusCode)
	}
	var task domain.Task
	if err := json.NewDecoder(resp.Body).Decode(&task); err != nil {
		t.Fatal(err)
	}
	if task.Provider != "local" || task.Origin != "local" {
		t.Fatalf("task = %+v", task)
	}
	req, _ := http.NewRequest(http.MethodPatch, ts.URL+"/api/v1/tasks/"+task.ID+"/member-assignee", bytes.NewReader([]byte(`{"memberId":"alice","login":"alice"}`)))
	req.Header.Set("Content-Type", "application/json")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("assign = %d", resp.StatusCode)
	}
	var updated domain.Task
	if err := json.NewDecoder(resp.Body).Decode(&updated); err != nil {
		t.Fatal(err)
	}
	if updated.AssigneeMemberID != "alice" || updated.Assignee != "alice" {
		t.Fatalf("updated = %+v", updated)
	}
	detail := getAt[struct {
		Task domain.Task `json:"task"`
	}](t, ts.URL+"/api/v1/tasks/"+task.ID)
	if detail.Task.AssigneeMemberID != "alice" {
		t.Fatalf("GET lost local member: %+v", detail.Task)
	}
	listResp, err := http.Get(ts.URL + "/api/v1/tasks?workspace=ws_default&unassigned=1")
	if err != nil {
		t.Fatal(err)
	}
	if listResp.StatusCode != http.StatusOK {
		t.Fatalf("unassigned list status = %d", listResp.StatusCode)
	}
	var unassigned struct {
		Items []domain.Task `json:"items"`
	}
	if err := json.NewDecoder(listResp.Body).Decode(&unassigned); err != nil {
		t.Fatal(err)
	}
	listResp.Body.Close()
	for _, item := range unassigned.Items {
		if item.ID == task.ID {
			t.Fatalf("locally assigned task listed as unassigned: %+v", item)
		}
	}
	// Replacing the local member with an agent and then unassigning must not
	// leave the old member ID behind.
	if err := st.UpsertAgent(t.Context(), &domain.Agent{ID: "agt_unassign", WorkspaceID: "ws_default", Name: "Agent"}); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{`{"agentId":"agt_unassign"}`, `{}`} {
		req, _ := http.NewRequest(http.MethodPatch, ts.URL+"/api/v1/tasks/"+task.ID+"/assignee", bytes.NewReader([]byte(body)))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			t.Fatalf("assign %s = %d", body, resp.StatusCode)
		}
		var response domain.Task
		if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
			resp.Body.Close()
			t.Fatal(err)
		}
		resp.Body.Close()
		if response.AssigneeMemberID != "" || response.Assignee != "" {
			t.Fatalf("assign %s response kept member %q login %q", body, response.AssigneeMemberID, response.Assignee)
		}
	}
	unassigned = getAt[struct {
		Items []domain.Task `json:"items"`
	}](t, ts.URL+"/api/v1/tasks?workspace=ws_default&unassigned=1")
	found := false
	for _, item := range unassigned.Items {
		if item.ID == task.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("unassigned task missing after clearing local member: %+v", unassigned.Items)
	}
}

func TestDeleteLocalTask(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx := t.Context()
	resp, err := http.Post(ts.URL+"/api/v1/tasks", "application/json", bytes.NewReader([]byte(`{"workspaceId":"ws_default","title":"Copied issue"}`)))
	if err != nil {
		t.Fatal(err)
	}
	var task domain.Task
	if err := json.NewDecoder(resp.Body).Decode(&task); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if err := st.AddTaskNote(ctx, &domain.TaskNote{TaskID: task.ID, Author: "lead", Body: "plan"}); err != nil {
		t.Fatal(err)
	}
	run := &domain.Run{ID: "run_del", TaskID: task.ID, AgentID: "codex", Prompt: "do it"}
	if err := st.CreateRun(ctx, run); err != nil {
		t.Fatal(err)
	}
	del := func(id string) int {
		req, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/v1/tasks/"+id, nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}

	// A queued run is work under way.
	if code := del(task.ID); code != http.StatusConflict {
		t.Fatalf("delete with a queued run = %d", code)
	}
	if ok, err := st.UpdateStatus(ctx, run.ID, domain.RunQueued, domain.RunSucceeded, "", ""); err != nil || !ok {
		t.Fatalf("finish run: %v %v", ok, err)
	}
	if code := del(task.ID); code != http.StatusNoContent {
		t.Fatalf("delete = %d", code)
	}
	if got, _ := st.GetTask(ctx, task.ID); got != nil {
		t.Fatalf("task still there: %+v", got)
	}
	if notes, _ := st.ListTaskNotes(ctx, task.ID); len(notes) != 0 {
		t.Fatalf("notes left: %+v", notes)
	}
	// The run stays in the history, unlinked.
	if kept, _ := st.GetRun(ctx, run.ID); kept == nil || kept.TaskID != "" {
		t.Fatalf("run = %+v", kept)
	}

	synced, err := st.EnsureTaskIn(ctx, "ws_default", domain.WorkRef{Provider: "github", Instance: "acme/api", Type: "issue", ID: "7"}, domain.Snapshot{Title: "synced"})
	if err != nil {
		t.Fatal(err)
	}
	if code := del(synced.ID); code != http.StatusBadRequest {
		t.Fatalf("delete synced = %d", code)
	}
}
