package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/scheduler"
)

// collaborator invites a guest who may start agents, on a plane with one
// agent guests can use and a task with a repository.
func (f *guestFixture) collaborator() (guestID, token string, task *domain.Task) {
	f.t.Helper()
	return f.collaboratorWith(map[string]any{"name": "Robin", "role": "collaborator"})
}

func (f *guestFixture) collaboratorWith(invitation map[string]any) (guestID, token string, task *domain.Task) {
	f.t.Helper()
	ctx, yes, no := f.t.Context(), true, false
	for id, guests := range map[string]*bool{"mch_1": &yes, "mch_2": &no} {
		if err := f.st.UpsertMachine(ctx, &domain.Machine{ID: id, Name: id, Status: "online"}); err != nil {
			f.t.Fatal(err)
		}
		if err := f.st.SetMachineRuntimes(ctx, id, map[string]string{"codex": "1"}, []domain.RuntimeStatus{
			{ID: "codex", Status: domain.RuntimeReady, CanIsolate: &yes, CanIsolateGuest: guests}}, []string{"codex"}); err != nil {
			f.t.Fatal(err)
		}
	}
	for _, a := range []*domain.Agent{
		{ID: "ag_dev", WorkspaceID: "ws_default", Name: "Dev", Backend: "codex"},
		{ID: "ag_subscribed", WorkspaceID: "ws_default", Name: "Subscribed", Backend: "codex", MachineID: "mch_2"},
		{ID: "ag_other", WorkspaceID: "ws_default", Name: "Other", Backend: "claude"},
	} {
		if err := f.st.UpsertAgent(ctx, a); err != nil {
			f.t.Fatal(err)
		}
	}
	task = mustTask(f.t, f.st, "1", "Shared task")
	if err := f.st.CreateRun(ctx, &domain.Run{ID: "run_owner", WorkspaceID: "ws_default", TaskID: task.ID, AgentID: "ag_dev",
		Work: domain.WorkRef{Provider: "test", ID: "1"}, Status: domain.RunSucceeded, Repo: "acme/api", Base: "trunk", CreatedAt: time.Now()}); err != nil {
		f.t.Fatal(err)
	}
	var invited struct {
		Guest  domain.Guest `json:"guest"`
		Invite string       `json:"invite"`
	}
	code, body := f.do(f.owner, "POST", "/api/v1/workspaces/ws_default/guests", invitation)
	if code != http.StatusCreated || json.Unmarshal([]byte(body), &invited) != nil {
		f.t.Fatalf("invite: %d %s", code, body)
	}
	var joined struct {
		Token string `json:"token"`
	}
	code, body = f.do("", "POST", "/api/v1/guest/join", map[string]any{"invite": invited.Invite})
	if code != http.StatusOK || json.Unmarshal([]byte(body), &joined) != nil {
		f.t.Fatalf("join: %d %s", code, body)
	}
	return invited.Guest.ID, joined.Token, task
}

func (f *guestFixture) start(token, taskID, agentID string) (*domain.Run, int, string) {
	f.t.Helper()
	code, body := f.do(token, "POST", "/api/v1/guest/tasks/"+taskID+"/runs", map[string]any{"agentId": agentID, "prompt": "please fix"})
	var started struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal([]byte(body), &started)
	if code != http.StatusCreated {
		return nil, code, body
	}
	run, err := f.st.GetRun(f.t.Context(), started.ID)
	if err != nil || run == nil {
		f.t.Fatalf("run %q: %v", started.ID, err)
	}
	return run, code, body
}

func TestViewersStartNothing(t *testing.T) {
	f := newGuestFixture(t, "desk")
	_, token := f.join()
	for _, path := range []string{"tasks/x/runs", "runs/x/cancel"} {
		if code, body := f.do(token, "POST", "/api/v1/guest/"+path, map[string]any{}); code != http.StatusForbidden || !strings.Contains(body, "E_GUEST_ROLE") {
			t.Errorf("%s = %d %s", path, code, body)
		}
	}
}

func TestGuestsUseOnlyAgentsAMachineIsolatesForThem(t *testing.T) {
	f := newGuestFixture(t, "desk")
	_, token, task := f.collaborator()
	if code, body := f.do(token, "GET", "/api/v1/guest/agents", nil); code != 200 || !strings.Contains(body, "ag_dev") ||
		strings.Contains(body, "ag_other") || strings.Contains(body, "ag_subscribed") {
		t.Fatalf("agents: %d %s", code, body)
	}
	if _, code, body := f.start(token, task.ID, "ag_other"); code != http.StatusBadRequest {
		t.Fatalf("another agent: %d %s", code, body)
	}
}

