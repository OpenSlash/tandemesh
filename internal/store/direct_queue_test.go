package store

import (
	"github.com/OpenSlash/tandemesh/internal/domain"
	"path/filepath"
	"testing"
)

func TestDirectQueueRestart(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "queue.db")
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	open := func() *Store { db, err := Open(path); check(err); check(db.Migrate(ctx)); return db }
	db := open()
	check(db.CreateConversation(ctx, &domain.Conversation{ID: "c", HostID: "h", Status: "active"}))
	for _, id := range []string{"a", "b", "c", "b"} {
		check(db.EnqueueDirect(ctx, "c", id, id))
	}
	check(db.MoveDirectInput(ctx, "c", "a", "queued", "sending"))
	if db.MoveDirectInput(ctx, "c", "a", "queued", "cancelled") == nil {
		t.Fatal("cancelled claimed input")
	}
	check(db.MoveDirectInput(ctx, "c", "b", "queued", "cancelled"))
	check(db.Close())
	db = open()
	defer db.Close()
	check(db.RecoverDirectQueue(ctx, "c"))
	check(db.EnqueueDirect(ctx, "c", "b", "b"))
	q, err := db.DirectQueue(ctx, "c")
	check(err)
	if len(q) != 2 || q[0].ID != "a" || q[0].State != "uncertain" || q[1].ID != "c" || q[1].State != "queued" {
		t.Fatalf("after restart %+v", q)
	}
	check(db.DeleteConversation(ctx, "c"))
	q, err = db.DirectQueue(ctx, "c")
	check(err)
	if len(q) != 0 {
		t.Fatal(q)
	}
}
