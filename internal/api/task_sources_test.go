package api

import (
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/store"
)

// Tasks list the projects they come from, named by their bindings, and the
// task list filters to one of them.
func TestTaskSourcesListProjectsAndFilter(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx := t.Context()
	if err := st.UpsertBinding(ctx, &domain.ResourceBinding{ID: "bind_a", WorkspaceID: "ws_default", ConnectionID: "conn", Provider: "plane", ExternalID: "acme/pa", Name: "Alpha", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct{ instance, id string }{{"acme/pa", "1"}, {"acme/pa", "2"}, {"acme/pb", "3"}} {
		if _, err := st.EnsureTaskIn(ctx, "ws_default", domain.WorkRef{Provider: "plane", Instance: item.instance, Type: "issue", ID: item.id}, domain.Snapshot{Title: item.id}); err != nil {
			t.Fatal(err)
		}
	}
	sources := getAt[struct {
		Items []struct {
			Provider, Instance, Name string
			Count                    int
		} `json:"items"`
	}](t, ts.URL+"/api/v1/tasks/sources?workspace=ws_default")
	got := map[string]string{}
	for _, item := range sources.Items {
		got[item.Instance] = item.Name
		if item.Instance == "acme/pa" && item.Count != 2 {
			t.Fatalf("acme/pa count = %d", item.Count)
		}
	}
	if got["acme/pa"] != "Alpha" || got["acme/pb"] != "acme/pb" {
		t.Fatalf("sources = %+v", sources.Items)
	}
	page := getAt[struct {
		Items []domain.Task `json:"items"`
	}](t, ts.URL+"/api/v1/tasks?workspace=ws_default&provider=plane&instance=acme/pb")
	if len(page.Items) != 1 || page.Items[0].WorkID != "3" {
		t.Fatalf("filtered = %+v", page.Items)
	}
}

// Unassigned means no one has the task, on the platform or in Tandemesh, and
// a task assigned to an agent or group is found by that agent or group.
func TestTaskAssigneeFilters(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx := t.Context()
	ensure := func(id, assignee string) *domain.Task {
		task, err := st.EnsureTaskIn(ctx, "ws_default", domain.WorkRef{Provider: "plane", Instance: "acme/p", Type: "issue", ID: id}, domain.Snapshot{Title: id, Assignee: assignee})
		if err != nil {
			t.Fatal(err)
		}
		return task
	}
	ensure("nobody", "")
	ensure("platform", "jo")
	agent := ensure("agent", "")
	group := ensure("group", "")
	if err := st.SetTaskAssignee(ctx, agent.ID, "agt_1", store.AssignedBy{}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetTaskAssigneeGroup(ctx, group.ID, "grp_1", store.AssignedBy{}); err != nil {
		t.Fatal(err)
	}
	ids := func(query string) []string {
		page := getAt[struct {
			Items []domain.Task `json:"items"`
		}](t, ts.URL+"/api/v1/tasks?workspace=ws_default&"+query)
		var out []string
		for _, item := range page.Items {
			out = append(out, item.WorkID)
		}
		return out
	}
	for query, want := range map[string]string{"unassigned=1": "nobody", "assigneeAgent=agt_1": "agent", "assigneeGroup=grp_1": "group"} {
		if got := ids(query); len(got) != 1 || got[0] != want {
			t.Fatalf("%s = %v, want [%s]", query, got, want)
		}
	}
}
