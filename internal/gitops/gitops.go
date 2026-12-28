// Package gitops runs local git operations for a session worktree.
package gitops

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/brand"
)

// Service executes git against a local directory.
type Service struct {
	Git           string
	GH            string
	Glab          string
	BitbucketUser string
	BitbucketPass string
	BitbucketAPI  string
}

type Commit struct {
	Hash    string `json:"hash"`
	Subject string `json:"subject"`
	Author  string `json:"author"`
	At      string `json:"at"`
}

// Status describes the current worktree state.
type Status struct {
	Branch     string   `json:"branch"`
	Clean      bool     `json:"clean"`
	Changes    []string `json:"changes"`
	LastCommit string   `json:"lastCommit,omitempty"`
	Commits    []Commit `json:"commits"`
}

// New resolves the git executable from TANDEMESH_GIT or PATH.
func New() *Service {
	git := os.Getenv("TANDEMESH_GIT")
	if git == "" {
		git = "git"
	}
	gh := os.Getenv("TANDEMESH_GH")
	if gh == "" {
		gh = "gh"
	}
	glab := os.Getenv("TANDEMESH_GLAB")
	if glab == "" {
		glab = "glab"
	}
	api := os.Getenv("TANDEMESH_BITBUCKET_API")
	if api == "" {
		api = "https://api.bitbucket.org/2.0"
	}
	return &Service{
		Git: git, GH: gh, Glab: glab,
		BitbucketUser: os.Getenv("TANDEMESH_BITBUCKET_USERNAME"),
		BitbucketPass: os.Getenv("TANDEMESH_BITBUCKET_APP_PASSWORD"),
		BitbucketAPI:  api,
	}
}

func (s *Service) run(ctx context.Context, dir string, args ...string) (string, error) {
	runCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, s.Git, append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// Inspect returns branch, changed paths and the last commit.
func (s *Service) Inspect(ctx context.Context, dir string) (Status, error) {
	status := Status{Changes: []string{}}
	branch, err := s.run(ctx, dir, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return status, err
	}
	status.Branch = strings.TrimSpace(branch)
	raw, err := s.run(ctx, dir, "status", "--porcelain")
	if err != nil {
		return status, err
	}
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		status.Changes = append(status.Changes, strings.TrimSpace(line))
	}
	status.Clean = len(status.Changes) == 0
	if log, err := s.run(ctx, dir, "log", "-1", "--oneline"); err == nil {
		status.LastCommit = strings.TrimSpace(log)
	}
	if raw, err := s.run(ctx, dir, "log", "-10", "--pretty=format:%h%x1f%s%x1f%an%x1f%aI"); err == nil {
		status.Commits = parseCommits(raw)
	}
	return status, nil
}

func parseCommits(raw string) []Commit {
	out := []Commit{}
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		parts := strings.Split(line, "\x1f")
		if len(parts) != 4 {
			continue
		}
		out = append(out, Commit{Hash: parts[0], Subject: parts[1], Author: parts[2], At: parts[3]})
	}
	return out
}

// PRState describes a pull request.
type PRState struct {
	URL   string `json:"url"`
	State string `json:"state"`
	Draft bool   `json:"draft"`
	Title string `json:"title,omitempty"`
}

// PRStatus reads the pull request state for the current branch.
func (s *Service) PRStatus(ctx context.Context, dir string) (PRState, error) {
	if remote, _ := s.remoteURL(ctx, dir); isGitLabRemote(remote) {
		return s.gitLabMRStatus(ctx, dir)
	} else if isBitbucketRemote(remote) {
		return s.bitbucketPRStatus(ctx, dir)
	} else if repo, ok := s.giteaRepo(ctx, dir); ok {
		status, err := s.Inspect(ctx, dir)
		if err != nil {
			return PRState{}, err
		}
		return repo.pullStatus(ctx, status.Branch)
	}
	runCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, s.GH, "pr", "view", "--json", "url,state,isDraft,title")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return PRState{}, fmt.Errorf("gh pr view: %w: %s", err, strings.TrimSpace(string(out)))
	}
	var state PRState
	if err := json.Unmarshal(out, &state); err != nil {
		return PRState{}, err
	}
	return state, nil
}

