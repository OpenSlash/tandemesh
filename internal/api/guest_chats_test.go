package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func (f *guestFixture) chat(token, taskID, text string) (id string, code int, body string) {
	f.t.Helper()
	code, body = f.do(token, "POST", "/api/v1/guest/tasks/"+taskID+"/conversations", map[string]any{"agentId": "ag_dev", "text": text})
	var opened struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal([]byte(body), &opened)
	return opened.ID, code, body
}

// liveStart waits for the plane to ask the machine for an agent.
func (f *guestFixture) liveStart() (*domain.MachineJob, domain.LiveStart) {
	f.t.Helper()
	for deadline := time.Now().Add(4 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		jobs, err := f.st.ClaimMachineJobs(f.t.Context(), "mch_1", 1)
		if err != nil {
			f.t.Fatal(err)
		}
		if len(jobs) == 0 {
			continue
		}
		var start domain.LiveStart
		if err := json.Unmarshal(jobs[0].Payload, &start); err != nil {
			f.t.Fatal(err)
		}
		return jobs[0], start
	}
	f.t.Fatal("no agent was started")
	return nil, domain.LiveStart{}
}

// failStart has the machine refuse, and waits until the plane has noticed.
func (f *guestFixture) failStart(job *domain.MachineJob) {
	f.t.Helper()
	if err := f.st.FinishMachineJob(f.t.Context(), job.ID, "mch_1", "failed", nil, "no such folder /home/alice/secret"); err != nil {
		f.t.Fatal(err)
	}
	for deadline := time.Now().Add(4 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		f.srv.guestMu.Lock()
		n := len(f.srv.guestStarts)
		f.srv.guestMu.Unlock()
		if n == 0 {
			return
		}
	}
	f.t.Fatal("the failed start was not noticed")
}

func TestGuestConversationIsIsolatedInTheTasksRepository(t *testing.T) {
	f := newGuestFixture(t, "desk")
	guest, token, task := f.collaborator()
	id, code, body := f.chat(token, task.ID, "what does this do?")
	if code != http.StatusCreated {
		t.Fatalf("open: %d %s", code, body)
	}
	job, start := f.liveStart()
	if job.Kind != domain.MachineJobLiveStartIsolated || start.Isolation == nil || !start.Isolation.Guest ||
		!start.Fresh || start.Repo != "acme/api" || start.Base != "trunk" || start.CWD != "" {
		t.Fatalf("start: %s %+v %+v", job.Kind, start, start.Isolation)
	}
	// Only one agent works for a guest, in a conversation or on a run.
	if _, code, body := f.chat(token, task.ID, "and this?"); code != http.StatusConflict || !strings.Contains(body, "E_GUEST_BUSY") {
		t.Errorf("second conversation: %d %s", code, body)
	}
	if _, code, body := f.start(token, task.ID, "ag_dev"); code != http.StatusConflict || !strings.Contains(body, "E_GUEST_BUSY") {
		t.Errorf("run beside a conversation: %d %s", code, body)
	}
	code, body = f.do(token, "GET", "/api/v1/guest/conversations/"+id, nil)
	if code != http.StatusOK || !strings.Contains(body, `"state":"starting"`) || !strings.Contains(body, `"text":"what does this do?"`) {
		t.Errorf("read: %d %s", code, body)
	}
	code, body = f.do("desk", "GET", "/api/v1/conversations?workspaceId=ws_default", nil)
	if code != http.StatusOK || !strings.Contains(body, `"guestName":"Robin"`) || strings.Contains(body, guest) {
		t.Errorf("owner's list: %d %s", code, body)
	}
	f.failStart(job)
}

