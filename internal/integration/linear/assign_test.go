package linear

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func TestAssign(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Query     string            `json:"query"`
			Variables map[string]string `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.Variables["assigneeId"] != "user_1" {
			t.Errorf("variables = %+v", body.Variables)
		}
		_, _ = w.Write([]byte(`{"data":{"issueUpdate":{"success":true}}}`))
	}))
	defer srv.Close()
	a := &Adapter{HTTPClient: srv.Client(), BaseURL: srv.URL}
	err := a.Assign(t.Context(), domain.WorkRef{ID: "issue_1"}, integration.Credential{AccessToken: "tok"}, "user_1")
	if err != nil {
		t.Fatal(err)
	}
}

func TestParseAssigneeChangeIsAssigned(t *testing.T) {
	body := []byte(`{"action":"update","type":"Issue","data":{"id":"issue-1","identifier":"ENG-1","title":"Fix","url":"https://linear.test/ENG-1","updatedAt":"2026-01-01T00:00:00Z","team":{"key":"ENG"}},"updatedFrom":{"assigneeId":"user-1"},"actor":{"name":"Alice"}}`)
	ev, err := (&Adapter{}).Parse(body)
	if err != nil {
		t.Fatal(err)
	}
	if ev.Kind != "assigned" {
		t.Fatalf("kind = %q, want assigned", ev.Kind)
	}
	if _, _, _, skip, err := (&Adapter{}).Normalize(ev); err != nil || skip != "" {
		t.Fatalf("normalize: skip=%q err=%v", skip, err)
	}
}

func TestParseUnassignmentPresence(t *testing.T) {
	body := []byte(`{"action":"update","type":"Issue","data":{"id":"issue-1","identifier":"ENG-1","title":"Fix","url":"https://linear.test/ENG-1","updatedAt":"2026-01-01T00:00:00Z","team":{"key":"ENG"},"assignee":null},"actor":{"name":"Alice"}}`)
	ev, err := (&Adapter{}).Parse(body)
	if err != nil {
		t.Fatal(err)
	}
	if !ev.AssigneeKnown || ev.Assignee != "" {
		t.Fatalf("assignee = %q known=%v", ev.Assignee, ev.AssigneeKnown)
	}
	without := []byte(`{"action":"update","type":"Issue","data":{"id":"issue-1","identifier":"ENG-1","title":"Fix","url":"https://linear.test/ENG-1","updatedAt":"2026-01-01T00:00:00Z","team":{"key":"ENG"}},"actor":{"name":"Alice"}}`)
	ev, err = (&Adapter{}).Parse(without)
	if err != nil {
		t.Fatal(err)
	}
	if ev.AssigneeKnown {
		t.Fatal("omitted assignee marked known")
	}
}