// CommitAll stages everything and creates a commit.
func (s *Service) CommitAll(ctx context.Context, dir, message string) (string, error) {
	if strings.TrimSpace(message) == "" {
		return "", fmt.Errorf("commit message is required")
	}
	if _, err := s.run(ctx, dir, "add", "-A"); err != nil {
		return "", err
	}
	if _, err := s.run(ctx, dir, "commit", "-m", message); err != nil {
		return "", err
	}
	out, err := s.run(ctx, dir, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// Push pushes the current branch to origin.
func (s *Service) Push(ctx context.Context, dir string) error {
	_, err := s.run(ctx, dir, "push", "-u", "origin", "HEAD")
	return err
}

// Ship commits when needed and pushes the branch.
func (s *Service) Ship(ctx context.Context, dir, message string) (Status, error) {
	status, err := s.Inspect(ctx, dir)
	if err != nil {
		return status, err
	}
	if !status.Clean {
		if _, err := s.CommitAll(ctx, dir, message); err != nil {
			return status, err
		}
	}
	if err := s.Push(ctx, dir); err != nil {
		return status, err
	}
	return s.Inspect(ctx, dir)
}

// PublishedBranch is the branch dir has checked out when it is already on
// origin, as far as the last fetch or push from this machine knows. The
// remote's default branch does not count: nobody publishes work by it.
func (s *Service) PublishedBranch(ctx context.Context, dir string) string {
	out, err := s.run(ctx, dir, "symbolic-ref", "--quiet", "--short", "HEAD")
	if err != nil {
		return ""
	}
	branch := strings.TrimSpace(out)
	if _, err := s.run(ctx, dir, "rev-parse", "--verify", "--quiet", "refs/remotes/origin/"+branch); err != nil {
		return ""
	}
	if out, err := s.run(ctx, dir, "symbolic-ref", "--quiet", "refs/remotes/origin/HEAD"); err == nil &&
		strings.TrimSpace(out) == "refs/remotes/origin/"+branch {
		return ""
	}
	return branch
}

// Unpushed tells whether dir has changes or commits that origin's copy of
// branch lacks.
func (s *Service) Unpushed(ctx context.Context, dir, branch string) (bool, error) {
	out, err := s.run(ctx, dir, "status", "--porcelain")
	if err != nil {
		return false, err
	}
	if strings.TrimSpace(out) != "" {
		return true, nil
	}
	out, err = s.run(ctx, dir, "rev-list", "--count", "refs/remotes/origin/"+branch+"..HEAD")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) != "0", nil
}

// PushUpdate commits what is left and pushes it to branch, which is already
// published, so its pull request shows it. It never forces. A pull request
// that is merged or closed gets nothing more; where its state cannot be read,
// as on a platform without a command line tool here, the branch is pushed.
func (s *Service) PushUpdate(ctx context.Context, dir, branch, message string) (Status, PRState, error) {
	out, err := s.run(ctx, dir, "symbolic-ref", "--quiet", "--short", "HEAD")
	if current := strings.TrimSpace(out); err != nil || current != branch {
		return Status{}, PRState{}, fmt.Errorf("the worktree is no longer on branch %s, so nothing was pushed", branch)
	}
	if err := s.checkPublished(ctx, dir, branch); err != nil {
		return Status{}, PRState{}, err
	}
	pr, err := s.PRStatus(ctx, dir)
	if err != nil {
		pr = PRState{}
	}
	switch strings.ToLower(pr.State) {
	case "merged", "closed", "declined", "superseded":
		return Status{}, pr, fmt.Errorf("the pull request is already %s, so the changes stay in the worktree: %s", strings.ToLower(pr.State), pr.URL)
	}
	status, err := s.Ship(ctx, dir, message)
	return status, pr, err
}

// checkPublished asks origin itself, since what this machine last fetched may
// be old: branch must still be there, or pushing would bring back one that
// was deleted, and must not be the default branch.
func (s *Service) checkPublished(ctx context.Context, dir, branch string) error {
	out, err := s.run(ctx, dir, "ls-remote", "--symref", "origin", "HEAD", "refs/heads/"+branch)
	if err != nil {
		return fmt.Errorf("read origin: %w", err)
	}
	exists := false
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "ref: refs/heads/"+branch+"\tHEAD" {
			return fmt.Errorf("%s is the default branch, so nothing was pushed", branch)
		}
		exists = exists || strings.HasSuffix(line, "\trefs/heads/"+branch)
	}
	if !exists {
		return fmt.Errorf("branch %s is no longer on origin, so the changes stay in the worktree", branch)
	}
	return nil
}

