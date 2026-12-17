package plane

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
		if r.Method != http.MethodPatch || r.URL.Path != "/api/v1/workspaces/acme/projects/proj/work-items/wi_1/" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		var body struct {
			Assignees []string `json:"assignees"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if len(body.Assignees) != 1 || body.Assignees[0] != "user_1" {
			t.Errorf("assignees = %+v", body.Assignees)
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	a := &Adapter{HTTPClient: srv.Client(), BaseURL: srv.URL}
	err := a.Assign(t.Context(), domain.WorkRef{Instance: "acme/proj", ID: "wi_1"}, integration.Credential{AccessToken: "tok"}, "user_1")
	if err != nil {
		t.Fatal(err)
	}
}

func TestParseAssigneeChangeIsAssigned(t *testing.T) {
	body := []byte(`{"event":"issue","action":"updated","webhook_id":"wh-1","data":{"id":"issue-1","name":"Fix it","description_stripped":"Body","project":"proj-1","workspace_slug":"acme","permalink":"https://plane.test/acme/projects/proj-1/issues/7","updated_at":"2026-01-01T00:00:00Z","assignee_details":[{"display_name":"alice"}]},"activity":{"field":"assignees","actor":{"display_name":"alice"}}}`)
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
	body := []byte(`{"event":"issue","action":"updated","webhook_id":"wh-1","data":{"id":"issue-1","name":"Fix it","description_stripped":"Body","project":"proj-1","workspace_slug":"acme","permalink":"https://plane.test/acme/projects/proj-1/issues/7","updated_at":"2026-01-01T00:00:00Z","assignee_details":[]},"activity":{"field":"assignees","actor":{"display_name":"alice"}}}`)
	ev, err := (&Adapter{}).Parse(body)
	if err != nil {
		t.Fatal(err)
	}
	if !ev.AssigneeKnown || ev.Assignee != "" {
		t.Fatalf("assignee = %q known=%v", ev.Assignee, ev.AssigneeKnown)
	}
	without := []byte(`{"event":"issue","action":"updated","webhook_id":"wh-1","data":{"id":"issue-1","name":"Fix it","description_stripped":"Body","project":"proj-1","workspace_slug":"acme","permalink":"https://plane.test/acme/projects/proj-1/issues/7","updated_at":"2026-01-01T00:00:00Z"},"activity":{"field":"assignees","actor":{"display_name":"alice"}}}`)
	ev, err = (&Adapter{}).Parse(without)
	if err != nil {
		t.Fatal(err)
	}
	if ev.AssigneeKnown {
		t.Fatal("omitted assignees marked known")
	}
	// Nested data.issue form uses the same presence semantics.
	nested := []byte(`{"event":"issue","action":"updated","webhook_id":"wh-1","data":{"issue":{"id":"issue-1","name":"Fix it","description_stripped":"Body","project":"proj-1","workspace_slug":"acme","permalink":"https://plane.test/acme/projects/proj-1/issues/7","updated_at":"2026-01-01T00:00:00Z","assignee_details":[]}},"activity":{"field":"assignees","actor":{"display_name":"alice"}}}`)
	ev, err = (&Adapter{}).Parse(nested)
	if err != nil {
		t.Fatal(err)
	}
	if !ev.AssigneeKnown || ev.Assignee != "" {
		t.Fatalf("nested assignee = %q known=%v", ev.Assignee, ev.AssigneeKnown)
	}
}
