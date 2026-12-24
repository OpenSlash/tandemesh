package api

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/OpenSlash/tandemesh/internal/assistant"
	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/store"
	"github.com/OpenSlash/tandemesh/internal/tailnet"
)

type guestFixture struct {
	t      *testing.T
	st     *store.Store
	srv    *Server
	router http.Handler
	owner  string
}

func newGuestFixture(t *testing.T, ownerToken string) *guestFixture {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "guests.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	srv := New(config.Config{User: "alice", LocalToken: ownerToken}, st, nil, hub.New(), testRegistry(), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	return &guestFixture{t: t, st: st, srv: srv, router: srv.Router(), owner: ownerToken}
}

func (f *guestFixture) do(token, method, path string, body any) (int, string) {
	f.t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		f.t.Fatal(err)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	// Whoever a request claims to be must not matter to the guest routes.
	req.Header.Set("X-Tandemesh-User", "alice")
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

// join invites a guest to the default workspace and accepts for them.
func (f *guestFixture) join() (guestID, token string) {
	f.t.Helper()
	var invited struct {
		Guest  domain.Guest `json:"guest"`
		Invite string       `json:"invite"`
	}
	code, body := f.do(f.owner, "POST", "/api/v1/workspaces/ws_default/guests", map[string]any{"name": "Robin"})
	if code != http.StatusCreated || json.Unmarshal([]byte(body), &invited) != nil {
		f.t.Fatalf("invite: %d %s", code, body)
	}
	var joined struct {
		Token string `json:"token"`
	}
	code, body = f.do("", "POST", "/api/v1/guest/join", map[string]any{"invite": invited.Invite, "deviceName": "Laptop"})
	if code != http.StatusOK || json.Unmarshal([]byte(body), &joined) != nil || joined.Token == "" {
		f.t.Fatalf("join: %d %s", code, body)
	}
	return invited.Guest.ID, joined.Token
}

func TestPreviewDoesNotUseUpAnInvitation(t *testing.T) {
	f := newGuestFixture(t, "desk")
	_, body := f.do("desk", "POST", "/api/v1/workspaces/ws_default/guests", map[string]any{"name": "Robin"})
	var invited struct {
		Invite string `json:"invite"`
	}
	if err := json.Unmarshal([]byte(body), &invited); err != nil {
		t.Fatal(err)
	}
	in := map[string]any{"invite": invited.Invite}
	for range 2 {
		if code, body := f.do("", "POST", "/api/v1/guest/invitation", in); code != 200 || !strings.Contains(body, `"role":"viewer"`) {
			t.Fatalf("preview: %d %s", code, body)
		}
	}
	if code, body := f.do("", "POST", "/api/v1/guest/join", in); code != 200 {
		t.Fatalf("join: %d %s", code, body)
	}
	if code, _ := f.do("", "POST", "/api/v1/guest/join", in); code != 404 {
		t.Fatalf("second join: %d", code)
	}
}

// Every route is tried, so one added later is covered without a new test.
func TestGuestCredentialOpensNoOtherRoute(t *testing.T) {
	for name, ownerToken := range map[string]string{"plane with a token": "desk", "plane without a token": ""} {
		t.Run(name, func(t *testing.T) {
			f := newGuestFixture(t, ownerToken)
			_, token := f.join()
			tried := 0
			err := chi.Walk(f.router.(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
				tried++
				if code, body := f.do(token, method, route, map[string]any{}); code != http.StatusForbidden || !strings.Contains(body, "not available to guests") {
					t.Errorf("%s %s answered a guest with %d", method, route, code)
				}
				return nil
			})
			if err != nil || tried < 300 {
				t.Fatalf("tried %d routes, err %v", tried, err)
			}
		})
	}
}

func TestOwnerCredentialOpensNoGuestRoute(t *testing.T) {
	f := newGuestFixture(t, "desk")
	for _, token := range []string{"", "desk", "tmg_unknown"} {
		if code, _ := f.do(token, "GET", "/api/v1/guest/tasks", nil); code != http.StatusUnauthorized {
			t.Errorf("credential %q got %d", token, code)
		}
	}
}

func TestGuestSeesOnlyTaskWorkOfItsWorkspace(t *testing.T) {
	f := newGuestFixture(t, "desk")
	ctx := t.Context()
	if err := f.st.CreateWorkspace(ctx, &domain.Workspace{ID: "ws_other", Name: "Other", Slug: "other"}); err != nil {
		t.Fatal(err)
	}
	mine := mustTask(t, f.st, "1", "Shared task")
	other, err := f.st.EnsureTaskIn(ctx, "ws_other", domain.WorkRef{Provider: "test", Instance: "x", Type: "issue", ID: "2"}, domain.Snapshot{Title: "Hidden task"})
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range []*domain.Agent{
		{ID: "ag_dev", WorkspaceID: "ws_default", Name: "Dev", Backend: "mock"},
		{ID: "ag_helper", WorkspaceID: "ws_default", Name: "Helper", Backend: "mock", Role: assistant.Role},
	} {
		if err := f.st.UpsertAgent(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	for _, r := range []*domain.Run{
		{ID: "run_task", WorkspaceID: "ws_default", TaskID: mine.ID, AgentID: "ag_dev", Prompt: "secret prompt", WorktreePath: "/home/alice/tree"},
		{ID: "run_chat", WorkspaceID: "ws_default", AgentID: "ag_dev"},
		{ID: "run_assistant", WorkspaceID: "ws_default", TaskID: mine.ID, AgentID: "ag_helper"},
		{ID: "run_other", WorkspaceID: "ws_other", TaskID: other.ID, AgentID: "ag_dev"},
	} {
		r.Status = domain.RunQueued
		if err := f.st.CreateRun(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	_, token := f.join()

	_, list := f.do(token, "GET", "/api/v1/guest/tasks?workspace=ws_other", nil)
	if !strings.Contains(list, "Shared task") || strings.Contains(list, "Hidden task") {
		t.Errorf("tasks: %s", list)
	}
	code, detail := f.do(token, "GET", "/api/v1/guest/tasks/"+mine.ID, nil)
	if code != 200 || !strings.Contains(detail, "run_task") || !strings.Contains(detail, `"agentName":"Dev"`) {
		t.Errorf("task: %d %s", code, detail)
	}
	for _, leak := range []string{"run_assistant", "secret prompt", "/home/alice"} {
		if strings.Contains(detail, leak) {
			t.Errorf("task shows %q: %s", leak, detail)
		}
	}
	for path, want := range map[string]int{
		"/tasks/" + other.ID:               404,
		"/tasks/" + other.ID + "/comments": 404,
		"/tasks/" + mine.ID + "/comments":  200,
		"/runs/run_task/transcript":        200,
		"/runs/run_task/diff":              200,
		"/runs/run_chat/transcript":        404,
		"/runs/run_assistant/transcript":   404,
		"/runs/run_other/diff":             404,
	} {
		if code, _ := f.do(token, "GET", "/api/v1/guest"+path, nil); code != want {
			t.Errorf("%s = %d, want %d", path, code, want)
		}
	}
}

func TestDeletingTheAssistantKeepsItsRunsHidden(t *testing.T) {
	f := newGuestFixture(t, "desk")
	task := mustTask(t, f.st, "1", "Shared task")
	if err := f.st.UpsertAgent(t.Context(), &domain.Agent{ID: "ag_helper", Name: "Helper", Backend: "mock", Role: assistant.Role}); err != nil {
		t.Fatal(err)
	}
	if err := f.st.CreateRun(t.Context(), &domain.Run{ID: "run_assistant", WorkspaceID: "ws_default", TaskID: task.ID, AgentID: "ag_helper", Status: domain.RunQueued}); err != nil {
		t.Fatal(err)
	}
	if ok, err := f.st.DeleteAgent(t.Context(), "ag_helper"); !ok || err != nil {
		t.Fatalf("delete assistant: %v %v", ok, err)
	}
	_, token := f.join()
	if _, body := f.do(token, "GET", "/api/v1/guest/tasks/"+task.ID, nil); strings.Contains(body, "run_assistant") {
		t.Errorf("task: %s", body)
	}
	if code, _ := f.do(token, "GET", "/api/v1/guest/runs/run_assistant/transcript", nil); code != 404 {
		t.Errorf("transcript: %d", code)
	}
}

func TestRevokedGuestIsRefused(t *testing.T) {
	f := newGuestFixture(t, "desk")
	id, token := f.join()
	if code, _ := f.do(token, "GET", "/api/v1/guest/session", nil); code != 200 {
		t.Fatalf("before revoking: %d", code)
	}
	if code, body := f.do("desk", "DELETE", "/api/v1/workspaces/ws_default/guests/"+id, nil); code != 204 {
		t.Fatalf("revoke: %d %s", code, body)
	}
	if code, _ := f.do(token, "GET", "/api/v1/guest/session", nil); code != 401 {
		t.Fatalf("after revoking: %d", code)
	}
	logs, _, err := f.st.ListAuditLogs(t.Context(), "ws_default", store.Page{})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]string{}
	for _, l := range logs {
		seen[l.Action] = l.Actor
	}
	if seen["guest.invite"] != "alice" || seen["guest.join"] != "guest:"+id || seen["guest.revoke"] != "alice" {
		t.Errorf("audit log: %v", seen)
	}
}

func TestGuestListKeepsSecretsOut(t *testing.T) {
	f := newGuestFixture(t, "desk")
	_, token := f.join()
	_, body := f.do("desk", "GET", "/api/v1/workspaces/ws_default/guests", nil)
	if !strings.Contains(body, "Laptop") || strings.Contains(body, token) || strings.Contains(body, hashCredential(token)) {
		t.Errorf("guests: %s", body)
	}
}

func TestInviteRejectsBadInput(t *testing.T) {
	f := newGuestFixture(t, "desk")
	for name, body := range map[string]map[string]any{
		"no name":      {"name": " "},
		"unknown role": {"name": "Robin", "role": "owner"},
		"too long":     {"name": "Robin", "expiresInDays": 366},
		"zero days":    {"name": "Robin", "expiresInDays": 0},
	} {
		if code, _ := f.do("desk", "POST", "/api/v1/workspaces/ws_default/guests", body); code != 400 {
			t.Errorf("%s: %d", name, code)
		}
	}
	if code, _ := f.do("desk", "POST", "/api/v1/workspaces/ws_missing/guests", map[string]any{"name": "Robin"}); code != 404 {
		t.Errorf("missing workspace: %d", code)
	}
}

// Over the internet a guest's credential works, and the owner's opens nothing.
func TestFunnelOpensOnlyTheGuestAPI(t *testing.T) {
	f := newGuestFixture(t, "desk")
	_, token := f.join()
	f.router = tailnet.FunnelOnly(f.router, false, true)
	for _, c := range []struct {
		token, path string
		want        int
	}{
		{token, "/api/v1/guest/tasks", http.StatusOK},
		{"desk", "/api/v1/guest/tasks", http.StatusUnauthorized},
		{"desk", "/api/v1/tasks", http.StatusNotFound},
		{"desk", "/api/v1/guest/../tasks", http.StatusNotFound},
		{"", "/healthz", http.StatusNotFound},
	} {
		if code, body := f.do(c.token, "GET", c.path, nil); code != c.want {
			t.Errorf("%s = %d %s, want %d", c.path, code, body, c.want)
		}
	}
}
