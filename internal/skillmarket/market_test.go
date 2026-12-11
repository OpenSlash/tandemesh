package skillmarket

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFetchRemoteCatalog(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]Entry{{
			ID: "remote", Name: "remote-skill", Description: "from remote",
			Version: "1.0.0", Author: "test", Tags: []string{"remote"}, Body: "# Remote",
		}})
	}))
	defer server.Close()

	entries, err := FetchCatalog(context.Background(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name != "remote-skill" || entries[0].Source != "url" {
		t.Fatalf("entries = %+v", entries)
	}
}

func TestParseRepo(t *testing.T) {
	for in, want := range map[string]string{
		"acme/skills":                                    "acme/skills",
		" https://github.com/acme/skills/ ":              "acme/skills",
		"https://github.com/acme/skills.git":             "acme/skills",
		"git@github.com:acme/skills.git":                 "acme/skills",
		"github.com/acme/my.skills/tree/main/skills/pdf": "acme/my.skills",
		"https://github.com/acme/skills?tab=readme":      "acme/skills",
		"acme":                           "",
		"https://gitlab.com/acme/skills": "",
		"../acme":                        "",
		"acme/..":                        "",
	} {
		if got := ParseRepo(in); got != want {
			t.Errorf("ParseRepo(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBeside(t *testing.T) {
	var files []node
	for _, p := range []string{"README.md", "SKILL.md", "scripts/run.py", "pdf/SKILL.md", "pdf/scripts/a.py", "pdfs/x.md"} {
		files = append(files, node{Path: p})
	}
	if got := strings.Join(names(beside(files, "pdf/SKILL.md")), ","); got != "scripts/a.py" {
		t.Errorf("nested skill brings %s", got)
	}
	if got := strings.Join(names(beside(files, "SKILL.md")), ","); got != "scripts/run.py" {
		t.Errorf("skill at the top brings %s", got)
	}
}

func TestParseLocation(t *testing.T) {
	want := location{"acme/skills", "main", "a b/SKILL.md"}
	for _, address := range []string{
		"https://raw.githubusercontent.com/acme/skills/main/a%20b/SKILL.md",
		"https://raw.githubusercontent.com/acme/skills/refs/heads/main/a%20b/SKILL.md",
		"https://github.com/acme/skills/blob/main/a%20b/SKILL.md?plain=1",
		"https://github.com/acme/skills/tree/main/a%20b",
	} {
		if got, ok := parseLocation(address); !ok || got != want {
			t.Errorf("parseLocation(%q) = %+v %v", address, got, ok)
		}
	}
	for _, address := range []string{"https://example.com/SKILL.md", "https://github.com/acme/skills", "https://github.com/acme/skills/issues/1/x"} {
		if got, ok := parseLocation(address); ok {
			t.Errorf("parseLocation(%q) = %+v, want none", address, got)
		}
	}
}