// CreatePR opens a draft pull request for the current branch with gh, glab,
// or the API of Bitbucket, Gitea or Forgejo. Drafts keep the decision to review and merge with a
// person: Tandemesh never merges.
func (s *Service) CreatePR(ctx context.Context, dir string) (string, error) {
	return s.CreateDraftPR(ctx, dir, "", "")
}

// CreateDraftPR opens a draft pull request titled title with body; an empty
// title fills both from the commits. GitLab and Bitbucket always fill.
func (s *Service) CreateDraftPR(ctx context.Context, dir, title, body string) (string, error) {
	status, err := s.Inspect(ctx, dir)
	if err != nil {
		return "", err
	}
	if remote, _ := s.remoteURL(ctx, dir); isGitLabRemote(remote) {
		return s.createGitLabMR(ctx, dir, status.Branch)
	} else if isBitbucketRemote(remote) {
		return s.createBitbucketPR(ctx, dir, status.Branch)
	} else if repo, ok := s.giteaRepo(ctx, dir); ok {
		return s.createGiteaPR(ctx, dir, repo, status.Branch, title, body)
	}
	runCtx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	args := []string{"pr", "create", "--draft", "--head", status.Branch}
	if title != "" {
		args = append(args, "--title", title, "--body", body)
	} else {
		args = append(args, "--fill")
	}
	cmd := exec.CommandContext(runCtx, s.GH, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		// The branch was just pushed, so an open pull request for it, such
		// as one the agent opened itself, already shows the latest work.
		if url := lastURL(string(out)); strings.Contains(string(out), "already exists") && strings.HasPrefix(url, "http") {
			return url, nil
		}
		return "", fmt.Errorf("gh pr create: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return lastURL(string(out)), nil
}

// lastURL picks the pull request link out of gh's output, which may carry
// warnings before it.
func lastURL(out string) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if line := strings.TrimSpace(lines[i]); strings.HasPrefix(line, "https://") || strings.HasPrefix(line, "http://") {
			return line
		}
	}
	return strings.TrimSpace(out)
}

func (s *Service) remoteURL(ctx context.Context, dir string) (string, error) {
	out, err := s.run(ctx, dir, "remote", "get-url", "origin")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

func isGitLabRemote(remote string) bool {
	return strings.Contains(strings.ToLower(remote), "gitlab")
}

func (s *Service) createGitLabMR(ctx context.Context, dir, branch string) (string, error) {
	runCtx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, s.Glab, "mr", "create", "--draft", "--fill", "--yes", "--source-branch", branch)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("glab mr create: %w: %s", err, strings.TrimSpace(string(out)))
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if strings.Contains(line, "http") {
			return line, nil
		}
	}
	return strings.TrimSpace(string(out)), nil
}

