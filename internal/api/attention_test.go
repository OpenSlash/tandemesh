package api

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/store"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// attentionServer is a plane with one chat integration that counts sends.
func attentionServer(t *testing.T) (*Server, *store.Store, *stubChat, func() *Server) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "attention.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	chat := &stubChat{}
	reg := integration.NewRegistry()
	if err := reg.Register(&integration.Integration{
		Manifest: integration.Manifest{ID: "teams", Kind: integration.KindChat, Auth: integration.AuthBot, Capabilities: []integration.Capability{integration.CapSend}},
		Chat:     chat,
	}); err != nil {
		t.Fatal(err)
	}
	vault := testVault(t, st, integration.Credential{Provider: "teams", AccessToken: "tok"})
	// restart builds a second plane on the same database, as after a restart.
	restart := func() *Server {
		return New(config.Config{User: "alice", ApprovalKey: "k"}, st, nil, hub.New(), reg, vault, slog.New(slog.NewTextHandler(io.Discard, nil)))
	}
	return restart(), st, chat, restart
}

func attentionOf(t *testing.T, st *store.Store, runID string) *domain.Attention {
	t.Helper()
	run, err := st.GetRun(context.Background(), runID)
	if err != nil || run == nil {
		t.Fatalf("get run: %v", err)
	}
	return run.Attention
}

