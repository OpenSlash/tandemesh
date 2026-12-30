package jira

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

type answer func(*http.Request) (int, string)

func (f answer) RoundTrip(r *http.Request) (*http.Response, error) {
	status, body := f(r)
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

func TestOAuthGoesThroughAtlassianAPI(t *testing.T) {
	var asked []string
	a := &Adapter{HTTPClient: &http.Client{Transport: answer(func(r *http.Request) (int, string) {
		asked = append(asked, r.Method+" "+r.URL.String())
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		if strings.HasSuffix(r.URL.Path, "/accessible-resources") {
			return 200, `[{"id":"other","url":"https://other.atlassian.net"},{"id":"cloud-1","url":"https://acme.atlassian.net"}]`
		}
		return 200, `{"issues":[{"key":"ENG-1","fields":{"summary":"Fix"}}],"id":"9"}`
	})}}
	cred := integration.Credential{BaseURL: "https://acme.atlassian.net", Account: "sam@acme.example", AccessToken: "tok", Fields: map[string]string{"auth": "oauth"}}
	items, err := a.SearchIssues(t.Context(), cred, "https://acme.atlassian.net", "project = ENG", 5)
	if err != nil {
		t.Fatal(err)
	}
	// Links and keys stay on the site people open.
	if items[0].Ref.Instance != "https://acme.atlassian.net" || items[0].Ref.URL != "https://acme.atlassian.net/browse/ENG-1" {
		t.Fatalf("ref = %+v", items[0].Ref)
	}
	if _, err := a.Comment(t.Context(), domain.WorkRef{Instance: "https://acme.atlassian.net", ID: "ENG-1"}, cred, "done"); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 3 || asked[0] != "GET https://api.atlassian.com/oauth/token/accessible-resources" ||
		!strings.HasPrefix(asked[1], "GET https://api.atlassian.com/ex/jira/cloud-1/rest/api/2/search/jql?") ||
		asked[2] != "POST https://api.atlassian.com/ex/jira/cloud-1/rest/api/2/issue/ENG-1/comment" {
		t.Fatalf("asked = %q", asked)
	}
}

func TestOAuthTokenStaysWithGrantedSites(t *testing.T) {
	a := &Adapter{HTTPClient: &http.Client{Transport: answer(func(r *http.Request) (int, string) {
		if r.URL.Host != "api.atlassian.com" {
			t.Errorf("token sent to %s", r.URL.Host)
		}
		return 200, `[{"id":"cloud-1","url":"https://acme.atlassian.net"}]`
	})}}
	cred := integration.Credential{BaseURL: "https://evil.example", AccessToken: "tok", Fields: map[string]string{"auth": "oauth"}}
	err := a.Probe(t.Context(), cred)
	if err == nil || !strings.Contains(err.Error(), "only to: https://acme.atlassian.net") {
		t.Fatalf("err = %v", err)
	}
}
