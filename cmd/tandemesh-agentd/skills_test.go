package main

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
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

	catalog, names := runSkills(r, localSkillDirs(runDir), skillDir, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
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

func TestSkillFilesAreFetchedOnce(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("LocalAppData", t.TempDir())
	want := []domain.SkillFile{{Path: "scripts/run.sh", Executable: true, Content: []byte("#!/bin/sh\n")}, {Path: "logo.png", Content: []byte{0xff, 0, 1}}}
	for i := range want {
		want[i].Sum()
	}
	fetched := 0
	plane := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/agentd/runs/run_1/skills/skl_1" {
			http.NotFound(w, r)
			return
		}
		fetched++
		_ = json.NewEncoder(w).Encode(map[string]any{"files": want})
	}))
	defer plane.Close()
	doc := skillDoc{ID: "skl_1", Name: "pdf", Body: "body", FilesChecksum: domain.SkillFilesChecksum(want)}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	for range 2 {
		dir := t.TempDir()
		runSkills(&run{ID: "run_1", SkillDocs: []skillDoc{doc}}, nil, dir, func(d skillDoc) ([]domain.SkillFile, error) {
			return skillFiles(t.Context(), http.DefaultClient, plane.URL, "run_1", d)
		}, log)
		for _, f := range want {
			path := filepath.Join(dir, "pdf", filepath.FromSlash(f.Path))
			got, err := os.ReadFile(path)
			if err != nil || string(got) != string(f.Content) {
				t.Fatalf("%s = %q %v", f.Path, got, err)
			}
			if info, _ := os.Stat(path); runtime.GOOS != "windows" && info.Mode()&0o100 != 0 != f.Executable {
				t.Fatalf("%s mode = %v", f.Path, info.Mode())
			}
		}
	}
	if fetched != 1 {
		t.Fatalf("fetched %d times, want once", fetched)
	}
	doc.FilesChecksum = strings.Repeat("0", 64)
	if _, err := skillFiles(t.Context(), http.DefaultClient, plane.URL, "run_1", doc); err == nil {
		t.Fatal("files that are not the expected ones were taken")
	}
}

func TestRunSkillsStayInTheCheckoutUnseenByGit(t *testing.T) {
	repo := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	dir, remove := runSkillDir(repo, "run_1")
	if err := os.WriteFile(filepath.Join(dir, "x"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if rel, err := filepath.Rel(repo, dir); err != nil || !filepath.IsLocal(rel) {
		t.Fatalf("dir = %s, want it in %s", dir, repo)
	}
	out, err := exec.Command("git", "-C", repo, "status", "--porcelain").CombinedOutput()
	if err != nil || len(out) != 0 {
		t.Fatalf("git status = %q %v", out, err)
	}
	// Another run in the same checkout keeps its own.
	other, removeOther := runSkillDir(repo, "run_2")
	remove()
	if _, err := os.Stat(other); err != nil {
		t.Fatal("removing one run's skills took another's")
	}
	removeOther()
	if _, err := os.Stat(filepath.Join(repo, ".tandemesh")); !os.IsNotExist(err) {
		t.Fatalf(".tandemesh was left behind: %v", err)
	}
	if dir, _ := runSkillDir(t.TempDir(), "run_1"); !strings.HasPrefix(dir, os.TempDir()) {
		t.Fatalf("without a checkout = %s", dir)
	}
}
