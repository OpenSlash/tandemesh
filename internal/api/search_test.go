package api

import (
	"slices"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestSearch(t *testing.T) {
	ts := newTestServer(t)

	postJSON[domain.Task](t, ts.URL+"/api/v1/work/import", map[string]any{
		"provider": "github", "instance": "acme/api", "type": "issue", "id": "101",
		"title": "searchme deploy fix",
	})
	postJSON[domain.Group](t, ts.URL+"/api/v1/groups", map[string]string{
		"workspaceId": "ws_default", "name": "searchme crew",
	})

	result := getJSON[struct {
		Tasks  []domain.Task  `json:"tasks"`
		Groups []domain.Group `json:"groups"`
	}](t, ts.URL+"/api/v1/search?q=searchme&workspace=ws_default")
	if len(result.Tasks) != 1 || len(result.Groups) != 1 {
		t.Fatalf("results = %+v", result)
	}
	if result.Tasks[0].WorkID != "101" || result.Groups[0].Name != "searchme crew" {
		t.Fatalf("unexpected results = %+v", result)
	}

	empty := getJSON[struct {
		Tasks  []domain.Task  `json:"tasks"`
		Groups []domain.Group `json:"groups"`
	}](t, ts.URL+"/api/v1/search?q=nomatch&workspace=ws_default")
	if len(empty.Tasks) != 0 || len(empty.Groups) != 0 {
		t.Fatalf("expected no results, got %+v", empty)
	}
}

func TestSearchEveryWorkspace(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx := t.Context()
	if err := st.CreateWorkspace(ctx, &domain.Workspace{ID: "ws_two", Name: "Two", Slug: "two"}); err != nil {
		t.Fatal(err)
	}
	postJSON[domain.Agent](t, ts.URL+"/api/v1/agents", map[string]any{"workspaceId": "ws_two", "name": "Findme agent", "backend": "claude"})
	for _, err := range []error{
		st.CreateGroup(ctx, &domain.Group{ID: "grp_f", WorkspaceID: "ws_two", Name: "findme group"}),
		st.UpsertAutomation(ctx, &domain.Automation{ID: "auto_f", WorkspaceID: "ws_two", Name: "findme nightly", Schedule: "0 0 * * *"}),
		st.UpsertAssignmentRule(ctx, &domain.AssignmentRule{ID: "rule_f", WorkspaceID: "ws_two", Name: "findme rule"}),
		st.CreateConversation(ctx, &domain.Conversation{ID: "conv_f", WorkspaceID: "ws_two", Title: "findme chat"}),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	count := func(workspace string) []int {
		got := getJSON[searchResults](t, ts.URL+"/api/v1/search?q=FINDME&workspace="+workspace)
		return []int{len(got.Agents), len(got.Groups), len(got.Automations), len(got.Rules), len(got.Conversations)}
	}
	if got := count("all"); !slices.Equal(got, []int{1, 1, 1, 1, 1}) {
		t.Fatalf("all workspaces: %v", got)
	}
	if got := count("ws_default"); !slices.Equal(got, []int{0, 0, 0, 0, 0}) {
		t.Fatalf("another workspace: %v", got)
	}
}

func TestSearchPutsTitlesFirst(t *testing.T) {
	ts := newTestServer(t)
	for _, task := range []map[string]any{
		{"id": "1", "title": "findme in the title"},
		{"id": "2", "title": "Other", "body": "findme in the text"},
	} {
		task["provider"], task["instance"], task["type"] = "github", "acme/api", "issue"
		postJSON[domain.Task](t, ts.URL+"/api/v1/work/import", task)
	}
	got := getJSON[searchResults](t, ts.URL+"/api/v1/search?q=findme").Tasks
	if len(got) != 2 || got[0].WorkID != "1" {
		t.Fatalf("tasks = %+v", got)
	}
}
