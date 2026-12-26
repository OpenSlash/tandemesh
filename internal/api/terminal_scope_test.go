package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestTerminalsListEveryAccessibleWorkspace(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	second := postJSON[domain.Workspace](t, ts.URL+"/api/v1/workspaces", map[string]string{"name": "Second", "slug": "second"})
	if err := st.UpsertMachine(t.Context(), &domain.Machine{ID: "m", Name: "host", Status: "online"}); err != nil {
		t.Fatal(err)
	}
	add := func(workspace, status string) string {
		t.Helper()
		term := &domain.TerminalSession{MachineID: "m", WorkspaceID: workspace, Status: status}
		if err := st.CreateTerminalSession(t.Context(), term); err != nil {
			t.Fatal(err)
		}
		return term.ID
	}
	open := add(second.ID, "running")
	ended := add("ws_default", "exited")

	type list struct {
		Items []domain.TerminalSession `json:"items"`
	}
	for _, query := range []string{"", "?workspace=all"} {
		got := getJSON[list](t, ts.URL+"/api/v1/terminal-sessions"+query)
		// The open one leads although the ended one is newer.
		if len(got.Items) != 2 || got.Items[0].ID != open || got.Items[1].ID != ended {
			t.Fatalf("terminals%s = %+v", query, got.Items)
		}
	}
	if got := getJSON[list](t, ts.URL+"/api/v1/terminal-sessions?workspace="+second.ID); len(got.Items) != 1 || got.Items[0].ID != open {
		t.Fatalf("terminals of one workspace = %+v", got.Items)
	}

	// Someone without access to a workspace is told of none of its terminals.
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/terminal-sessions", nil)
	req.Header.Set("X-Tandemesh-User", "charlie")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	var visible list
	if err := json.NewDecoder(resp.Body).Decode(&visible); err != nil {
		t.Fatal(err)
	}
	if len(visible.Items) != 0 {
		t.Fatalf("another user's terminals = %+v", visible.Items)
	}
}
