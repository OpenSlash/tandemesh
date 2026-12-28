package gitops

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseGiteaRemote(t *testing.T) {
	cases := []struct {
		remote, base, repo string
	}{
		{"https://codeberg.org/acme/api.git", "https://codeberg.org", "acme/api"},
		{"http://git.lan:3000/acme/api", "http://git.lan:3000", "acme/api"},
		{"https://example.com/gitea/acme/api.git", "https://example.com/gitea", "acme/api"},
		{"https://dana:secret@codeberg.org/acme/api.git", "https://codeberg.org", "acme/api"},
		{"git@codeberg.org:acme/api.git", "https://codeberg.org", "acme/api"},
		{"ssh://git@git.lan:2222/acme/api.git", "https://git.lan", "acme/api"},
		{"https://github.com/acme/api.git", "", ""},
		{"git@github.com:acme/api.git", "", ""},
		{"/srv/git/acme/api.git", "", ""},
		{`C:\git\acme\api.git`, "", ""},
		{"https://codeberg.org/api.git", "", ""},
	}
	for _, c := range cases {
		t.Run(c.remote, func(t *testing.T) {
			r, ok := parseGiteaRemote(c.remote)
			if ok != (c.base != "") {
				t.Fatalf("ok = %v", ok)
			}
			if ok && (r.base != c.base || r.owner+"/"+r.name != c.repo) {
				t.Fatalf("got %s %s/%s, want %s %s", r.base, r.owner, r.name, c.base, c.repo)
			}
		})
	}
}

// giteaServer answers like Gitea for acme/api, whose default branch is trunk.
type giteaServer struct {
	*httptest.Server
	private bool
	pulls   string
	created map[string]string
}

func newGiteaServer(t *testing.T) *giteaServer {
	t.Helper()
	g := &giteaServer{pulls: "[]"}
	g.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, _ := r.BasicAuth()
		known := user == "dana" && pass == "token"
		switch {
		case r.URL.Path == "/api/v1/version" && (known || !g.private):
			fmt.Fprint(w, `{"version":"1.24.0"}`)
		case !known:
			w.WriteHeader(http.StatusForbidden)
		case r.URL.Path == "/api/v1/repos/acme/api":
			fmt.Fprint(w, `{"default_branch":"trunk"}`)
		case r.URL.Path == "/api/v1/repos/acme/api/pulls" && r.Method == http.MethodGet:
			fmt.Fprint(w, g.pulls)
		case r.URL.Path == "/api/v1/repos/acme/api/pulls":
			if g.pulls != "[]" {
				w.WriteHeader(http.StatusConflict)
				fmt.Fprint(w, `{"message":"pull request already exists for these targets"}`)
				return
			}
			if err := json.NewDecoder(r.Body).Decode(&g.created); err != nil {
				t.Error(err)
			}
			w.WriteHeader(http.StatusCreated)
			fmt.Fprint(w, `{"html_url":"https://git.example/acme/api/pulls/4"}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(g.Close)
	return g
}

// giteaWork is a checkout of acme/api on branch feature. Only the sign-in
// saved here counts, never the one of whoever runs the test.
func giteaWork(t *testing.T, server string, signedIn bool) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	root := t.TempDir()
	config := filepath.Join(root, "gitconfig")
	if err := os.WriteFile(config, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", config)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	work := filepath.Join(root, "work")
	git(t, root, "init", "-b", "feature", work)
	git(t, work, "config", "user.name", "Test")
	git(t, work, "config", "user.email", "test@example.com")
	git(t, work, "remote", "add", "origin", server+"/acme/api.git")
	git(t, work, "commit", "--allow-empty", "-m", "Fix paging")
	if signedIn {
		u, err := url.Parse(server)
		if err != nil {
			t.Fatal(err)
		}
		saved := filepath.Join(root, "saved")
		if err := os.WriteFile(saved, []byte("http://dana:token@"+u.Host+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		git(t, work, "config", "credential.helper", "store --file='"+filepath.ToSlash(saved)+"'")
	}
	return work
}

func TestGiteaOpensADraft(t *testing.T) {
	g := newGiteaServer(t)
	work := giteaWork(t, g.URL, true)
	got, err := New().CreateDraftPR(t.Context(), work, "Fix the bug", "It was off by one.")
	if err != nil || got != "https://git.example/acme/api/pulls/4" {
		t.Fatalf("create = %q, %v", got, err)
	}
	want := map[string]string{"title": "WIP: Fix the bug", "body": "It was off by one.", "head": "feature", "base": "trunk"}
	for key, value := range want {
		if g.created[key] != value {
			t.Errorf("%s = %q, want %q", key, g.created[key], value)
		}
	}
}

func TestGiteaTitlesADraftByItsCommit(t *testing.T) {
	g := newGiteaServer(t)
	g.private = true
	if _, err := New().CreatePR(t.Context(), giteaWork(t, g.URL, true)); err != nil {
		t.Fatal(err)
	}
	if g.created["title"] != "WIP: Fix paging" {
		t.Fatalf("title = %q", g.created["title"])
	}
}

func TestGiteaReusesAnOpenPullRequest(t *testing.T) {
	g := newGiteaServer(t)
	g.pulls = `[{"html_url":"https://git.example/acme/api/pulls/2","state":"open","head":{"ref":"feature","repo":{"full_name":"acme/api"}}}]`
	got, err := New().CreatePR(t.Context(), giteaWork(t, g.URL, true))
	if err != nil || got != "https://git.example/acme/api/pulls/2" {
		t.Fatalf("create = %q, %v", got, err)
	}
}

func TestGiteaWithoutASignInSaysSo(t *testing.T) {
	g := newGiteaServer(t)
	_, err := New().CreatePR(t.Context(), giteaWork(t, g.URL, false))
	if err == nil || !strings.Contains(err.Error(), "no saved sign-in") {
		t.Fatalf("err = %v", err)
	}
}

func TestGiteaPullRequestState(t *testing.T) {
	pull := func(n int, ref, repo, state string, merged bool) string {
		return fmt.Sprintf(`{"html_url":"pulls/%d","state":%q,"merged":%v,"draft":true,"title":"WIP: x","head":{"ref":%q,"repo":{"full_name":%q}}}`, n, state, merged, ref, repo)
	}
	cases := []struct {
		name, pulls, url, state string
	}{
		{"open wins", pull(1, "feature", "acme/api", "closed", false) + "," + pull(2, "feature", "acme/api", "open", false), "pulls/2", "open"},
		{"merged", pull(3, "feature", "acme/api", "closed", true), "pulls/3", "merged"},
		{"same branch of a fork", pull(4, "feature", "bob/api", "open", false), "", ""},
		{"deleted fork", `{"state":"open","head":{"ref":"feature","repo":null}}`, "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g := newGiteaServer(t)
			g.pulls = "[" + c.pulls + "]"
			got, err := New().PRStatus(t.Context(), giteaWork(t, g.URL, true))
			if (err == nil) != (c.url != "") || got.URL != c.url || got.State != c.state {
				t.Fatalf("status = %+v, %v", got, err)
			}
		})
	}
}
