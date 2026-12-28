package gitops

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"
)

// giteaRepo is a repository on a Gitea or Forgejo server, which share an API.
type giteaRepo struct {
	base        string // the server's address, with the path it lives under
	owner, name string
	user, pass  string // what git signs in with
}

type giteaError struct {
	status  int
	message string
}

func (e giteaError) Error() string {
	return strings.TrimSpace(fmt.Sprintf("status %d %s", e.status, e.message))
}

var giteaClient = &http.Client{Timeout: 30 * time.Second}

// giteaRepo tells whether dir's origin is on a Gitea or Forgejo server. Such a
// server can have any name, so it is asked; github.com is not.
func (s *Service) giteaRepo(ctx context.Context, dir string) (giteaRepo, bool) {
	remote, err := s.remoteURL(ctx, dir)
	if err != nil {
		return giteaRepo{}, false
	}
	r, ok := parseGiteaRemote(remote)
	if !ok {
		return giteaRepo{}, false
	}
	var version struct {
		Version string `json:"version"`
	}
	err = r.call(ctx, http.MethodGet, "/version", nil, &version)
	var refused giteaError
	signIn := errors.As(err, &refused) && (refused.status == http.StatusUnauthorized || refused.status == http.StatusForbidden)
	if err != nil && !signIn {
		return giteaRepo{}, false
	}
	r.user, r.pass = s.credential(ctx, dir, r.base)
	if signIn {
		// A private server answers only those it knows.
		if r.pass == "" || r.call(ctx, http.MethodGet, "/version", nil, &version) != nil {
			return giteaRepo{}, false
		}
	}
	return r, version.Version != ""
}

// parseGiteaRemote reads the server and repository from a remote. A server
// reached over SSH is taken to have its site at the same name over HTTPS.
func parseGiteaRemote(remote string) (giteaRepo, bool) {
	remote = strings.TrimSpace(remote)
	if !strings.Contains(remote, "://") {
		// git@host:owner/repo.git; a Windows path has no user before its colon.
		host, path, ok := strings.Cut(remote, ":")
		if !ok || !strings.Contains(host, "@") {
			return giteaRepo{}, false
		}
		remote = "ssh://" + host + "/" + strings.TrimPrefix(path, "/")
	}
	u, err := url.Parse(remote)
	if err != nil || u.Hostname() == "" || strings.EqualFold(u.Hostname(), "github.com") {
		return giteaRepo{}, false
	}
	parts := strings.Split(strings.Trim(strings.TrimSuffix(strings.TrimSuffix(u.Path, "/"), ".git"), "/"), "/")
	if len(parts) < 2 || parts[len(parts)-2] == "" || parts[len(parts)-1] == "" {
		return giteaRepo{}, false
	}
	base := url.URL{Scheme: u.Scheme, Host: u.Host}
	switch u.Scheme {
	case "http", "https":
		base.Path = strings.Join(parts[:len(parts)-2], "/")
	case "ssh":
		base.Scheme, base.Host = "https", u.Hostname()
	default:
		return giteaRepo{}, false
	}
	return giteaRepo{base: strings.TrimRight(base.String(), "/"), owner: parts[len(parts)-2], name: parts[len(parts)-1]}, true
}

// credential is what git itself would sign in to address with, from the
// helpers the user set up. Nobody is there to answer a prompt.
func (s *Service) credential(ctx context.Context, dir, address string) (string, string) {
	runCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, s.Git, "-C", dir, "credential", "fill")
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never", "GIT_ASKPASS=", "SSH_ASKPASS=")
	cmd.Stdin = strings.NewReader("url=" + address + "\n\n")
	cmd.WaitDelay = 5 * time.Second
	out, err := cmd.Output()
	if err != nil {
		return "", ""
	}
	var user, pass string
	for _, line := range strings.Split(string(out), "\n") {
		key, value, _ := strings.Cut(strings.TrimRight(line, "\r"), "=")
		switch key {
		case "username":
			user = value
		case "password":
			pass = value
		}
	}
	return user, pass
}

func (r giteaRepo) call(ctx context.Context, method, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, r.base+"/api/v1"+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if r.pass != "" {
		req.SetBasicAuth(r.user, r.pass)
	}
	resp, err := giteaClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		var problem struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(raw, &problem) // The status says enough without it.
		return giteaError{status: resp.StatusCode, message: problem.Message}
	}
	return json.Unmarshal(raw, out)
}

func (r giteaRepo) path() string {
	return "/repos/" + url.PathEscape(r.owner) + "/" + url.PathEscape(r.name)
}

type giteaPull struct {
	URL    string `json:"html_url"`
	Title  string `json:"title"`
	State  string `json:"state"`
	Merged bool   `json:"merged"`
	Draft  bool   `json:"draft"`
	Head   struct {
		Ref  string `json:"ref"`
		Repo *struct {
			FullName string `json:"full_name"`
		} `json:"repo"`
	} `json:"head"`
}

// createGiteaPR opens a pull request whose title starts with WIP:, which is
// how these servers mark a draft: it cannot be merged until that is removed.
func (s *Service) createGiteaPR(ctx context.Context, dir string, r giteaRepo, branch, title, body string) (string, error) {
	if r.pass == "" {
		return "", fmt.Errorf("git has no saved sign-in for %s on this machine, so the pull request must be opened there by hand from branch %s", r.base, branch)
	}
	var repo struct {
		DefaultBranch string `json:"default_branch"`
	}
	if err := r.call(ctx, http.MethodGet, r.path(), nil, &repo); err != nil {
		return "", fmt.Errorf("read %s/%s on %s: %w", r.owner, r.name, r.base, err)
	}
	if title == "" {
		out, err := s.run(ctx, dir, "log", "-1", "--pretty=%s")
		if err != nil {
			return "", err
		}
		title = strings.TrimSpace(out)
	}
	var pull giteaPull
	err := r.call(ctx, http.MethodPost, r.path()+"/pulls", map[string]string{
		"title": "WIP: " + title, "body": body, "head": branch, "base": repo.DefaultBranch,
	}, &pull)
	var refused giteaError
	if errors.As(err, &refused) && refused.status == http.StatusConflict {
		// An open pull request for the branch already shows what was pushed.
		if state, stateErr := r.pullStatus(ctx, branch); stateErr == nil && state.State == "open" {
			return state.URL, nil
		}
	}
	if err != nil {
		return "", fmt.Errorf("open a pull request on %s: %w", r.base, err)
	}
	return pull.URL, nil
}

// pullStatus finds the branch's pull request among those changed last; an
// open one wins over those that ended.
func (r giteaRepo) pullStatus(ctx context.Context, branch string) (PRState, error) {
	var pulls []giteaPull
	if err := r.call(ctx, http.MethodGet, r.path()+"/pulls?state=all&sort=recentupdate&limit=50", nil, &pulls); err != nil {
		return PRState{}, fmt.Errorf("read pull requests on %s: %w", r.base, err)
	}
	var found *PRState
	for _, p := range pulls {
		if p.Head.Ref != branch || p.Head.Repo == nil || !strings.EqualFold(p.Head.Repo.FullName, r.owner+"/"+r.name) {
			continue
		}
		state := PRState{URL: p.URL, State: p.State, Draft: p.Draft, Title: p.Title}
		if p.Merged {
			state.State = "merged"
		}
		if state.State == "open" {
			return state, nil
		}
		if found == nil {
			found = &state
		}
	}
	if found == nil {
		return PRState{}, fmt.Errorf("no pull request for %s on %s", branch, r.base)
	}
	return *found, nil
}
