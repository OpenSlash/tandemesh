package store

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func invite(t *testing.T, st *Store, id string, now time.Time) {
	t.Helper()
	g := &domain.Guest{ID: id, WorkspaceID: "ws_default", Name: "Robin", Role: domain.GuestViewer,
		InviteExpiresAt: now.Add(time.Hour), ExpiresAt: now.Add(48 * time.Hour), CreatedAt: now}
	if err := st.CreateGuest(t.Context(), g, "invite-"+id); err != nil {
		t.Fatal(err)
	}
}

func TestInvitationWorksForOneDevice(t *testing.T) {
	st, now := testStore(t), time.Now()
	invite(t, st, "a", now)
	var wg sync.WaitGroup
	results := make([]error, 8)
	for i := range results {
		wg.Go(func() {
			_, results[i] = st.AcceptInvitation(t.Context(), "invite-a", "token-"+string(rune('0'+i)), "Laptop", now)
		})
	}
	wg.Wait()
	joined := 0
	for _, err := range results {
		if err == nil {
			joined++
		} else if !errors.Is(err, ErrNotFound) {
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if joined != 1 {
		t.Fatalf("%d devices joined with one invitation", joined)
	}
}

func TestGuestAccessEnds(t *testing.T) {
	for name, end := range map[string]struct {
		after time.Duration
		act   func(t *testing.T, st *Store, now time.Time)
	}{
		"expired": {after: 49 * time.Hour},
		"revoked": {act: func(t *testing.T, st *Store, now time.Time) {
			if err := st.RevokeGuest(t.Context(), "ws_default", "a", now); err != nil {
				t.Fatal(err)
			}
		}},
		"workspace stopped": {act: func(t *testing.T, st *Store, _ time.Time) {
			if _, err := st.db.ExecContext(t.Context(), `UPDATE workspaces SET disabled_at_ms = 1 WHERE id = 'ws_default'`); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			st, now := testStore(t), time.Now()
			invite(t, st, "a", now)
			if _, err := st.AcceptInvitation(t.Context(), "invite-a", "token", "Laptop", now); err != nil {
				t.Fatal(err)
			}
			if _, err := st.GuestByToken(t.Context(), "token", now); err != nil {
				t.Fatalf("access should work before it ends: %v", err)
			}
			if end.act != nil {
				end.act(t, st, now)
			}
			if _, err := st.GuestByToken(t.Context(), "token", now.Add(end.after)); !errors.Is(err, ErrNotFound) {
				t.Fatalf("access still works: %v", err)
			}
		})
	}
}

func TestUnusedInvitationExpires(t *testing.T) {
	st, now := testStore(t), time.Now()
	invite(t, st, "a", now)
	if _, err := st.OpenInvitation(t.Context(), "invite-a", now.Add(2*time.Hour)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expired invitation opens: %v", err)
	}
	if _, err := st.AcceptInvitation(t.Context(), "invite-a", "token", "", now.Add(2*time.Hour)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expired invitation is accepted: %v", err)
	}
}

func TestGuestIsRevokedOnlyFromItsWorkspace(t *testing.T) {
	st, now := testStore(t), time.Now()
	invite(t, st, "a", now)
	if err := st.RevokeGuest(t.Context(), "ws_other", "a", now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("revoked from another workspace: %v", err)
	}
}
