package store

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestTaskWithoutLabelsHasAnEmptyList(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "labels.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	task, err := st.EnsureTaskIn(ctx, "ws_default", domain.WorkRef{Provider: "local", Instance: "ws_default", Type: "task", ID: "1"}, domain.Snapshot{Title: "No labels"})
	if err != nil {
		t.Fatal(err)
	}
	if task, err = st.GetTask(ctx, task.ID); err != nil {
		t.Fatal(err)
	}
	if task.Labels == nil {
		t.Fatal("labels are null in the API")
	}
}
