package github

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/integration"
)

func TestCatalogGroupsReposByOwner(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/user/repos" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`[{"full_name":"acme/api","name":"api","owner":{"login":"acme"}},
			{"full_name":"bob/dots","name":"dots","owner":{"login":"bob"}},
			{"full_name":"acme/web","name":"web","owner":{"login":"acme"}}]`))
	}))
	defer srv.Close()
	a := &Adapter{BaseURL: srv.URL}
	cred := integration.Credential{AccessToken: "tok"}
	owners, err := a.ListWorkspaces(t.Context(), cred)
	if err != nil || len(owners) != 2 || owners[0].ID != "acme" || owners[0].Instance != "" {
		t.Fatalf("owners = %+v, %v", owners, err)
	}
	repos, err := a.ListProjects(t.Context(), cred, "acme")
	if err != nil || len(repos) != 2 || repos[0].Instance != "acme/api" || repos[1].Instance != "acme/web" {
		t.Fatalf("repos = %+v, %v", repos, err)
	}
}

func TestCatalogFallsBackToInstallationRepos(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/user/repos":
			w.WriteHeader(http.StatusForbidden)
		case "/installation/repositories":
			_, _ = w.Write([]byte(`{"repositories":[{"full_name":"acme/api","name":"api","owner":{"login":"acme"}}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	a := &Adapter{BaseURL: srv.URL}
	repos, err := a.ListProjects(t.Context(), integration.Credential{AccessToken: "inst"}, "acme")
	if err != nil || len(repos) != 1 || repos[0].Instance != "acme/api" {
		t.Fatalf("repos = %+v, %v", repos, err)
	}
}
