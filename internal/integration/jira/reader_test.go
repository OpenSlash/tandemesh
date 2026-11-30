package jira

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/integration"
)

func TestListAssignedFallsBackToCredentialBaseURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/api/2/search" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"issues":[{"key":"ENG-1","fields":{"summary":"Fix"}}]}`))
	}))
	defer srv.Close()
	a := &Adapter{HTTPClient: srv.Client()}
	items, err := a.ListAssigned(t.Context(), integration.Credential{AccessToken: "tok", BaseURL: srv.URL}, integration.ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Ref.ID != "ENG-1" {
		t.Fatalf("items = %+v", items)
	}
}
