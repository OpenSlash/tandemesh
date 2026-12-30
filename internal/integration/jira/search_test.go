package jira

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// cloudSearch answers as Jira Cloud does: the old search is gone, pages
// follow a token, and a page may be shorter than asked for.
func cloudSearch(t *testing.T, total, shortest int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/api/2/search/jql" {
			w.WriteHeader(http.StatusGone)
			_, _ = w.Write([]byte(`{"errorMessages":["The requested API has been removed."]}`))
			return
		}
		start, _ := strconv.Atoi(r.URL.Query().Get("nextPageToken"))
		size, _ := strconv.Atoi(r.URL.Query().Get("maxResults"))
		end := min(start+min(size, shortest), total)
		issues := []map[string]any{}
		for i := start; i < end; i++ {
			issues = append(issues, map[string]any{"key": fmt.Sprintf("ENG-%d", i), "fields": map[string]any{"summary": "Fix"}})
		}
		out := map[string]any{"issues": issues, "isLast": end == total}
		if end < total {
			out["nextPageToken"] = strconv.Itoa(end)
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestSearchFollowsPageTokens(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		total, shortest       int
		startAt, limit        int
		wantFirst, wantLength int
	}{
		{"first page", 30, 100, 0, 10, 0, 10},
		{"short pages are not the end", 30, 4, 0, 10, 0, 10},
		{"skips to the start", 250, 100, 120, 100, 120, 100},
		{"skips over short pages", 30, 7, 10, 5, 10, 5},
		{"rest is shorter than the limit", 12, 100, 10, 10, 10, 2},
		{"start past the end", 5, 100, 10, 10, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := cloudSearch(t, tc.total, tc.shortest)
			a := &Adapter{HTTPClient: srv.Client()}
			items, err := a.SearchIssuesPage(t.Context(), integration.Credential{AccessToken: "tok"}, srv.URL, "project = ENG", tc.startAt, tc.limit)
			if err != nil {
				t.Fatal(err)
			}
			if len(items) != tc.wantLength {
				t.Fatalf("got %d issues, want %d", len(items), tc.wantLength)
			}
			for i, item := range items {
				if want := fmt.Sprintf("ENG-%d", tc.wantFirst+i); item.Ref.ID != want {
					t.Fatalf("issue %d = %s, want %s", i, item.Ref.ID, want)
				}
			}
		})
	}
}

func TestSearchReportsWhatJiraSays(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"errorMessages":["Unbounded JQL queries are not allowed here."]}`))
	}))
	defer srv.Close()
	a := &Adapter{HTTPClient: srv.Client()}
	_, err := a.SearchIssues(t.Context(), integration.Credential{AccessToken: "tok"}, srv.URL, "ORDER BY created", 10)
	if err == nil || !strings.Contains(err.Error(), "Unbounded JQL") {
		t.Fatalf("err = %v", err)
	}
}

func TestListAssignedReadsDescriptionAndCustomFields(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked := strings.Split(r.URL.Query().Get("fields"), ",")
		if !slices.Contains(asked, "description") || !slices.Contains(asked, "customfield_1") {
			t.Errorf("fields = %v", asked)
		}
		_, _ = w.Write([]byte(`{"issues":[{"key":"ENG-1","fields":{"summary":"Fix","description":"Steps:\r\n# open it","customfield_1":{"value":"Core"}}}]}`))
	}))
	defer srv.Close()
	a := &Adapter{HTTPClient: srv.Client()}
	items, err := a.ListAssigned(t.Context(), integration.Credential{AccessToken: "tok"}, integration.ListOptions{Instance: srv.URL, Fields: map[string]string{"customfield_1": "team"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Body != "Steps:\n1. open it" || !slices.Equal(items[0].Fields["team"], []string{"Core"}) {
		t.Fatalf("items = %+v", items)
	}
}

func TestWebhookDescription(t *testing.T) {
	for _, tc := range []struct {
		name, fields, body string
		omitted            bool
	}{
		{"text", `"description":"Steps"`, "Steps", false},
		{"document", `"description":{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Steps"}]}]}`, "Steps", false},
		{"cleared", `"description":null`, "", false},
		{"left out", `"labels":[]`, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := &Adapter{}
			ev, err := a.Parse([]byte(`{"webhookEvent":"jira:issue_updated","issue":{"key":"ENG-1","self":"https://acme.atlassian.net/rest/api/2/issue/1","fields":{"summary":"Fix",` + tc.fields + `}}}`))
			if err != nil {
				t.Fatal(err)
			}
			_, snap, _, _, err := a.Normalize(ev)
			if err != nil || snap.Body != tc.body || ev.BodyOmitted != tc.omitted {
				t.Fatalf("body = %q omitted = %v err=%v", snap.Body, ev.BodyOmitted, err)
			}
		})
	}
}
