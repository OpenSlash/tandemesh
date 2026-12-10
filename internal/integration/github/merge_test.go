package github

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func TestMergeStatus(t *testing.T) {
	pull := func(fields string) string {
		return `{"data":{"repository":{"mergeCommitAllowed":true,"squashMergeAllowed":true,"rebaseMergeAllowed":false,"pullRequest":{"id":"PR_1","state":"OPEN","headRefOid":"abc","baseRefName":"main",` + fields + `}}}}`
	}
	cases := map[string]struct {
		body string
		want integration.MergeStatus
	}{
		"ready": {
			pull(`"mergeable":"MERGEABLE","mergeStateStatus":"CLEAN","reviewDecision":"APPROVED","commits":{"nodes":[{"commit":{"statusCheckRollup":{"state":"SUCCESS","contexts":{"nodes":[{"name":"test","conclusion":"SUCCESS"}]}}}}]}`),
			integration.MergeStatus{State: "open", Merge: "clean", Checks: "passing", Review: "approved", FailedChecks: []string{}},
		},
		"draft without checks": {
			pull(`"isDraft":true,"mergeable":"MERGEABLE","mergeStateStatus":"DRAFT","reviewDecision":null,"commits":{"nodes":[{"commit":{"statusCheckRollup":null}}]}`),
			integration.MergeStatus{State: "draft", Merge: "clean", Checks: "none", FailedChecks: []string{}},
		},
		"failing and conflicting": {
			pull(`"mergeable":"CONFLICTING","mergeStateStatus":"DIRTY","reviewDecision":"CHANGES_REQUESTED","commits":{"nodes":[{"commit":{"statusCheckRollup":{"state":"FAILURE","contexts":{"nodes":[{"name":"test","conclusion":"FAILURE"},{"context":"deploy","state":"ERROR"},{"name":"lint","conclusion":"SUCCESS"}]}}}}]}`),
			integration.MergeStatus{State: "open", Merge: "conflict", Checks: "failing", Review: "changes_requested", FailedChecks: []string{"test", "deploy"}},
		},
		"checks may not be read": {
			strings.TrimSuffix(pull(`"mergeable":"UNKNOWN","mergeStateStatus":"BLOCKED","commits":{"nodes":[{"commit":{"statusCheckRollup":null}}]}`), "}") + `,"errors":[{"message":"Resource not accessible"}]}`,
			integration.MergeStatus{State: "open", Merge: "blocked", Checks: "unknown", FailedChecks: []string{}},
		},
	}
	for name, tc := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/graphql" {
				t.Errorf("path = %s", r.URL.Path)
			}
			_, _ = io.WriteString(w, tc.body)
		}))
		a := &Adapter{HTTPClient: srv.Client(), BaseURL: srv.URL}
		got, err := a.MergeStatus(t.Context(), integration.Credential{AccessToken: "tok"}, "acme/api", 7)
		srv.Close()
		tc.want.HeadSHA, tc.want.Base, tc.want.Methods = "abc", "main", []string{"merge", "squash"}
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %+v, %v\nwant %+v", name, got, err, tc.want)
		}
	}
}

func TestMerge(t *testing.T) {
	refuse := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/repos/acme/api/pulls/7/merge" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if refuse {
			w.WriteHeader(http.StatusMethodNotAllowed)
			_, _ = io.WriteString(w, `{"message":"At least 1 approving review is required"}`)
			return
		}
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["sha"] != "abc" || body["merge_method"] != "squash" {
			t.Errorf("body = %v", body)
		}
	}))
	defer srv.Close()
	a := &Adapter{HTTPClient: srv.Client(), BaseURL: srv.URL}
	cred := integration.Credential{AccessToken: "tok"}
	if err := a.Merge(t.Context(), cred, "acme/api", 7, "abc", "squash"); err != nil {
		t.Fatal(err)
	}
	refuse = true
	if err := a.Merge(t.Context(), cred, "acme/api", 7, "abc", "squash"); err == nil || !strings.Contains(err.Error(), "approving review") {
		t.Fatalf("err = %v", err)
	}
}

func TestGraphQLURL(t *testing.T) {
	for base, want := range map[string]string{
		"":                             "https://api.github.com/graphql",
		"https://ghe.acme.test/api/v3": "https://ghe.acme.test/api/graphql",
	} {
		if got := (&Adapter{}).graphqlURL(integration.Credential{BaseURL: base}); got != want {
			t.Errorf("%q: %s", base, got)
		}
	}
}
