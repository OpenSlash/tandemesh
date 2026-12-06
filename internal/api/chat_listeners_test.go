package api

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/store"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func TestChatPressDecidesOnceAndReportsLaterPresses(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "chat.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := context.Background()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	run := &domain.Run{ID: "run_1", Work: domain.WorkRef{Provider: "manual", ID: "1"}, Status: domain.RunRunning, CreatedAt: time.Now().UTC()}
	if err := st.CreateRun(ctx, run); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateApproval(ctx, &domain.Approval{
		ID: "apr_1", RunID: run.ID, Tool: "bash", Command: "git push", Risk: "high",
		Status: domain.ApprovalPending, RequestedAt: time.Now().UTC(), ExpiresAt: time.Now().UTC().Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	srv := New(config.Config{}, st, nil, hub.New(), testRegistry(), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))

	text := srv.decideFromChat(ctx, "slack", integration.ChatAction{ApprovalID: "apr_1", Decision: "approved", User: "alice"})
	if text != "Approved bash by slack:alice" {
		t.Fatalf("first press = %q", text)
	}
	got, _ := st.GetApproval(ctx, "apr_1")
	if got.Status != domain.ApprovalApproved {
		t.Fatalf("approval = %+v", got)
	}
	// Someone pressing Deny on another copy of the card does not undo it.
	text = srv.decideFromChat(ctx, "feishu", integration.ChatAction{ApprovalID: "apr_1", Decision: "denied", User: "ou_1"})
	if !strings.HasPrefix(text, "Already approved") {
		t.Fatalf("second press = %q", text)
	}
	if got, _ := st.GetApproval(ctx, "apr_1"); got.Status != domain.ApprovalApproved {
		t.Fatalf("approval after second press = %+v", got)
	}
}

func TestPatchingTheAppTokenKeepsTheDefaultCopyInStep(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "patch.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := context.Background()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	vault := testVault(t, st)
	srv := New(config.Config{}, st, nil, hub.New(), testRegistry(), vault, slog.New(slog.NewTextHandler(io.Discard, nil)))
	conn := &domain.Connection{ID: "conn_1", Provider: "slack", Enabled: true}
	for _, subject := range []string{conn.ID, "default"} {
		if err := vault.Put(ctx, integration.Credential{Provider: "slack", Subject: subject, AccessToken: "xoxb-1"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := srv.patchConnectionFields(ctx, conn, map[string]string{"appToken": " xapp-1 "}); err != nil {
		t.Fatal(err)
	}
	for _, subject := range []string{conn.ID, "default"} {
		cred, _, _ := vault.Ensure(ctx, "slack", subject)
		if cred.Fields["appToken"] != "xapp-1" || cred.AccessToken != "xoxb-1" {
			t.Fatalf("%s credential = %+v", subject, cred.Fields)
		}
	}
	if err := srv.patchConnectionFields(ctx, conn, map[string]string{"token": "x"}); err == nil {
		t.Fatal("the bot token was patched as a field")
	}
	if err := st.UpsertConnection(ctx, conn); err != nil {
		t.Fatal(err)
	}
	if targets := srv.chatListenTargets(ctx); len(targets) != 1 {
		t.Fatalf("listen targets = %d", len(targets))
	}
}
