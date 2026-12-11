package skillmarket

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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

func TestExtraFiles(t *testing.T) {
	files := []string{"README.md", "SKILL.md", "scripts/run.py", "pdf/SKILL.md", "pdf/LICENSE.txt", "pdf/scripts/a.py", "pdf/forms.md", "pdfs/x.md"}
	if n := extraFiles(files, "pdf/SKILL.md"); n != 2 {
		t.Errorf("nested skill = %d, want 2", n)
	}
	if n := extraFiles(files, "SKILL.md"); n != 1 {
		t.Errorf("skill at the top = %d, want 1", n)
	}
}