func TestGuestSessionWorksInTheWorkspaceFolder(t *testing.T) {
	f := newGuestFixture(t, "desk")
	_, token, _ := f.collaborator()
	open := func() (int, string) {
		return f.do(token, "POST", "/api/v1/guest/conversations", map[string]any{"agentId": "ag_dev", "text": "tidy up\nplease"})
	}
	if code, body := open(); code != http.StatusConflict || !strings.Contains(body, "E_GUEST_FOLDER") {
		t.Fatalf("without a folder: %d %s", code, body)
	}
	if _, body := f.do(token, "GET", "/api/v1/guest/agents", nil); !strings.Contains(body, `"folder":false`) {
		t.Errorf("agents without a folder: %s", body)
	}
	if _, err := f.st.SetWorkspaceWorkdir(t.Context(), "ws_default", "/srv/project"); err != nil {
		t.Fatal(err)
	}
	if _, body := f.do(token, "GET", "/api/v1/guest/agents", nil); !strings.Contains(body, `"folder":true`) || strings.Contains(body, "/srv") {
		t.Errorf("agents: %s", body)
	}
	if code, body := open(); code != http.StatusCreated {
		t.Fatalf("open: %d %s", code, body)
	}
	job, start := f.liveStart()
	if job.Kind != domain.MachineJobLiveStartIsolated || start.Isolation == nil || !start.Isolation.Guest ||
		!start.Fresh || start.CWD != "/srv/project" || start.Repo != "" {
		t.Fatalf("start: %s %+v %+v", job.Kind, start, start.Isolation)
	}
	if _, body := f.do(token, "GET", "/api/v1/guest/conversations", nil); !strings.Contains(body, `"title":"tidy up"`) {
		t.Errorf("list: %s", body)
	}
	f.failStart(job)
}

func TestGuestSessionWithoutASandboxNeedsNoFolder(t *testing.T) {
	f := newGuestFixture(t, "desk")
	_, token, _ := f.collaboratorWith(map[string]any{"name": "Robin", "role": "collaborator", "isolate": false})
	if _, body := f.do(token, "GET", "/api/v1/guest/agents", nil); !strings.Contains(body, `"folder":true`) {
		t.Errorf("agents: %s", body)
	}
	if code, body := f.do(token, "POST", "/api/v1/guest/conversations", map[string]any{"agentId": "ag_dev", "text": "hello"}); code != http.StatusCreated {
		t.Fatalf("open: %d %s", code, body)
	}
	job, start := f.liveStart()
	// The kind an agentd too old for this isolates, or refuses.
	if job.Kind != domain.MachineJobLiveStartIsolated || start.Isolation == nil || !start.Isolation.Guest || !start.Isolation.Open || start.CWD != "" {
		t.Fatalf("start: %s %+v %+v", job.Kind, start, start.Isolation)
	}
	f.failStart(job)
}

func TestFailedGuestConversationTellsNoPaths(t *testing.T) {
	f := newGuestFixture(t, "desk")
	_, token, task := f.collaborator()
	id, code, body := f.chat(token, task.ID, "hello")
	if code != http.StatusCreated {
		t.Fatalf("open: %d %s", code, body)
	}
	job, _ := f.liveStart()
	f.failStart(job)
	code, body = f.do(token, "GET", "/api/v1/guest/conversations/"+id, nil)
	if code != http.StatusOK || !strings.Contains(body, `"kind":"error"`) || !strings.Contains(body, `"closed":true`) || strings.Contains(body, "alice") {
		t.Errorf("read: %d %s", code, body)
	}
	if code, body := f.do(token, "POST", "/api/v1/guest/conversations/"+id+"/messages", map[string]any{"text": "again"}); code != http.StatusConflict || !strings.Contains(body, "E_GUEST_CLOSED") {
		t.Errorf("say: %d %s", code, body)
	}
	if _, code, body := f.chat(token, task.ID, "hello again"); code != http.StatusCreated {
		t.Errorf("a new one: %d %s", code, body)
	}
	job, _ = f.liveStart()
	f.failStart(job)
}

func TestGuestReachesOnlyTheirOwnConversations(t *testing.T) {
	f := newGuestFixture(t, "desk")
	_, token, _ := f.collaborator()
	_, viewer := f.join()
	now := time.Now()
	for id, by := range map[string]string{"conv-owner": "", "conv-guest": domain.GuestActor("gst_someone")} {
		if err := f.st.CreateConversation(t.Context(), &domain.Conversation{ID: id, WorkspaceID: "ws_default", MachineID: "mch_1",
			RuntimeID: "codex", Provider: "codex", CWD: "/src", Status: "disconnected", CreatedBy: by, CreatedAt: now, UpdatedAt: now}); err != nil {
			t.Fatal(err)
		}
		for _, call := range []struct{ method, path string }{{"GET", ""}, {"POST", "/messages"}, {"POST", "/stop"}} {
			path := "/api/v1/guest/conversations/" + id + call.path
			if code, _ := f.do(token, call.method, path, map[string]any{"text": "hi"}); code != http.StatusNotFound {
				t.Errorf("%s %s = %d", call.method, path, code)
			}
			if code, _ := f.do(viewer, call.method, path, map[string]any{"text": "hi"}); code != http.StatusForbidden {
				t.Errorf("viewer: %s %s = %d", call.method, path, code)
			}
		}
	}
	if code, body := f.do(token, "GET", "/api/v1/guest/conversations", nil); code != http.StatusOK || strings.Contains(body, "conv-") {
		t.Errorf("list: %d %s", code, body)
	}
}

