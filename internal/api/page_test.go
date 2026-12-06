package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// The runs list starts at the newest run and pages back through history.
func TestRunsPageNewestFirst(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	now := time.Now()
	for i := range 5 {
		if err := st.CreateRun(t.Context(), &domain.Run{ID: fmt.Sprintf("run_%d", i), CreatedAt: now.Add(time.Duration(i) * time.Second)}); err != nil {
			t.Fatal(err)
		}
	}
	type page struct {
		Items      []domain.Run `json:"items"`
		NextCursor string       `json:"nextCursor"`
	}
	var got []string
	url := ts.URL + "/api/v1/runs?workspace=ws_default&limit=2"
	for range 5 {
		p := getAt[page](t, url)
		for _, r := range p.Items {
			got = append(got, r.ID)
		}
		if p.NextCursor == "" {
			break
		}
		url = ts.URL + "/api/v1/runs?workspace=ws_default&limit=2&cursor=" + p.NextCursor
	}
	if fmt.Sprint(got) != "[run_4 run_3 run_2 run_1 run_0]" {
		t.Fatalf("runs = %v", got)
	}

	resp, err := http.Get(ts.URL + "/api/v1/runs?workspace=ws_default&cursor=bogus!")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad cursor status = %d", resp.StatusCode)
	}
}

// Conversations are listed only in workspaces the user can access.
func TestConversationsRespectWorkspaceAccess(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	if err := st.CreateConversation(t.Context(), &domain.Conversation{ID: "conv_1", WorkspaceID: "ws_default", AgentID: "agt_1", Title: "private"}); err != nil {
		t.Fatal(err)
	}
	get := func(user, query string) (int, int) {
		req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/conversations"+query, nil)
		req.Header.Set("X-Tandemesh-User", user)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var body struct {
			Items []domain.Conversation `json:"items"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&body)
		return resp.StatusCode, len(body.Items)
	}
	if status, n := get("alice", "?workspaceId=ws_default"); status != http.StatusOK || n != 1 {
		t.Fatalf("owner: %d %d", status, n)
	}
	if status, _ := get("mallory", "?workspaceId=ws_default"); status != http.StatusForbidden {
		t.Fatalf("other user, named workspace: %d", status)
	}
	if status, n := get("mallory", ""); status != http.StatusOK || n != 0 {
		t.Fatalf("other user, all workspaces: %d %d", status, n)
	}
}

// The inbox tab filters in the query, so each page is full, and the counts
// cover every task rather than the loaded ones.
func TestInboxFilterAndCounts(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	ctx := t.Context()
	var ids []string
	for i := range 5 {
		ids = append(ids, mustTask(t, st, fmt.Sprint(i), "t").ID)
	}
	if err := st.SetTaskInboxState(ctx, ids[0], "alice", "later"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetTaskInboxState(ctx, ids[1], "alice", "cleared"); err != nil {
		t.Fatal(err)
	}
	if err := st.MarkTaskRead(ctx, ids[2], "alice"); err != nil {
		t.Fatal(err)
	}
	type page struct {
		Items      []domain.Task `json:"items"`
		NextCursor string        `json:"nextCursor"`
	}
	p := getAt[page](t, ts.URL+"/api/v1/tasks?workspace=ws_default&inbox=inbox&limit=2")
	if len(p.Items) != 2 || p.NextCursor == "" {
		t.Fatalf("first inbox page: %d items, cursor %q", len(p.Items), p.NextCursor)
	}
	later := getAt[page](t, ts.URL+"/api/v1/tasks?workspace=ws_default&inbox=later")
	if len(later.Items) != 1 || later.Items[0].ID != ids[0] {
		t.Fatalf("later = %+v", later.Items)
	}
	counts := getAt[struct {
		Counts map[string]int `json:"counts"`
		Unread int            `json:"unread"`
	}](t, ts.URL+"/api/v1/tasks/inbox/counts?workspace=all")
	if counts.Counts["inbox"] != 3 || counts.Counts["later"] != 1 || counts.Counts["cleared"] != 1 || counts.Unread != 2 {
		t.Fatalf("counts = %+v", counts)
	}
}