func TestOwnerCanLeaveOutTheSandboxForAGuest(t *testing.T) {
	f := newGuestFixture(t, "desk")
	ctx := t.Context()
	_, token, task := f.collaboratorWith(map[string]any{"name": "Robin", "role": "collaborator", "isolate": false})
	run, code, body := f.start(token, task.ID, "ag_dev")
	if run == nil {
		t.Fatalf("start: %d %s", code, body)
	}
	if got, err := scheduler.IsolationFor(ctx, f.st, run); err != nil || got == nil || !got.Guest || !got.Open {
		t.Fatalf("rules = %+v, %v", got, err)
	}
	// Never less than the owner's own runs get.
	if _, err := f.st.SetWorkspaceIsolation(ctx, "ws_default", &domain.Isolation{Domains: []string{"example.com"}}); err != nil {
		t.Fatal(err)
	}
	if got, err := scheduler.IsolationFor(ctx, f.st, run); err != nil || got == nil || !got.Guest || got.Open || len(got.Domains) != 1 {
		t.Fatalf("rules in an isolated workspace = %+v, %v", got, err)
	}
	if code, body := f.do("desk", "GET", "/api/v1/workspaces/ws_default/guests", nil); code != 200 || !strings.Contains(body, `"unisolated":true`) {
		t.Errorf("guests: %d %s", code, body)
	}
}

func TestViewersHaveNoSandboxToLeaveOut(t *testing.T) {
	f := newGuestFixture(t, "desk")
	if code, body := f.do("desk", "POST", "/api/v1/workspaces/ws_default/guests", map[string]any{"name": "Robin", "isolate": false}); code != http.StatusBadRequest {
		t.Fatalf("invite: %d %s", code, body)
	}
}

