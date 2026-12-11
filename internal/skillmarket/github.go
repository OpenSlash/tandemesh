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
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
	skillslib "github.com/OpenSlash/tandemesh/internal/skills"
)

const (
	cacheTTL  = 5 * time.Minute
	maxSkills = 300
	// maxSkillMD is the size of the largest SKILL.md.
	maxSkillMD = 1 << 20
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
//
// tokens are the GitHub credentials to try in turn: which one may see a
// private repository is not known beforehand.
func FetchRepo(ctx context.Context, repo string, tokens []string) (Repo, error) {
	return remember(strings.ToLower(repo), func() (Repo, error) {
		return withTokens(tokens, func(token string) (Repo, error) { return fetchRepo(ctx, repo, token) })
	})
}

// withTokens runs fn with each token, then without one, until it works. The
// error is the first one, from the credential most likely to have worked.
func withTokens[T any](tokens []string, fn func(token string) (T, error)) (T, error) {
	var first error
	for _, token := range append(slices.Clone(tokens), "") {
		got, err := fn(token)
		if err == nil || errors.Is(err, ErrNoSkills) {
			return got, err
		}
		if first == nil {
			first = err
		}
	}
	var none T
	return none, first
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
		return Repo{}, fmt.Errorf("could not read %s: %w", repo, err)
	}
	if meta.DefaultBranch == "" {
		return Repo{}, fmt.Errorf("no default branch for %s", repo)
	}
	if meta.FullName != "" {
		repo = meta.FullName
	}
	files, err := fetchTree(ctx, repo, meta.DefaultBranch, token)
	if err != nil {
		return Repo{}, err
	}
	var found []string
	for _, item := range files {
		if strings.EqualFold(path.Base(item.Path), "SKILL.md") && len(found) < maxSkills {
			found = append(found, item.Path)
		}
	}
	if len(found) == 0 {
		return Repo{}, ErrNoSkills
	}

	loaded := make([]*Entry, len(found))
	err = each(len(found), func(i int) error {
		file := found[i]
		raw, err := fetchRaw(ctx, repo, meta.DefaultBranch, file, token, maxSkillMD)
		if err != nil {
			return err
		}
		skill, err := skillslib.Parse(raw)
		if err != nil {
			return nil // not a skill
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
			Files:       names(beside(files, file)),
		}
		return nil
	})
	if err != nil {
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

// each runs fn for 0..n-1, a few at a time.
func each(n int, fn func(int) error) error {
	errs := make([]error, n)
	slots := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			errs[i] = fn(i)
		}()
	}
	wg.Wait()
	return errors.Join(errs...)
}

// node is a file in a repository.
type node struct {
	Path string `json:"path"`
	Type string `json:"type"`
	Mode string `json:"mode"`
	Size int64  `json:"size"`
}

// fetchTree lists the files of a repository. Links are left out: they may
// point anywhere.
func fetchTree(ctx context.Context, repo, ref, token string) ([]node, error) {
	var tree struct {
		Tree []node `json:"tree"`
	}
	endpoint := GitHubAPI + "/repos/" + repo + "/git/trees/" + url.PathEscape(ref) + "?recursive=1"
	if err := githubJSON(ctx, endpoint, token, &tree); err != nil {
		return nil, fmt.Errorf("list the files of %s: %w", repo, err)
	}
	return slices.DeleteFunc(tree.Tree, func(n node) bool { return n.Type != "blob" || n.Mode == "120000" }), nil
}

// beside returns the files a skill brings beside its SKILL.md, with paths
// relative to it. A skill at the top of a repository owns only the folders
// the format names, not the whole repository.
func beside(files []node, skill string) []node {
	dir := path.Dir(skill)
	var out []node
	for _, file := range files {
		if file.Path == skill {
			continue
		}
		if dir != "." {
			if rel, ok := strings.CutPrefix(file.Path, dir+"/"); ok {
				file.Path = rel
				out = append(out, file)
			}
			continue
		}
		switch top, _, _ := strings.Cut(file.Path, "/"); top {
		case "scripts", "references", "assets":
			out = append(out, file)
		}
	}
	return out
}

func names(files []node) []string {
	out := make([]string, 0, len(files))
	for _, file := range files {
		out = append(out, file.Path)
	}
	return out
}

