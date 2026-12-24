package api

import (
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestIssueRepo(t *testing.T) {
	_, st, srv := newGroupTestServer(t)
	for _, tc := range []struct{ name, provider, instance, url, want string }{
		{"github", "github", "acme/api", "https://github.com/acme/api/issues/1", "acme/api"},
		{"no address", "github", "acme/api", "", "acme/api"},
		{"own gitlab", "gitlab", "acme/sub/api", "https://git.example.com/acme/sub/api/-/issues/1", "https://git.example.com/acme/sub/api.git"},
		{"not a code host", "jira", "ACME", "https://acme.example.com/browse/ACME-1", ""},
		{"local", "local", "", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			task := &domain.Task{WorkspaceID: "ws_default", Provider: tc.provider, Instance: tc.instance, URL: tc.url}
			if got := srv.issueRepo(t.Context(), task); got != tc.want {
				t.Fatalf("repo = %q, want %q", got, tc.want)
			}
		})
	}
	if _, err := st.SetWorkspaceWorkdir(t.Context(), "ws_default", "/srv/project"); err != nil {
		t.Fatal(err)
	}
	if got := srv.issueRepo(t.Context(), &domain.Task{WorkspaceID: "ws_default", Provider: "github", Instance: "acme/api"}); got != "" {
		t.Fatalf("the workspace's folder is not used: %q", got)
	}
}

func TestIssueStartedWithoutARepoUsesItsOwn(t *testing.T) {
	ts, _, _ := newGroupTestServer(t)
	task := importTask(t, ts.URL, "801")
	run := postJSON[domain.Run](t, ts.URL+"/api/v1/tasks/"+task.ID+"/runs", map[string]any{"agentId": "codex", "repo": ""})
	if run.Repo != "acme/api" {
		t.Fatalf("run repo = %q", run.Repo)
	}
	group := groupWithMembers(t, ts.URL, [2]string{"claude", "lead"}, [2]string{"codex", "implementer"})
	other := importTask(t, ts.URL, "802")
	gr := postJSON[domain.GroupRun](t, ts.URL+"/api/v1/tasks/"+other.ID+"/group-runs", map[string]any{"groupId": group.ID})
	if gr.Repo != "acme/api" {
		t.Fatalf("group run repo = %q", gr.Repo)
	}
}
