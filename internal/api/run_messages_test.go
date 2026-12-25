package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/store"
)

// tell sends a message to a run's agent and returns the answer's status.
func tell(t *testing.T, srv *Server, runID, text string) int {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"text": text})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/runs/"+runID+"/messages", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)
	return rec.Code
}

// report sends a run event as its machine does.
func report(t *testing.T, srv *Server, st *store.Store, runID, typ string, payload map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{"type": typ, "payload": payload})
	srv.handleDaemonMessage(t.Context(), "mch_a", hub.Message{Type: "run.event", RunID: runID, Fence: mustRun(t, st, runID).Fence, Payload: raw})
}

func finish(t *testing.T, srv *Server, st *store.Store, runID string) {
	t.Helper()
	srv.handleDaemonMessage(t.Context(), "mch_a", hub.Message{Type: "run.finished", RunID: runID, Fence: mustRun(t, st, runID).Fence, Payload: []byte(`{"status":"succeeded"}`)})
}

func pendingTexts(t *testing.T, srv *Server, runID string) []string {
	t.Helper()
	pending, err := srv.pendingRunMessages(t.Context(), runID)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, m := range pending {
		out = append(out, m.Text)
	}
	return out
}

func missedReasons(t *testing.T, st *store.Store, runID string) []string {
	t.Helper()
	events, err := st.ListEventsOfTypes(t.Context(), runID, domain.EventRunMessageMissed)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, ev := range events {
		reason, _ := ev.Payload["reason"].(string)
		out = append(out, reason)
	}
	return out
}

func chatRun(t *testing.T, st *store.Store) *domain.AgentSession {
	t.Helper()
	sess, err := st.CreateAgentSession(t.Context(), &domain.AgentSession{WorkspaceID: "ws_default", AgentID: "agt_1", Title: "chat", Mode: "chat"})
	if err != nil {
		t.Fatal(err)
	}
	runningRun(t, st, &domain.Run{ID: "run_1", WorkspaceID: "ws_default", SessionID: sess.ID, AgentID: "agt_1", Role: "chat"})
	return sess
}

func TestMessageWaitsUntilTheAgentTookIt(t *testing.T) {
	srv, st, _, _ := attentionServer(t)
	runningRun(t, st, &domain.Run{ID: "run_1", WorkspaceID: "ws_default"})
	if code := tell(t, srv, "run_1", "use the other file"); code != http.StatusAccepted {
		t.Fatalf("status = %d", code)
	}
	pending, err := srv.pendingRunMessages(t.Context(), "run_1")
	if err != nil || len(pending) != 1 || pending[0].Text != "use the other file" {
		t.Fatalf("pending = %+v, %v", pending, err)
	}
	// It is not mail between agents.
	if mail, err := st.CheckAgentMessage(t.Context(), "run_1"); err != nil || mail != nil {
		t.Fatalf("mail = %+v, %v", mail, err)
	}
	report(t, srv, st, "run_1", domain.EventRunMessageDelivered, map[string]any{"id": pending[0].ID})
	if left := pendingTexts(t, srv, "run_1"); len(left) != 0 {
		t.Fatalf("still pending: %v", left)
	}
	finish(t, srv, st, "run_1")
	if missed := missedReasons(t, st, "run_1"); len(missed) != 0 {
		t.Fatalf("missed = %v", missed)
	}
}

func TestMessageTheRunEndedWithout(t *testing.T) {
	srv, st, _, _ := attentionServer(t)
	runningRun(t, st, &domain.Run{ID: "run_1", WorkspaceID: "ws_default"})
	tell(t, srv, "run_1", "one more thing")
	finish(t, srv, st, "run_1")
	if missed := missedReasons(t, st, "run_1"); len(missed) != 1 || missed[0] != domain.MessageLate {
		t.Fatalf("missed = %v", missed)
	}
	if code := tell(t, srv, "run_1", "hello?"); code != http.StatusConflict {
		t.Fatalf("a message to a finished run = %d", code)
	}
}

func TestChatGoesOnWithWhatTheAgentDidNotTake(t *testing.T) {
	srv, st, _, _ := attentionServer(t)
	sess := chatRun(t, st)
	tell(t, srv, "run_1", "first")
	tell(t, srv, "run_1", "second")
	pending, _ := srv.pendingRunMessages(t.Context(), "run_1")
	report(t, srv, st, "run_1", domain.EventRunMessageMissed, map[string]any{"id": pending[0].ID, "reason": domain.MessageUnsupported})
	finish(t, srv, st, "run_1")

	runs, err := st.ListRunsBySession(t.Context(), sess.ID, 10)
	if err != nil || len(runs) != 2 {
		t.Fatalf("runs = %d, %v", len(runs), err)
	}
	next := runs[1]
	if next.ID == "run_1" {
		next = runs[0]
	}
	if next.Prompt != "first\n\nsecond" || next.Status != domain.RunQueued || next.AgentID != "agt_1" {
		t.Fatalf("next run = %+v", next)
	}
	messages, err := st.ListSessionMessagesAfter(t.Context(), sess.ID, "", 50)
	if err != nil {
		t.Fatal(err)
	}
	said := 0
	for _, m := range messages {
		if m.Role == "user" {
			said++
		}
	}
	if said != 2 {
		t.Fatalf("the transcript has %d user messages, want each once", said)
	}
}

func TestStoppedChatDoesNotGoOn(t *testing.T) {
	srv, st, _, _ := attentionServer(t)
	sess := chatRun(t, st)
	tell(t, srv, "run_1", "never mind")
	if ok, err := srv.cancelRunNow(t.Context(), "run_1", "alice"); err != nil || !ok {
		t.Fatalf("cancel: %v %v", ok, err)
	}
	if runs, err := st.ListRunsBySession(t.Context(), sess.ID, 10); err != nil || len(runs) != 1 {
		t.Fatalf("runs = %d, %v", len(runs), err)
	}
	if left := pendingTexts(t, srv, "run_1"); len(left) != 0 {
		t.Fatalf("still pending: %v", left)
	}
}

func TestMessageOutlivesARetry(t *testing.T) {
	srv, st, _, _ := attentionServer(t)
	runningRun(t, st, &domain.Run{ID: "run_1", WorkspaceID: "ws_default"})
	tell(t, srv, "run_1", "keep this")
	if run := failRun(t, srv, st, "run_1", domain.CodeAgentError); run.Status != domain.RunQueued {
		t.Fatalf("run = %s", run.Status)
	}
	if left := pendingTexts(t, srv, "run_1"); len(left) != 1 {
		t.Fatalf("pending = %v", left)
	}
}