// location is a SKILL.md in a GitHub repository.
type location struct{ repo, ref, file string }

// parseLocation reads the address of a SKILL.md, or of its folder, as
// GitHub's pages and raw files have it.
func parseLocation(address string) (location, bool) {
	address, _, _ = strings.Cut(strings.TrimSpace(address), "?")
	address, _, _ = strings.Cut(address, "#")
	rest, raw := strings.CutPrefix(address, GitHubRaw+"/")
	if !raw {
		var ok bool
		if rest, ok = strings.CutPrefix(address, "https://github.com/"); !ok {
			return location{}, false
		}
	}
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	for i := range parts {
		part, err := url.PathUnescape(parts[i])
		if err != nil {
			return location{}, false
		}
		parts[i] = part
	}
	if len(parts) < 4 || !repoName.MatchString(parts[0]+"/"+parts[1]) {
		return location{}, false
	}
	at := location{repo: parts[0] + "/" + parts[1]}
	parts = parts[2:]
	if !raw {
		if kind := parts[0]; kind != "blob" && kind != "tree" && kind != "raw" {
			return location{}, false
		}
		parts = parts[1:]
	}
	if len(parts) > 3 && parts[0] == "refs" && parts[1] == "heads" {
		parts = parts[2:]
	}
	at.ref, at.file = parts[0], strings.Join(parts[1:], "/")
	if !strings.EqualFold(path.Base(at.file), "SKILL.md") {
		at.file = path.Join(at.file, "SKILL.md")
	}
	return at, true
}

// Bundle is a skill's whole folder.
type Bundle struct {
	// SkillMD is the SKILL.md and SourceURL its address.
	SkillMD   []byte
	SourceURL string
	Files     []domain.SkillFile
}

// FetchBundle downloads the folder of a skill on GitHub. It returns nil when
// the address is not one on GitHub.
func FetchBundle(ctx context.Context, address string, tokens []string) (*Bundle, error) {
	at, ok := parseLocation(address)
	if !ok {
		return nil, nil
	}
	return withTokens(tokens, func(token string) (*Bundle, error) { return fetchBundle(ctx, at, token) })
}

func fetchBundle(ctx context.Context, at location, token string) (*Bundle, error) {
	tree, err := fetchTree(ctx, at.repo, at.ref, token)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(tree, func(n node) bool { return n.Path == at.file })
	if i < 0 {
		return nil, fmt.Errorf("%s has no %s", at.repo, at.file)
	}
	nodes := beside(tree, at.file)
	files := make([]domain.SkillFile, len(nodes))
	for i, n := range nodes {
		files[i] = domain.SkillFile{Path: n.Path, Size: n.Size, Executable: n.Mode == "100755"}
	}
	if err := domain.ValidateSkillFiles(files); err != nil {
		return nil, err
	}
	out := &Bundle{SourceURL: rawURL(at.repo, at.ref, at.file), Files: files}
	if out.SkillMD, err = fetchRaw(ctx, at.repo, at.ref, at.file, token, maxSkillMD); err != nil {
		return nil, err
	}
	err = each(len(files), func(i int) error {
		content, err := fetchRaw(ctx, at.repo, at.ref, path.Join(path.Dir(at.file), files[i].Path), token, domain.MaxSkillBytes)
		files[i].Content = content
		files[i].Sum()
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("download the skill's files: %w", err)
	}
	return out, domain.ValidateSkillFiles(files)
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
		if resp.Header.Get("X-RateLimit-Remaining") == "0" {
			return errors.New("GitHub's hourly request limit is used up: try again later, or connect GitHub for a higher one")
		}
		return fmt.Errorf("github returned %s", resp.Status)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(out)
}

func fetchRaw(ctx context.Context, repo, branch, filePath, token string, most int64) ([]byte, error) {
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
		return nil, fmt.Errorf("%s: github returned %s", filePath, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, most+1))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filePath, err)
	}
	if int64(len(data)) > most {
		return nil, fmt.Errorf("%s is too big", filePath)
	}
	return data, nil
}

func rawURL(repo, branch, filePath string) string {
	segments := strings.Split(filePath, "/")
	for i := range segments {
		segments[i] = url.PathEscape(segments[i])
	}
	return GitHubRaw + "/" + repo + "/" + url.PathEscape(branch) + "/" + strings.Join(segments, "/")
}
