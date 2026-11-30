package api

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/integration"
	"github.com/OpenSlash/tandemesh/internal/store"
)

type stubApprover struct {
	ref     string
	err     error
	cards   int
	updated string
}

func (s *stubApprover) RequestApproval(context.Context, integration.Credential, integration.ApprovalCard) (string, error) {
	s.cards++
	return s.ref, s.err
}
func (s *stubApprover) Send(context.Context, integration.Credential, integration.ChatMessage) (string, error) {
	return "", nil
}
func (s *stubApprover) Update(_ context.Context, _ integration.Credential, ref string, _ integration.ChatMessage) error {
	s.updated = ref
	return nil
}

func TestNotifyApprovalFansOutByCapability(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "notify.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := context.Background()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	approval := &domain.Approval{
		ID: "apr_1", RunID: "run_1", Tool: "bash", Command: "git push", Risk: "high",
		Status: domain.ApprovalPending, RequestedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour),
	}
	if err := st.CreateApproval(ctx, approval); err != nil {
		t.Fatal(err)
	}

	caps := []integration.Capability{integration.CapSend, integration.CapApprove}
	unconfigured := &stubApprover{err: integration.ErrNotConfigured}
	posted := &stubApprover{ref: "C1:42"}
	disconnected := &stubApprover{ref: "never"}
	reg := integration.NewRegistry()
	for id, a := range map[string]*stubApprover{"alpha": unconfigured, "beta": posted, "gamma": disconnected} {
		if err := reg.Register(&integration.Integration{
			Manifest: integration.Manifest{ID: id, Kind: integration.KindChat, Auth: integration.AuthBot, Capabilities: caps},
			Chat:     a, Approver: a,
		}); err != nil {
			t.Fatal(err)
		}
	}
	vault := testVault(t, st,
		integration.Credential{Provider: "alpha", AccessToken: "a"},
		integration.Credential{Provider: "beta", AccessToken: "b"},
	)
	srv := New(config.Config{ApprovalKey: "k"}, st, nil, hub.New(), reg, vault, slog.New(slog.NewTextHandler(io.Discard, nil)))

	srv.notifyApproval(ctx, approval)
	if unconfigured.cards != 1 || posted.cards != 1 || disconnected.cards != 0 {
		t.Fatalf("cards alpha=%d beta=%d gamma=%d", unconfigured.cards, posted.cards, disconnected.cards)
	}
	if approval.MessageRef != "beta/C1:42" {
		t.Fatalf("messageRef = %q", approval.MessageRef)
	}
	srv.updateApprovalCard(ctx, approval, "alice", domain.ApprovalApproved)
	if posted.updated != "C1:42" || unconfigured.updated != "" {
		t.Fatalf("updated beta=%q alpha=%q", posted.updated, unconfigured.updated)
	}
}