func (s *Service) gitLabMRStatus(ctx context.Context, dir string) (PRState, error) {
	runCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, s.Glab, "mr", "view", "--output", "json")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return PRState{}, fmt.Errorf("glab mr view: %w: %s", err, strings.TrimSpace(string(out)))
	}
	var raw struct {
		URL   string `json:"web_url"`
		State string `json:"state"`
		Draft bool   `json:"draft"`
		Title string `json:"title"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return PRState{}, err
	}
	return PRState{URL: raw.URL, State: strings.ToLower(raw.State), Draft: raw.Draft, Title: raw.Title}, nil
}

func isBitbucketRemote(remote string) bool {
	return strings.Contains(strings.ToLower(remote), "bitbucket.org")
}

func bitbucketRepo(remote string) (string, string, bool) {
	if !isBitbucketRemote(remote) {
		return "", "", false
	}
	value := strings.TrimSpace(remote)
	for _, prefix := range []string{"git@bitbucket.org:", "https://bitbucket.org/", "http://bitbucket.org/", "ssh://git@bitbucket.org/"} {
		if strings.HasPrefix(value, prefix) {
			value = strings.TrimPrefix(value, prefix)
			break
		}
	}
	value = strings.TrimSuffix(value, ".git")
	parts := strings.Split(strings.Trim(value, "/"), "/")
	if len(parts) < 2 {
		return "", "", false
	}
	return parts[0], parts[1], true
}

func (s *Service) createBitbucketPR(ctx context.Context, dir, branch string) (string, error) {
	workspace, repo, ok := bitbucketRepo(mustRemote(ctx, s, dir))
	if !ok {
		return "", fmt.Errorf("could not parse Bitbucket repository")
	}
	if s.BitbucketUser == "" || s.BitbucketPass == "" {
		return "", fmt.Errorf("Bitbucket MR requires BITBUCKET_USERNAME and BITBUCKET_APP_PASSWORD")
	}
	body, _ := json.Marshal(map[string]any{
		"title":       "Merge " + branch,
		"description": "Created by " + brand.Name + " from session worktree.",
		"source":      map[string]any{"branch": map[string]string{"name": branch}},
		"destination": map[string]any{"branch": map[string]string{"name": "main"}},
		"draft":       true,
	})
	endpoint := strings.TrimRight(s.BitbucketAPI, "/") + "/repositories/" + workspace + "/" + repo + "/pullrequests"
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(s.BitbucketUser, s.BitbucketPass)
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var result struct {
		Links struct {
			HTML struct {
				Href string `json:"href"`
			} `json:"html"`
		} `json:"links"`
	}
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("bitbucket pull request: status %d", resp.StatusCode)
	}
	_ = json.NewDecoder(resp.Body).Decode(&result)
	if result.Links.HTML.Href == "" {
		return "", fmt.Errorf("bitbucket pull request returned no URL")
	}
	return result.Links.HTML.Href, nil
}

func (s *Service) bitbucketPRStatus(ctx context.Context, dir string) (PRState, error) {
	status, err := s.Inspect(ctx, dir)
	if err != nil {
		return PRState{}, err
	}
	workspace, repo, ok := bitbucketRepo(mustRemote(ctx, s, dir))
	if !ok {
		return PRState{}, fmt.Errorf("could not parse Bitbucket repository")
	}
	if s.BitbucketUser == "" || s.BitbucketPass == "" {
		return PRState{}, fmt.Errorf("Bitbucket MR requires BITBUCKET_USERNAME and BITBUCKET_APP_PASSWORD")
	}
	query := fmt.Sprintf(`source.branch.name="%s"`, status.Branch)
	endpoint := strings.TrimRight(s.BitbucketAPI, "/") + "/repositories/" + workspace + "/" + repo + "/pullrequests?q=" + url.QueryEscape(query) +
		// Bitbucket lists only open ones unless asked.
		"&state=OPEN&state=MERGED&state=DECLINED&state=SUPERSEDED"
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	req.SetBasicAuth(s.BitbucketUser, s.BitbucketPass)
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return PRState{}, err
	}
	defer resp.Body.Close()
	var result struct {
		Values []struct {
			Title string `json:"title"`
			State string `json:"state"`
			Links struct {
				HTML struct {
					Href string `json:"href"`
				} `json:"html"`
			} `json:"links"`
		} `json:"values"`
	}
	if resp.StatusCode >= 300 {
		return PRState{}, fmt.Errorf("bitbucket pull requests: status %d", resp.StatusCode)
	}
	_ = json.NewDecoder(resp.Body).Decode(&result)
	if len(result.Values) == 0 {
		return PRState{}, fmt.Errorf("no Bitbucket pull request for %s", status.Branch)
	}
	pr := result.Values[0]
	for _, v := range result.Values {
		if strings.EqualFold(v.State, "open") {
			pr = v
			break
		}
	}
	return PRState{URL: pr.Links.HTML.Href, State: strings.ToLower(pr.State), Title: pr.Title}, nil
}

func mustRemote(ctx context.Context, s *Service, dir string) string {
	remote, _ := s.remoteURL(ctx, dir)
	return remote
}