func TestApprovalOpensAndClearsAttention(t *testing.T) {
	srv, st, _, _ := attentionServer(t)
	ctx := context.Background()
	if err := st.CreateRun(ctx, &domain.Run{ID: "run_1", CreatedBy: "alice", Status: domain.RunWaitingApproval}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := st.CreateApproval(ctx, &domain.Approval{ID: "apr_1", RunID: "run_1", Tool: "bash", Command: "git push",
		Status: domain.ApprovalPending, RequestedAt: now, ExpiresAt: now.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if a := attentionOf(t, st, "run_1"); a == nil || a.Reason != domain.AttentionApproval || a.Ref != "apr_1" {
		t.Fatalf("attention = %+v", a)
	}
	ts := httptest.NewServer(srv.Router())
	defer ts.Close()
	list := getAt[struct {
		Items []domain.AttentionItem `json:"items"`
	}](t, ts.URL+"/api/v1/attention?mine=1")
	if len(list.Items) != 1 || list.Items[0].Owner != "alice" || list.Items[0].RunID != "run_1" || list.Items[0].Title != "git push" {
		t.Fatalf("attention list = %+v", list.Items)
	}
	if _, err := st.DecideApproval(ctx, "apr_1", domain.ApprovalApproved, "alice"); err != nil {
		t.Fatal(err)
	}
	if a := attentionOf(t, st, "run_1"); a != nil {
		t.Fatalf("attention after approval = %+v", a)
	}
}

func TestQuestionOpensAttentionOnceAndAnswerClearsIt(t *testing.T) {
	srv, st, chat, _ := attentionServer(t)
	ctx := context.Background()
	sess, err := st.CreateAgentSession(ctx, &domain.AgentSession{ID: "ses_1", WorkspaceID: "ws_default", AgentID: "agt", Mode: "chat", Title: "s"})
	if err != nil {
		t.Fatal(err)
	}
	run := &domain.Run{ID: "run_1", SessionID: sess.ID, Status: domain.RunRunning}
	if err := st.CreateRun(ctx, run); err != nil {
		t.Fatal(err)
	}
	q, err := st.CreateAgentQuestion(ctx, &domain.AgentQuestion{ID: "q_1", SessionID: sess.ID, RunID: run.ID, Question: "Which branch?"})
	if err != nil {
		t.Fatal(err)
	}
	srv.notifyQuestion(ctx, run, q)
	srv.notifyQuestion(ctx, run, q) // a repeated event
	if chat.calls != 1 {
		t.Fatalf("chat messages = %d, want 1", chat.calls)
	}
	got, err := st.GetAgentSession(ctx, sess.ID)
	if err != nil || got.Attention == nil || got.Attention.Reason != domain.AttentionQuestion {
		t.Fatalf("session attention = %+v, err %v", got.Attention, err)
	}
	if _, err := st.AnswerAgentQuestion(ctx, "q_1", "main"); err != nil {
		t.Fatal(err)
	}
	if a := attentionOf(t, st, "run_1"); a != nil {
		t.Fatalf("attention after answer = %+v", a)
	}
}

// Five failures of one automation are one item with a count and one chat
// message, even across a restart; a success closes it and the next failure
// tells the owner again.
func TestAutomationFailuresFold(t *testing.T) {
	srv, st, chat, restart := attentionServer(t)
	ctx := context.Background()
	if err := st.UpsertAutomation(ctx, &domain.Automation{ID: "auto_1", Name: "nightly", AgentID: "agt", CreatedBy: "alice"}); err != nil {
		t.Fatal(err)
	}
	base := time.Now().UTC()
	fail := func(srv *Server, i int) *domain.Run {
		run := &domain.Run{ID: "run_" + string(rune('a'+i)), AutomationID: "auto_1", Status: domain.RunFailed, CreatedAt: base.Add(time.Duration(i) * time.Second)}
		if err := st.CreateRun(ctx, run); err != nil {
			t.Fatal(err)
		}
		srv.notifyRunFailed(ctx, run, "boom")
		return run
	}
	for i := range 4 {
		fail(srv, i)
	}
	last := fail(restart(), 4)
	if chat.calls != 1 {
		t.Fatalf("chat messages = %d, want 1", chat.calls)
	}
	items, err := st.ListAttention(ctx, []string{"ws_default"})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Count != 5 || items[0].RunID != last.ID || items[0].Owner != "alice" {
		t.Fatalf("items = %+v", items)
	}
	if a := attentionOf(t, st, last.ID); a == nil || a.Reason != domain.AttentionFailed {
		t.Fatalf("latest run attention = %+v", a)
	}
	if a := attentionOf(t, st, "run_a"); a != nil {
		t.Fatalf("folded earlier run still asks: %+v", a)
	}

	ok := &domain.Run{ID: "run_ok", AutomationID: "auto_1", Status: domain.RunSucceeded, CreatedAt: base.Add(10 * time.Second)}
	if err := st.CreateRun(ctx, ok); err != nil {
		t.Fatal(err)
	}
	srv.runSucceeded(ctx, ok)
	if items, _ := st.ListAttention(ctx, []string{"ws_default"}); len(items) != 0 {
		t.Fatalf("items after success = %+v", items)
	}
	fail(srv, 11)
	if chat.calls != 2 {
		t.Fatalf("failure after success not sent: %d", chat.calls)
	}
}

// A run that lost its machine with no session to continue is announced
// once and closed when it starts again; one out of attempts is announced
// as failed; one that will resume is not announced.
func TestRequeuedRunsAreAnnounced(t *testing.T) {
	srv, st, chat, _ := attentionServer(t)
	ctx := context.Background()
	for _, id := range []string{"run_fresh", "run_resume", "run_out"} {
		if err := st.CreateRun(ctx, &domain.Run{ID: id, CreatedBy: "alice"}); err != nil {
			t.Fatal(err)
		}
		if _, ok, err := st.AssignRun(ctx, id, "mch_a", time.Now().Add(time.Minute)); err != nil || !ok {
			t.Fatalf("assign %s: %v %v", id, ok, err)
		}
	}
	if err := st.SetRunBackendSession(ctx, "run_resume", "sess_1"); err != nil {
		t.Fatal(err)
	}
	q, err := st.ReconcileMachine(ctx, "mch_a", store.RequeuePolicy{Now: time.Now(), MaxAttempts: 3})
	if err != nil || len(q) != 3 {
		t.Fatalf("reconcile = %+v, %v", q, err)
	}
	// Pretend run_out had used its attempts already.
	for i := range q {
		if q[i].Run.ID == "run_out" {
			q[i].Failed = true
		}
	}
	srv.AnnounceRequeued(ctx, q)
	srv.AnnounceRequeued(ctx, q)
	if chat.calls != 2 {
		t.Fatalf("chat messages = %d, want 2 (interrupted and failed, once each)", chat.calls)
	}
	unread := func() map[string]bool {
		items, _, err := st.ListNotifications(ctx, []string{"ws_default"}, "alice", true, store.Page{})
		if err != nil {
			t.Fatal(err)
		}
		keys := map[string]bool{}
		for _, n := range items {
			keys[n.Type+" "+n.Link] = true
		}
		return keys
	}
	if got := unread(); !got["run.interrupted /runs/run_fresh"] || !got["run.failed /runs/run_out"] || got["run.interrupted /runs/run_resume"] {
		t.Fatalf("unread = %v", got)
	}
	srv.runStarted(ctx, "run_fresh")
	if got := unread(); got["run.interrupted /runs/run_fresh"] {
		t.Fatalf("interrupted item still open after the run started: %v", got)
	}
}
