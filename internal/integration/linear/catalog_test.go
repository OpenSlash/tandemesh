package linear

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/integration"
)

func TestCatalogListsTeamsByKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if strings.Contains(string(raw), "organization") {
			_, _ = w.Write([]byte(`{"data":{"organization":{"name":"Acme","urlKey":"acme"}}}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":{"teams":{"nodes":[{"key":"ENG","name":"Engineering"}]}}}`))
	}))
	defer srv.Close()
	a := &Adapter{BaseURL: srv.URL}
	cred := integration.Credential{AccessToken: "tok"}
	orgs, err := a.ListWorkspaces(t.Context(), cred)
	if err != nil || len(orgs) != 1 || orgs[0].ID != "acme" || orgs[0].Instance != "" {
		t.Fatalf("orgs = %+v, %v", orgs, err)
	}
	teams, err := a.ListProjects(t.Context(), cred, "acme")
	if err != nil || len(teams) != 1 || teams[0].Instance != "ENG" {
		t.Fatalf("teams = %+v, %v", teams, err)
	}
}

func TestListAssignedKeepsBoundTeam(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"viewer":{"assignedIssues":{"nodes":[
			{"id":"1","identifier":"ENG-1","title":"a","team":{"key":"ENG"}},
			{"id":"2","identifier":"OPS-1","title":"b","team":{"key":"OPS"}}]}}}}`))
	}))
	defer srv.Close()
	a := &Adapter{BaseURL: srv.URL}
	items, err := a.ListAssigned(t.Context(), integration.Credential{AccessToken: "tok"}, integration.ListOptions{Instance: "ENG"})
	if err != nil || len(items) != 1 || items[0].Ref.Instance != "ENG" || items[0].Ref.ID != "ENG-1" {
		t.Fatalf("items = %+v, %v", items, err)
	}
}
