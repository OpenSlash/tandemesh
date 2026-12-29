package store

import (
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestTaskWithoutLabelsReadsAnEmptyList(t *testing.T) {
	ctx := t.Context()
	st := testStore(t)
	task, err := st.EnsureTask(ctx, domain.WorkRef{Provider: "automation", Instance: "ws_default", Type: "schedule", ID: "auto_1"}, domain.Snapshot{Title: "nightly check"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := st.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Labels == nil {
		t.Fatal("labels = nil, want an empty list")
	}
}
