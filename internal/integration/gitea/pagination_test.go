package gitea

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func TestListCommentsStopsWhenPaginationIsIgnored(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		rows := make([]map[string]any, 0, 60)
		for i := 1; i <= 60; i++ {
			rows = append(rows, map[string]any{
				"id": i, "body": "note " + strconv.Itoa(i), "user": map[string]string{"login": "alice"},
				"created_at": "2026-01-01T00:00:00Z",
			})
		}
		_ = json.NewEncoder(w).Encode(rows)
	}))
	defer srv.Close()
	a := &Adapter{HTTPClient: srv.Client()}
	items, err := a.ListComments(t.Context(), integration.Credential{BaseURL: srv.URL, AccessToken: "tok"},
		domain.WorkRef{Instance: "acme/api", ID: "7"})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 60 {
		t.Fatalf("items = %d, want 60", len(items))
	}
	if calls > 2 {
		t.Fatalf("endpoint called %d times for a non-paginating response", calls)
	}
}

func TestParseAssigneeUnassignmentPresence(t *testing.T) {
	body := []byte(`{"action":"updated","issue":{"number":7,"title":"Fix","body":"","state":"open","html_url":"https://gitea.test/acme/api/issues/7","updated_at":"2026-01-01T00:00:00Z","assignees":[]},"repository":{"full_name":"acme/api"},"sender":{"login":"alice"}}`)
	ev, err := (&Adapter{}).Parse(body)
	if err != nil {
		t.Fatal(err)
	}
	if !ev.AssigneeKnown || ev.Assignee != "" {
		t.Fatalf("assignee = %q known=%v", ev.Assignee, ev.AssigneeKnown)
	}
	without := []byte(`{"action":"updated","issue":{"number":7,"title":"Fix","body":"","state":"open","html_url":"https://gitea.test/acme/api/issues/7","updated_at":"2026-01-01T00:00:00Z"},"repository":{"full_name":"acme/api"},"sender":{"login":"alice"}}`)
	ev, err = (&Adapter{}).Parse(without)
	if err != nil {
		t.Fatal(err)
	}
	if ev.AssigneeKnown {
		t.Fatal("omitted assignees marked known")
	}
}
