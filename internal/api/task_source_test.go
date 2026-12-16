package api

import (
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestTaskDetailNamesSourceProject(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx := t.Context()
	if err := st.CreateWorkspace(ctx, &domain.Workspace{ID: "ws_local", Name: "Local Project", Slug: "local"}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertBinding(ctx, &domain.ResourceBinding{
		ID: "bnd_1", ConnectionID: "conn_1", Provider: "github",
		ExternalID: "acme/api", Name: "Acme API", Kind: "repo", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name      string
		workspace string
		ref       domain.WorkRef
		want      string
	}{
		{
			name:      "binding name",
			workspace: "ws_default",
			ref:       domain.WorkRef{Provider: "github", Instance: "acme/api", Type: "issue", ID: "7"},
			want:      "Acme API",
		},
		{
			name:      "local workspace name",
			workspace: "ws_local",
			ref:       domain.WorkRef{Provider: "local", Instance: "ws_local", Type: "task", ID: "tsk_1"},
			want:      "Local Project",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			task, err := st.EnsureTaskIn(ctx, tc.workspace, tc.ref, domain.Snapshot{Title: "Project name"})
			if err != nil || task == nil {
				t.Fatalf("ensure task: %+v %v", task, err)
			}
			detail := getAt[struct {
				Task domain.Task `json:"task"`
			}](t, ts.URL+"/api/v1/tasks/"+task.ID)
			if detail.Task.InstanceName != tc.want {
				t.Fatalf("instanceName = %q, want %q", detail.Task.InstanceName, tc.want)
			}
			list := getAt[struct {
				Items []domain.Task `json:"items"`
			}](t, ts.URL+"/api/v1/tasks?workspace="+tc.workspace)
			found := false
			for _, item := range list.Items {
				if item.ID == task.ID {
					found = true
					if item.InstanceName != tc.want {
						t.Fatalf("list instanceName = %q, want %q", item.InstanceName, tc.want)
					}
				}
			}
			if !found {
				t.Fatalf("task %s missing from list", task.ID)
			}
		})
	}
}