func TestGuestMessagesHaveADailyLimit(t *testing.T) {
	f := newGuestFixture(t, "desk")
	guest, token, task := f.collaborator()
	now := time.Now()
	if err := f.st.CreateConversation(t.Context(), &domain.Conversation{ID: "conv-1", WorkspaceID: "ws_default", MachineID: "mch_1",
		RuntimeID: "codex", Provider: "codex", CWD: "/src", Status: "disconnected", CreatedBy: domain.GuestActor(guest), CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	for i := range guestMessagesPerDay {
		if err := f.st.EnqueueDirect(t.Context(), "conv-1", fmt.Sprint(i), "hi"); err != nil {
			t.Fatal(err)
		}
		if err := f.st.DropDirectInputs(t.Context(), "conv-1", false); err != nil {
			t.Fatal(err)
		}
	}
	if code, body := f.do(token, "POST", "/api/v1/guest/conversations/conv-1/messages", map[string]any{"text": "one more"}); code != http.StatusTooManyRequests {
		t.Errorf("say: %d %s", code, body)
	}
	if _, code, body := f.chat(token, task.ID, "one more"); code != http.StatusTooManyRequests {
		t.Errorf("open: %d %s", code, body)
	}
}

func TestStoppedGuestMessageHoldsUpNothing(t *testing.T) {
	f := newGuestFixture(t, "desk")
	guest, token, _ := f.collaborator()
	ctx, now := t.Context(), time.Now()
	if err := f.st.CreateConversation(ctx, &domain.Conversation{ID: "conv-1", WorkspaceID: "ws_default", MachineID: "mch_1", HostID: "live-1",
		RuntimeID: "codex", Provider: "codex", CWD: "/src", Status: "active", Isolated: true, CreatedBy: domain.GuestActor(guest), CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := f.st.EnqueueDirect(ctx, "conv-1", "m1", "count to a million"); err != nil {
		t.Fatal(err)
	}
	for _, step := range [][2]string{{"queued", "sending"}, {"sending", "running"}} {
		if err := f.st.MoveDirectInput(ctx, "conv-1", "m1", step[0], step[1]); err != nil {
			t.Fatal(err)
		}
	}
	if code, body := f.do(token, "POST", "/api/v1/guest/conversations/conv-1/stop", nil); code != http.StatusNoContent {
		t.Fatalf("stop: %d %s", code, body)
	}
	if code, body := f.do(token, "POST", "/api/v1/guest/conversations/conv-1/messages", map[string]any{"text": "never mind"}); code != http.StatusAccepted {
		t.Fatalf("say: %d %s", code, body)
	}
	waiting, err := f.st.DirectQueue(ctx, "conv-1")
	if err != nil || len(waiting) != 1 || waiting[0].Text != "never mind" || waiting[0].State != "queued" {
		t.Errorf("waiting: %+v %v", waiting, err)
	}
	for {
		job, start := f.liveStart() // the stop comes first
		if job.Kind == domain.MachineJobLiveStartIsolated {
			if start.CWD != "/src" || start.Fresh || !start.Isolation.Guest {
				t.Errorf("start: %+v", start)
			}
			f.failStart(job)
			return
		}
	}
}

func TestRemovingAGuestStopsTheirConversations(t *testing.T) {
	f := newGuestFixture(t, "desk")
	guest, token, task := f.collaborator()
	id, code, body := f.chat(token, task.ID, "hello")
	if code != http.StatusCreated {
		t.Fatalf("open: %d %s", code, body)
	}
	job, start := f.liveStart()
	if code, body := f.do("desk", "DELETE", "/api/v1/workspaces/ws_default/guests/"+guest, nil); code != http.StatusNoContent {
		t.Fatalf("remove: %d %s", code, body)
	}
	jobs, err := f.st.ClaimMachineJobs(t.Context(), "mch_1", 5)
	if err != nil || len(jobs) != 1 || jobs[0].Kind != domain.MachineJobLiveStop || !strings.Contains(string(jobs[0].Payload), start.HostID) {
		t.Errorf("jobs: %+v %v", jobs, err)
	}
	if waiting, err := f.st.DirectQueue(t.Context(), id); err != nil || len(waiting) != 0 {
		t.Errorf("still waiting: %+v %v", waiting, err)
	}
	f.failStart(job)
}
