package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

type fakeAccountProbe struct{ account integration.Account }

func (f fakeAccountProbe) Probe(context.Context, integration.Credential) error { return nil }
func (f fakeAccountProbe) CurrentAccount(context.Context, integration.Credential) (integration.Account, error) {
	return f.account, nil
}

func TestConnectRemembersMyAccount(t *testing.T) {
	_, st := newTestServerWithStore(t)
	s := &Server{store: st, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	ad := &integration.Integration{Probe: fakeAccountProbe{integration.Account{ID: "u-1", Login: "Alice Zhang", Email: "a@example.test"}}}
	cred := integration.Credential{Provider: "plane", AccessToken: "token"}
	s.rememberMyAccount(t.Context(), ad, "ws_default", "me", cred)
	s.rememberMyAccount(t.Context(), ad, "ws_default", "me", cred) // reconnecting must not duplicate it
	items, err := st.ListMemberIdentities(t.Context(), "")
	if err != nil || len(items) != 1 || items[0].Login != "Alice Zhang" || items[0].ExternalID != "u-1" {
		t.Fatalf("member identities = %+v err=%v", items, err)
	}

	tasks := []*domain.Task{
		{WorkspaceID: "ws_default", Provider: "plane", Assignee: "Alice Zhang"},
		{WorkspaceID: "ws_default", Provider: "plane", Assignee: "Bob"},
	}
	s.enrichTaskAssignees(t.Context(), tasks)
	if tasks[0].AssigneeMemberID != items[0].MemberID || tasks[1].AssigneeMemberID != "" {
		t.Fatalf("assignees = %q, %q", tasks[0].AssigneeMemberID, tasks[1].AssigneeMemberID)
	}
}

func TestFillAccountServersNamesTheOnlyServer(t *testing.T) {
	_, st := newTestServerWithStore(t)
	s := &Server{store: st, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	ctx := t.Context()
	if err := st.UpsertConnection(ctx, &domain.Connection{ID: "conn_p", Provider: "plane", BaseURL: "https://plane.example.test/", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertMemberIdentity(ctx, &domain.MemberIdentity{ID: "mid_1", MemberID: "me", Provider: "plane", ExternalID: "u-1", Login: "alice"}); err != nil {
		t.Fatal(err)
	}
	s.FillAccountServers(ctx)
	items, err := st.ListMemberIdentities(ctx, "me")
	if err != nil || len(items) != 1 || items[0].BaseURL != "https://plane.example.test" {
		t.Fatalf("items = %+v, %v", items, err)
	}
}

// Admins may link a member's platform account so work can be assigned to
// them; everyone else only manages their own, and no one plants a token for
// someone else.
func TestOnlyAdminsLinkOtherMembersAccounts(t *testing.T) {
	ts := newTestServer(t) // alice owns the workspace
	call := func(user, method, path string, body any) int {
		t.Helper()
		var reader io.Reader = http.NoBody
		if body != nil {
			raw, _ := json.Marshal(body)
			reader = bytes.NewReader(raw)
		}
		req, _ := http.NewRequest(method, ts.URL+path, reader)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Tandemesh-User", user)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	link := func(user, member, token string) int {
		return call(user, http.MethodPost, "/api/v1/workspaces/ws_default/member-identities",
			map[string]any{"memberId": member, "provider": "gitea", "externalId": member + "-login", "token": token})
	}
	if got := link("bob", "alice", ""); got != http.StatusForbidden {
		t.Fatalf("member linking another's account = %d", got)
	}
	if got := link("alice", "bob", "secret"); got != http.StatusBadRequest {
		t.Fatalf("admin adding another's token = %d", got)
	}
	if got := link("alice", "bob", ""); got != http.StatusCreated {
		t.Fatalf("admin linking a member's account = %d", got)
	}
	list := getJSON[struct {
		Items []domain.MemberIdentity `json:"items"`
	}](t, ts.URL+"/api/v1/workspaces/ws_default/member-identities?memberId=bob")
	if len(list.Items) != 1 {
		t.Fatalf("bob's accounts = %+v", list.Items)
	}
	id := list.Items[0].ID
	if got := call("carol", http.MethodDelete, "/api/v1/member-identities/"+id, nil); got != http.StatusForbidden {
		t.Fatalf("another member unlinking = %d", got)
	}
	if got := call("alice", http.MethodDelete, "/api/v1/member-identities/"+id, nil); got != http.StatusNoContent {
		t.Fatalf("admin unlinking = %d", got)
	}
}
