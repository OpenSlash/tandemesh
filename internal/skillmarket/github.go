package skillmarket

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"

	skillslib "github.com/OpenSlash/tandemesh/internal/skills"
)

const (
	cacheTTL  = 5 * time.Minute
	maxSkills = 300
)

// GitHub's hosts, which tests replace.
var (
	GitHubAPI = "https://api.github.com"
	GitHubRaw = "https://raw.githubusercontent.com"
)

// ErrNoSkills means a repository has no SKILL.md.
var ErrNoSkills = errors.New("the repository has no SKILL.md")

// Repo is what a GitHub repository offers.
type Repo struct {
	// Name is owner/name as GitHub spells it.
	Name    string
	Entries []Entry
}

type cached struct {
	at   time.Time
	repo Repo
}

// cache keeps what sources returned briefly, to stay inside GitHub's
// anonymous rate limit.
var cache = struct {
	sync.Mutex
	items map[string]cached
}{items: map[string]cached{}}

func remember(key string, load func() (Repo, error)) (Repo, error) {
	cache.Lock()
	hit, ok := cache.items[key]
	cache.Unlock()
	if ok && time.Since(hit.at) < cacheTTL {
		return hit.repo, nil
	}
	repo, err := load()
	if err != nil {
		return Repo{}, err
	}
	cache.Lock()
	cache.items[key] = cached{time.Now(), repo}
	cache.Unlock()
	return repo, nil
}

var client = &http.Client{Timeout: 20 * time.Second}

// FetchCatalog reads a JSON catalog from a URL.
func FetchCatalog(ctx context.Context, catalogURL string) ([]Entry, error) {
	got, err := remember(catalogURL, func() (Repo, error) {
		entries, err := fetchCatalog(ctx, catalogURL)
		return Repo{Entries: entries}, err
	})
	return got.Entries, err
}

// FetchRepo reads the skills of a GitHub repository.
func FetchRepo(ctx context.Context, repo, token string) (Repo, error) {
	key := fmt.Sprintf("%s|%t", strings.ToLower(repo), token != "")
	return remember(key, func() (Repo, error) { return fetchRepo(ctx, repo, token) })
}

var repoName = regexp.MustCompile(`^[A-Za-z0-9-]+/[A-Za-z0-9._-]+$`)

// ParseRepo takes a GitHub address or owner/name and returns owner/name, or
// "" when it is neither.
func ParseRepo(text string) string {
	text = strings.TrimSpace(text)
	for _, prefix := range []string{"https://", "http://", "git@", "www.", "github.com/", "github.com:"} {
		text = strings.TrimPrefix(text, prefix)
	}
	parts := strings.Split(text, "/")
	if len(parts) < 2 {
		return ""
	}
	name, _, _ := strings.Cut(parts[1], "?")
	name, _, _ = strings.Cut(name, "#")
	repo := parts[0] + "/" + strings.TrimSuffix(name, ".git")
	if !repoName.MatchString(repo) || path.Clean(repo) != repo {
		return ""
	}
	return repo
}

func fetchCatalog(ctx context.Context, catalogURL string) ([]Entry, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, catalogURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("catalog returned %s", resp.Status)
	}
	var entries []Entry
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&entries); err != nil {
		return nil, err
	}
	for i := range entries {
		if entries[i].Source == "" {
			entries[i].Source = "url"
		}
		if entries[i].SourceURL == "" {
			entries[i].SourceURL = catalogURL
		}
	}
	return entries, nil
}

func fetchRepo(ctx context.Context, repo, token string) (Repo, error) {
	var meta struct {
		FullName      string `json:"full_name"`
		DefaultBranch string `json:"default_branch"`
	}
	if err := githubJSON(ctx, GitHubAPI+"/repos/"+repo, token, &meta); err != nil {
		return Repo{}, fmt.Errorf("%s was not found or could not be read: %w", repo, err)
	}
	if meta.DefaultBranch == "" {
		return Repo{}, fmt.Errorf("no default branch for %s", repo)
	}
	if meta.FullName != "" {
		repo = meta.FullName
	}
	var tree struct {
		Tree []struct {
			Path string `json:"path"`
			Type string `json:"type"`
		} `json:"tree"`
	}
	endpoint := GitHubAPI + "/repos/" + repo + "/git/trees/" + url.PathEscape(meta.DefaultBranch) + "?recursive=1"
	if err := githubJSON(ctx, endpoint, token, &tree); err != nil {
		return Repo{}, err
	}
	var files, found []string
	for _, item := range tree.Tree {
		if item.Type != "blob" {
			continue
		}
		files = append(files, item.Path)
		if strings.EqualFold(path.Base(item.Path), "SKILL.md") && len(found) < maxSkills {
			found = append(found, item.Path)
		}
	}
	if len(found) == 0 {
		return Repo{}, ErrNoSkills
	}

	loaded := make([]*Entry, len(found))
	errs := make([]error, len(found))
	slots := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for i, file := range found {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			raw, err := fetchRaw(ctx, repo, meta.DefaultBranch, file, token)
			if err != nil {
				errs[i] = err
				return
			}
			skill, err := skillslib.Parse(raw)
			if err != nil {
				return // not a skill
			}
			sum := sha1.Sum([]byte(repo + "/" + meta.DefaultBranch + "/" + file))
			loaded[i] = &Entry{
				ID:          "gh_" + hex.EncodeToString(sum[:8]),
				Name:        skill.Name,
				Description: skill.Description,
				Version:     skill.Version,
				Author:      repo,
				Tags:        skill.Tags,
				Body:        skill.Body,
				Source:      "github",
				SourceURL:   rawURL(repo, meta.DefaultBranch, file),
				ExtraFiles:  extraFiles(files, file),
			}
		}()
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return Repo{}, fmt.Errorf("read the skills of %s: %w", repo, err)
	}
	out := Repo{Name: repo}
	seen := map[string]bool{}
	for _, entry := range loaded {
		// A repository may keep copies of a skill for several agents.
		if entry == nil || seen[entry.Name] {
			continue
		}
		seen[entry.Name] = true
		out.Entries = append(out.Entries, *entry)
	}
	if len(out.Entries) == 0 {
		return Repo{}, ErrNoSkills
	}
	return out, nil
}

// extraFiles counts the files a skill brings beside its SKILL.md. A skill at
// the top of a repository owns only the folders the format names, not the
// whole repository.
func extraFiles(files []string, skill string) int {
	dir := path.Dir(skill)
	n := 0
	for _, file := range files {
		if file == skill || strings.HasPrefix(strings.ToUpper(path.Base(file)), "LICENSE") {
			continue
		}
		if dir != "." {
			if strings.HasPrefix(file, dir+"/") {
				n++
			}
			continue
		}
		switch top, _, _ := strings.Cut(file, "/"); top {
		case "scripts", "references", "assets":
			n++
		}
	}
	return n
}

func githubJSON(ctx context.Context, endpoint, token string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "tandemesh-skill-market")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("github returned %s", resp.Status)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(out)
}

func fetchRaw(ctx context.Context, repo, branch, filePath, token string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL(repo, branch, filePath), nil)
	if err != nil {
		return nil, err
	}
	// A private repository's files need the token too.
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("raw returned %s", resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 512<<10))
}

func rawURL(repo, branch, filePath string) string {
	segments := strings.Split(filePath, "/")
	for i := range segments {
		segments[i] = url.PathEscape(segments[i])
	}
	return GitHubRaw + "/" + repo + "/" + url.PathEscape(branch) + "/" + strings.Join(segments, "/")
}
