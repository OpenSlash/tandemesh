package gitlab

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/integration"
)

func TestCatalogListsNamespaceProjects(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.EscapedPath() {
		case "/api/v4/namespaces":
			_, _ = w.Write([]byte(`[{"name":"bob","full_path":"bob"},{"name":"Platform","full_path":"acme/platform"}]`))
		case "/api/v4/groups/acme%2Fplatform/projects":
			if r.URL.Query().Get("include_subgroups") != "true" {
				t.Errorf("subgroups not included: %s", r.URL)
			}
			_, _ = w.Write([]byte(`[{"name":"api","path_with_namespace":"acme/platform/api"}]`))
		case "/api/v4/groups/bob/projects":
			http.NotFound(w, r)
		case "/api/v4/users/bob/projects":
			_, _ = w.Write([]byte(`[{"name":"dots","path_with_namespace":"bob/dots"}]`))
		default:
			t.Errorf("unexpected %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	a := &Adapter{BaseURL: srv.URL}
	cred := integration.Credential{AccessToken: "tok"}
	spaces, err := a.ListWorkspaces(t.Context(), cred)
	if err != nil || len(spaces) != 2 || spaces[1].ID != "acme/platform" || spaces[1].Instance != "" {
		t.Fatalf("namespaces = %+v, %v", spaces, err)
	}
	group, err := a.ListProjects(t.Context(), cred, "acme/platform")
	if err != nil || len(group) != 1 || group[0].Instance != "acme/platform/api" {
		t.Fatalf("group projects = %+v, %v", group, err)
	}
	user, err := a.ListProjects(t.Context(), cred, "bob")
	if err != nil || len(user) != 1 || user[0].Instance != "bob/dots" {
		t.Fatalf("user projects = %+v, %v", user, err)
	}
}

func TestListAssignedScopesToBoundProject(t *testing.T) {
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.EscapedPath()
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()
	a := &Adapter{BaseURL: srv.URL}
	if _, err := a.ListAssigned(t.Context(), integration.Credential{AccessToken: "tok"}, integration.ListOptions{Instance: "acme/api"}); err != nil {
		t.Fatal(err)
	}
	if path != "/api/v4/projects/acme%2Fapi/issues" {
		t.Fatalf("path = %s", path)
	}
}
