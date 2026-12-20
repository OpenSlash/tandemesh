package store

import (
	"context"
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// checkActivityRevision saves an activity, a newer revision and a replayed
// older one: the stored entry is the newest, whatever the database.
func checkActivityRevision(t *testing.T, st *Store, conversation string) {
	t.Helper()
	ctx := context.Background()
	save := func(revision int, title string) {
		t.Helper()
		a := domain.DirectActivity{ID: "01ARZ3NDEKTSV4RRFFQ69G5FAV", Revision: revision, Source: "native", Kind: "tool", Title: title, Status: "started"}
		if err := st.SaveDirectActivity(ctx, conversation, "turn", a); err != nil {
			t.Fatalf("save revision %d: %v", revision, err)
		}
	}
	save(1, "first")
	save(3, "newest")
	save(2, "replayed")
	items, err := st.ListConversationMessages(ctx, conversation, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.Kind == "activity" {
			if !strings.Contains(item.Text, "newest") {
				t.Fatalf("stored activity = %s", item.Text)
			}
			return
		}
	}
	t.Fatalf("no activity among %d messages", len(items))
}

func TestDirectActivityKeepsTheNewestRevision(t *testing.T) {
	checkActivityRevision(t, testStore(t), "conv_activity")
}
