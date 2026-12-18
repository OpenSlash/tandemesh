package api

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func deleteStatus(t *testing.T, target string) int {
	t.Helper()
	req, err := http.NewRequest(http.MethodDelete, target, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

// A workspace is stopped before it can be deleted, and deleting it takes its
// name as confirmation; the default workspace is never stopped.
func TestWorkspaceStopRestoreAndDelete(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	base := ts.URL + "/api/v1/workspaces"
	ws := postJSON[domain.Workspace](t, base, map[string]any{"name": "Old project"})
	kept := mustTask(t, st, "1", "in the default workspace")

	if code := postStatus(t, base+"/ws_default/disable", map[string]any{}); code != http.StatusConflict {
		t.Fatalf("stopping the default = %d, want 409", code)
	}
	if code := deleteStatus(t, base+"/"+ws.ID+"?confirm="+url.QueryEscape(ws.Name)); code != http.StatusConflict {
		t.Fatalf("deleting an open workspace = %d, want 409", code)
	}
	if code := postStatus(t, base+"/"+ws.ID+"/disable", map[string]any{}); code != http.StatusOK {
		t.Fatalf("stop = %d", code)
	}
	listed := func(query string) bool {
		got := getAt[struct {
			Items []domain.Workspace `json:"items"`
		}](t, base+query)
		for _, item := range got.Items {
			if item.ID == ws.ID {
				return true
			}
		}
		return false
	}
	if listed("") || !listed("?disabled=1") {
		t.Fatal("a stopped workspace should be listed only among the stopped")
	}
	contents := getAt[map[string]int](t, base+"/"+ws.ID+"/contents")
	if _, ok := contents["tasks"]; !ok {
		t.Fatalf("contents = %+v", contents)
	}
	if code := deleteStatus(t, base+"/"+ws.ID+"?confirm=wrong"); code != http.StatusBadRequest {
		t.Fatalf("delete without the name = %d, want 400", code)
	}
	if code := deleteStatus(t, base+"/"+ws.ID+"?confirm="+url.QueryEscape(ws.Name)); code != http.StatusNoContent {
		t.Fatalf("delete = %d, want 204", code)
	}
	if got, _ := st.GetWorkspace(t.Context(), ws.ID); got != nil {
		t.Fatal("the workspace is still there")
	}
	// A task in another workspace is untouched.
	if task, _ := st.GetTask(t.Context(), kept.ID); task == nil {
		t.Fatal("a task of the default workspace went with it")
	}
}
