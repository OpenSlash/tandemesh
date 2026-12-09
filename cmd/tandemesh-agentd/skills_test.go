package main

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunSkillsListsWorkspaceSkillsFirst(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	runDir := t.TempDir()
	local := filepath.Join(runDir, ".agents", "skills", "review")
	if err := os.MkdirAll(local, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(local, "SKILL.md"), []byte("---\nname: review\ndescription: local copy\n---\nlocal body"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(runDir, ".agents", "skills", "deploy"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runDir, ".agents", "skills", "deploy", "SKILL.md"), []byte("---\nname: deploy\ndescription: ship it\n---\nsteps"), 0o644); err != nil {
		t.Fatal(err)
	}
	skillDir := t.TempDir()
	r := &run{ID: "run_1", SkillDocs: []skillDoc{{Name: "review", Description: "workspace copy", Body: "workspace body"}}}

	catalog, names := runSkills(r, runDir, skillDir, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if strings.Join(names, ",") != "review,deploy" {
		t.Fatalf("names = %v", names)
	}
	if !strings.Contains(catalog, "review: workspace copy") || strings.Contains(catalog, "local copy") || strings.Contains(catalog, "workspace body") {
		t.Fatalf("catalog = %q", catalog)
	}
	body, err := os.ReadFile(filepath.Join(skillDir, "review", "SKILL.md"))
	if err != nil || !strings.Contains(string(body), "workspace body") {
		t.Fatalf("saved skill = %q err=%v", body, err)
	}
}