func TestGuestRunsAreIsolatedAndHoldNoNotes(t *testing.T) {
	f := newGuestFixture(t, "desk")
	ctx := t.Context()
	guest, token, task := f.collaborator()
	if err := f.st.AddTaskNote(ctx, &domain.TaskNote{ID: "n1", TaskID: task.ID, Author: "alice", Body: "private note", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	run, code, body := f.start(token, task.ID, "ag_dev")
	if run == nil {
		t.Fatalf("start: %d %s", code, body)
	}
	if run.CreatedBy != domain.GuestActor(guest) || run.Repo != "acme/api" || run.Base != "trunk" || strings.Contains(run.Prompt, "private") {
		t.Fatalf("run = %+v", run)
	}
	// The workspace does not isolate its own runs.
	if got, err := scheduler.IsolationFor(ctx, f.st, run); err != nil || got == nil || !got.Guest || got.Open {
		t.Fatalf("isolation = %+v, %v", got, err)
	}
	// Nor does it end when the owner goes on in the guest's conversation.
	theirs := *run
	theirs.CreatedBy = "alice"
	if got, err := scheduler.IsolationFor(ctx, f.st, &theirs); err != nil || got == nil || !got.Guest {
		t.Fatalf("the owner's turn = %+v, %v", got, err)
	}
	if sess, err := f.st.FindReusableAgentSessionForRepo(ctx, "ws_default", task.ID, "ag_dev", "acme/api"); err != nil || sess != nil {
		t.Fatalf("the owner's own runs would go on in %+v, %v", sess, err)
	}
	if code, body := f.do("desk", "GET", "/api/v1/runs/"+run.ID, nil); code != 200 || !strings.Contains(body, `"guestName":"Robin"`) {
		t.Fatalf("owner sees %d %s", code, body)
	}
}

func TestGuestHasOneRunAtATimeAndGoesOnInTheirConversation(t *testing.T) {
	f := newGuestFixture(t, "desk")
	_, token, task := f.collaborator()
	first, code, body := f.start(token, task.ID, "ag_dev")
	if first == nil {
		t.Fatalf("start: %d %s", code, body)
	}
	if _, code, body := f.start(token, task.ID, "ag_dev"); code != http.StatusConflict || !strings.Contains(body, "E_GUEST_BUSY") {
		t.Fatalf("second: %d %s", code, body)
	}
	if code, body := f.do(token, "POST", "/api/v1/guest/runs/"+first.ID+"/cancel", nil); code != 200 {
		t.Fatalf("stop: %d %s", code, body)
	}
	next, code, body := f.start(token, task.ID, "ag_dev")
	if next == nil || next.SessionID != first.SessionID {
		t.Fatalf("next: %d %s", code, body)
	}
}

func TestGuestStopsOnlyTheirOwnRuns(t *testing.T) {
	f := newGuestFixture(t, "desk")
	_, token, task := f.collaborator()
	if err := f.st.CreateRun(t.Context(), &domain.Run{ID: "run_busy", WorkspaceID: "ws_default", TaskID: task.ID, AgentID: "ag_dev",
		Work: domain.WorkRef{Provider: "test", ID: "1"}, Status: domain.RunQueued, CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if code, _ := f.do(token, "POST", "/api/v1/guest/runs/run_busy/cancel", nil); code != http.StatusForbidden {
		t.Fatalf("stopped the owner's run: %d", code)
	}
}

func TestRemovingAGuestStopsTheirRuns(t *testing.T) {
	f := newGuestFixture(t, "desk")
	guest, token, task := f.collaborator()
	run, code, body := f.start(token, task.ID, "ag_dev")
	if run == nil {
		t.Fatalf("start: %d %s", code, body)
	}
	if code, body := f.do("desk", "DELETE", "/api/v1/workspaces/ws_default/guests/"+guest, nil); code != http.StatusNoContent {
		t.Fatalf("remove: %d %s", code, body)
	}
	if got, err := f.st.GetRun(t.Context(), run.ID); err != nil || got.Status != domain.RunCancelled {
		t.Fatalf("run = %+v, %v", got, err)
	}
}

func TestGuestNeedsARepository(t *testing.T) {
	f := newGuestFixture(t, "desk")
	_, token, _ := f.collaborator()
	other := mustTask(t, f.st, "2", "No repository")
	if _, code, body := f.start(token, other.ID, "ag_dev"); code != http.StatusConflict || !strings.Contains(body, "E_GUEST_REPO") {
		t.Fatalf("start: %d %s", code, body)
	}
}

func TestGuestStopsTheirRunAfterItsAgentIsDeleted(t *testing.T) {
	f := newGuestFixture(t, "desk")
	_, token, task := f.collaborator()
	run, code, body := f.start(token, task.ID, "ag_dev")
	if run == nil {
		t.Fatalf("start: %d %s", code, body)
	}
	if code, body := f.do("desk", "DELETE", "/api/v1/agents/ag_dev", nil); code >= 300 {
		t.Fatalf("delete: %d %s", code, body)
	}
	if code, body := f.do(token, "POST", "/api/v1/guest/runs/"+run.ID+"/cancel", nil); code != 200 {
		t.Fatalf("stop: %d %s", code, body)
	}
}

func TestRemovingAGuestAgainStopsWhatWasLeft(t *testing.T) {
	f := newGuestFixture(t, "desk")
	guest, token, task := f.collaborator()
	run, code, body := f.start(token, task.ID, "ag_dev")
	if run == nil {
		t.Fatalf("start: %d %s", code, body)
	}
	// As when stopping the run failed the first time.
	if err := f.st.RevokeGuest(t.Context(), "ws_default", guest, time.Now()); err != nil {
		t.Fatal(err)
	}
	for _, want := range []int{http.StatusNoContent, http.StatusNotFound} {
		if code, body := f.do("desk", "DELETE", "/api/v1/workspaces/ws_default/guests/"+guest, nil); code != want {
			t.Fatalf("remove = %d %s, want %d", code, body, want)
		}
	}
	if got, err := f.st.GetRun(t.Context(), run.ID); err != nil || got.Status != domain.RunCancelled {
		t.Fatalf("run = %+v, %v", got, err)
	}
}

func TestFailedGuestRunNamesTheGuest(t *testing.T) {
	f := newGuestFixture(t, "desk")
	_, token, task := f.collaborator()
	run, code, body := f.start(token, task.ID, "ag_dev")
	if run == nil {
		t.Fatalf("start: %d %s", code, body)
	}
	if _, err := f.st.UpdateStatus(t.Context(), run.ID, domain.RunQueued, domain.RunFailed, "E_X", "broken"); err != nil {
		t.Fatal(err)
	}
	f.srv.notifyRunFailed(t.Context(), run, "broken")
	if code, body := f.do("desk", "GET", "/api/v1/attention?workspace=ws_default&mine=1", nil); code != 200 || !strings.Contains(body, `"guestName":"Robin"`) || strings.Contains(body, `"guest:`) {
		t.Fatalf("attention: %d %s", code, body)
	}
}
