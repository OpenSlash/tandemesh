package api

import (
	"net/http"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestFlowsAreSavedCheckedAndListed(t *testing.T) {
	ts, _, _ := newGroupTestServer(t)
	templates := getJSON[struct{ Items []domain.Flow }](t, ts.URL+"/api/v1/flow-templates")
	if len(templates.Items) == 0 || templates.Items[0].ID != "one-agent" {
		t.Fatalf("templates = %+v", templates.Items)
	}
	review := templates.Items[1]

	created := postJSON[domain.Flow](t, ts.URL+"/api/v1/flows", map[string]any{
		"workspaceId": "ws_default", "name": " Fix with a check ", "steps": review.Steps,
	})
	if created.ID == "" || created.Name != "Fix with a check" || len(created.Steps) != 3 {
		t.Fatalf("created = %+v", created)
	}

	// A broken flow is refused with every problem it has.
	status, refused := doAs[struct {
		Error struct {
			Code   string   `json:"code"`
			Errors []string `json:"errors"`
		} `json:"error"`
	}](t, http.MethodPut, ts.URL+"/api/v1/flows/"+created.ID, "", map[string]any{
		"name": "Broken", "steps": []domain.FlowStep{{ID: "check", Kind: domain.FlowAgent, Slot: "r", Result: domain.ResultVerdict}, {ID: "p", Kind: domain.FlowPublish}, {ID: "x", Kind: domain.FlowAgent, Slot: "a"}},
	})
	if status != http.StatusUnprocessableEntity || refused.Error.Code != "E_FLOW" || len(refused.Error.Errors) < 2 {
		t.Fatalf("broken flow: %d %+v", status, refused)
	}

	steps := append([]domain.FlowStep(nil), review.Steps...)
	steps[2].PullRequest = true
	status, updated := doAs[domain.Flow](t, http.MethodPut, ts.URL+"/api/v1/flows/"+created.ID, "", map[string]any{"name": "Fix and open a draft", "steps": steps})
	if status != http.StatusOK || !updated.OpensPullRequest() {
		t.Fatalf("update: %d %+v", status, updated)
	}
	list := getJSON[struct{ Items []domain.Flow }](t, ts.URL+"/api/v1/flows?workspace=ws_default")
	if len(list.Items) != 1 || list.Items[0].Name != "Fix and open a draft" || !list.Items[0].OpensPullRequest() {
		t.Fatalf("list = %+v", list.Items)
	}

	if status, _ := doAs[any](t, http.MethodDelete, ts.URL+"/api/v1/flows/"+created.ID, "", nil); status != http.StatusNoContent {
		t.Fatalf("delete = %d", status)
	}
	if status, _ := doAs[any](t, http.MethodGet, ts.URL+"/api/v1/flows/"+created.ID, "", nil); status != http.StatusNotFound {
		t.Fatalf("deleted flow still found: %d", status)
	}
	if status, _ := doAs[any](t, http.MethodPost, ts.URL+"/api/v1/flows", "", map[string]any{"name": "", "steps": review.Steps}); status != http.StatusBadRequest {
		t.Fatalf("nameless flow = %d", status)
	}
}
