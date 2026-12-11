package github

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func TestListPullRequests(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/acme/api/pulls" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`[{"number":7,"html_url":"https://github.test/acme/api/pull/7","title":"fix ENG-42","body":"body","state":"open","draft":true,"merged_at":null,"labels":[{"name":"deploy"}],"base":{"ref":"main"},"head":{"ref":"eng-42","sha":"abc","repo":{"full_name":"acme/api"}},"user":{"login":"alice"}},
			{"number":6,"state":"closed","closed_at":"2026-01-02T03:04:05Z","merged_at":null}]`))
	}))
	defer srv.Close()
	a := &Adapter{HTTPClient: srv.Client(), BaseURL: srv.URL}
	pulls, err := a.ListPullRequests(t.Context(), integration.Credential{AccessToken: "tok"}, "acme/api")
	if err != nil {
		t.Fatal(err)
	}
	if len(pulls) != 2 || !pulls[0].ClosedAt.IsZero() || pulls[1].ClosedAt.Year() != 2026 || pulls[0].Number != 7 || pulls[0].Branch != "eng-42" || pulls[0].Author != "alice" {
		t.Fatalf("pulls = %+v", pulls)
	}
	if p := pulls[0]; p.HeadSHA != "abc" || p.HeadRepo != "acme/api" || p.Base != "main" || !p.Draft || !p.MergedAt.IsZero() || len(p.Labels) != 1 {
		t.Fatalf("pull = %+v", p)
	}
}
