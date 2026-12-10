package gitlab

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func TestMergeStatusReadsAMergeRequest(t *testing.T) {
	for name, tc := range map[string]struct{ body, state, merge, checks, review string }{
		"ready":    {`{"state":"opened","sha":"abc","target_branch":"main","detailed_merge_status":"mergeable","head_pipeline":{"status":"success"}}`, "open", "clean", "passing", ""},
		"draft":    {`{"state":"opened","draft":true,"detailed_merge_status":"draft_status"}`, "draft", "clean", "none", ""},
		"review":   {`{"state":"opened","detailed_merge_status":"not_approved","head_pipeline":{"status":"running"}}`, "open", "blocked", "pending", "review_required"},
		"conflict": {`{"state":"opened","has_conflicts":true,"detailed_merge_status":"unchecked","head_pipeline":{"status":"failed"}}`, "open", "conflict", "failing", ""},
		"merged":   {`{"state":"merged","detailed_merge_status":"not_open"}`, "merged", "blocked", "none", ""},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/v4/projects/acme/api/merge_requests/7" {
				t.Errorf("path = %s", r.URL.Path)
			}
			_, _ = io.WriteString(w, tc.body)
		}))
		a := &Adapter{HTTPClient: srv.Client(), BaseURL: srv.URL}
		got, err := a.MergeStatus(t.Context(), integration.Credential{AccessToken: "tok"}, "acme/api", 7)
		srv.Close()
		if err != nil || got.State != tc.state || got.Merge != tc.merge || got.Checks != tc.checks || got.Review != tc.review {
			t.Errorf("%s: got %+v, %v", name, got, err)
		}
	}
}

func TestMergeRequestIsMadeReadyAndMerged(t *testing.T) {
	var wrote []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			body["path"] = r.URL.Path
			wrote = append(wrote, body)
		}
		_, _ = io.WriteString(w, `{"state":"opened","draft":true,"title":"Draft: fix paging"}`)
	}))
	defer srv.Close()
	a := &Adapter{HTTPClient: srv.Client(), BaseURL: srv.URL}
	cred := integration.Credential{AccessToken: "tok"}
	if err := a.MarkReady(t.Context(), cred, "acme/api", 7); err != nil {
		t.Fatal(err)
	}
	if err := a.Merge(t.Context(), cred, "acme/api", 7, "abc", "squash"); err != nil {
		t.Fatal(err)
	}
	if len(wrote) != 2 || wrote[0]["title"] != "fix paging" || wrote[1]["sha"] != "abc" || wrote[1]["squash"] != true || wrote[1]["path"] != "/api/v4/projects/acme/api/merge_requests/7/merge" {
		t.Fatalf("wrote %v", wrote)
	}
}
