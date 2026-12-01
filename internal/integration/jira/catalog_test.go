package jira

import (
	"testing"

	"github.com/OpenSlash/tandemesh/internal/integration"
)

func TestCatalogOffersTheSite(t *testing.T) {
	a := &Adapter{}
	sites, err := a.ListWorkspaces(t.Context(), integration.Credential{BaseURL: "https://acme.atlassian.net/"})
	if err != nil || len(sites) != 1 || sites[0].Instance != "https://acme.atlassian.net" || sites[0].Name != "acme.atlassian.net" {
		t.Fatalf("sites = %+v, %v", sites, err)
	}
}
