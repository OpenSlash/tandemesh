package store

import (
	"path/filepath"
	"testing"
)

func TestTaskFieldsRoundTrip(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "task-fields.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := t.Context()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := st.ReplaceTaskFields(ctx, "task_1", "jira", map[string][]string{
		"priority":   {"High"},
		"components": {"API", "Web"},
	}); err != nil {
		t.Fatal(err)
	}
	items, err := st.ListTaskFields(ctx, "task_1")
	if err != nil || len(items) != 3 {
		t.Fatalf("items = %+v, err = %v", items, err)
	}
	if err := st.ReplaceTaskFields(ctx, "task_1", "jira", nil); err != nil {
		t.Fatal(err)
	}
	items, _ = st.ListTaskFields(ctx, "task_1")
	if len(items) != 0 {
		t.Fatalf("items = %+v", items)
	}
}

func TestMergeTaskFieldsKeepsOtherKeys(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "task-fields.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := t.Context()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := st.ReplaceTaskFields(ctx, "task_1", "jira", map[string][]string{
		"priority":     {"High"},
		"components":   {"API"},
		"Story Points": {"5"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.MergeTaskFields(ctx, "task_1", "jira", map[string][]string{"priority": {"Low"}}); err != nil {
		t.Fatal(err)
	}
	items, err := st.ListTaskFields(ctx, "task_1")
	if err != nil || len(items) != 3 {
		t.Fatalf("items = %+v, err = %v", items, err)
	}
	got := map[string]string{}
	for _, item := range items {
		got[item.Key] = item.Value
	}
	if got["priority"] != "Low" || got["components"] != "API" || got["Story Points"] != "5" {
		t.Fatalf("items = %+v", items)
	}
	if err := st.MergeTaskFields(ctx, "task_1", "jira", nil); err != nil {
		t.Fatal(err)
	}
	items, _ = st.ListTaskFields(ctx, "task_1")
	if len(items) != 3 {
		t.Fatalf("empty merge changed items: %+v", items)
	}
}

func TestSyncTaskFieldsClearsStandardKeysAndKeepsCustom(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "task-fields.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := t.Context()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := st.ReplaceTaskFields(ctx, "task_1", "jira", map[string][]string{
		"priority": {"High"}, "components": {"API"}, "fixVersions": {"1.2"}, "Story Points": {"5"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.SyncTaskFields(ctx, "task_1", "jira", []string{"priority", "components", "fixVersions"},
		map[string][]string{"priority": {"Low"}}); err != nil {
		t.Fatal(err)
	}
	items, err := st.ListTaskFields(ctx, "task_1")
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]string{}
	for _, item := range items {
		values[item.Key] = item.Value
	}
	if values["priority"] != "Low" || values["components"] != "" || values["fixVersions"] != "" || values["Story Points"] != "5" {
		t.Fatalf("fields = %+v", values)
	}
}
