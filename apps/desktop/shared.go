package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Workspaces other people share with this computer's user. Each lives on its
// owner's plane; this desktop keeps the guest credential and asks that plane
// itself, so the credential never reaches the page.

const (
	sharedFile      = "shared.json"
	guestAPI        = "/api/v1/guest/"
	invitePrefix    = "tmi_"
	maxSharedAnswer = 32 << 20
)

type sharedWorkspace struct {
	ID    string `json:"id"`
	Plane string `json:"plane"`
	Token string `json:"token,omitempty"`
	// What the plane said on joining, to list it while the plane is away.
	WorkspaceName string    `json:"workspaceName"`
	Role          string    `json:"role"`
	ExpiresAt     time.Time `json:"expiresAt"`
	JoinedAt      time.Time `json:"joinedAt"`
}

// guestSession is the part of the plane's answer the desktop keeps.
type guestSession struct {
	WorkspaceName string    `json:"workspaceName"`
	Role          string    `json:"role"`
	ExpiresAt     time.Time `json:"expiresAt"`
}

type sharedWorkspaces struct {
	dataDir string
	client  *http.Client
	mu      sync.Mutex
}

func newSharedWorkspaces(dataDir string) *sharedWorkspaces {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = directToPrivate(http.ProxyFromEnvironment)
	return &sharedWorkspaces{dataDir: dataDir, client: &http.Client{
		Timeout:   20 * time.Second,
		Transport: transport,
		// A redirect could carry an invitation or a credential to another host.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (s *sharedWorkspaces) load() ([]sharedWorkspace, error) {
	raw, err := os.ReadFile(filepath.Join(s.dataDir, sharedFile))
	if errors.Is(err, os.ErrNotExist) {
		return []sharedWorkspace{}, nil
	}
	if err != nil {
		return nil, err
	}
	items := []sharedWorkspace{}
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("read %s: %w", sharedFile, err)
	}
	return items, nil
}

func (s *sharedWorkspaces) save(items []sharedWorkspace) error {
	raw, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.dataDir, 0o755); err != nil {
		return err
	}
	// Written beside and moved into place: a half-written file would lose
	// every credential, and an invitation cannot be used again.
	path := filepath.Join(s.dataDir, sharedFile)
	if err := os.WriteFile(path+".new", raw, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}

// update changes the saved list under the lock.
func (s *sharedWorkspaces) update(change func([]sharedWorkspace) []sharedWorkspace) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	items, err := s.load()
	if err != nil {
		return err
	}
	return s.save(change(items))
}

func (s *sharedWorkspaces) find(id string) (sharedWorkspace, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items, err := s.load()
	for _, item := range items {
		if item.ID == id {
			return item, true, nil
		}
	}
	return sharedWorkspace{}, false, err
}

// parseInvitation splits "<plane address>/join#<secret>".
func parseInvitation(link string) (plane, secret string, err error) {
	bad := errors.New("this is not an invitation link")
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil || u.Host == "" || u.User != nil || !strings.HasPrefix(u.Fragment, invitePrefix) {
		return "", "", bad
	}
	base, found := strings.CutSuffix(strings.TrimRight(u.Path, "/"), "/join")
	if !found {
		return "", "", bad
	}
	if u.Scheme != "https" && (u.Scheme != "http" || !privateHost(u.Hostname())) {
		return "", "", errors.New("over the internet the plane address must be https")
	}
	return u.Scheme + "://" + u.Host + base, u.Fragment, nil
}

// privateHost reports addresses that stay on this computer, the local
// network or a tailnet, where plain HTTP does not cross the internet.
func privateHost(host string) bool {
	if ip := net.ParseIP(host); ip != nil {
		_, tailnet, _ := net.ParseCIDR("100.64.0.0/10")
		return ip.IsLoopback() || ip.IsPrivate() || tailnet.Contains(ip)
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	return !strings.Contains(host, ".") || strings.HasSuffix(host, ".ts.net") || strings.HasSuffix(host, ".local")
}

// directToPrivate skips the proxy for private addresses: it often cannot
// reach them, and over plain HTTP it would read the invitation.
func directToPrivate(proxy func(*http.Request) (*url.URL, error)) func(*http.Request) (*url.URL, error) {
	return func(r *http.Request) (*url.URL, error) {
		if privateHost(r.URL.Hostname()) {
			return nil, nil
		}
		return proxy(r)
	}
}

// ask sends one request to a plane's guest routes.
func (s *sharedWorkspaces) ask(ctx context.Context, plane, token, method, path string, body any) (int, []byte, error) {
	var payload io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		payload = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, plane+guestAPI+path, payload)
	if err != nil {
		return 0, nil, err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxSharedAnswer+1))
	if err == nil && len(raw) > maxSharedAnswer {
		err = errors.New("the answer is too large")
	}
	return resp.StatusCode, raw, err
}

// guestAction is what the pages may do on someone else's plane besides
// reading. Joining is not among them: its answer holds the credential.
var guestAction = regexp.MustCompile(`^(tasks/[^/]+/(runs|conversations)|runs/[^/]+/cancel|conversations/[^/]+/(messages|stop))$`)

func (s *sharedWorkspaces) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Tandemesh-Desktop") != "1" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/desktop/shared"), "/")
	id, path, proxied := strings.Cut(rest, "/api/")
	switch {
	case rest == "" && r.Method == http.MethodGet:
		s.list(w)
	case rest == "" && r.Method == http.MethodPost:
		s.join(w, r)
	case rest == "preview" && r.Method == http.MethodPost:
		s.preview(w, r)
	case proxied && r.Method == http.MethodGet:
		s.pass(w, r, id, path, nil)
	case proxied && r.Method == http.MethodPost && guestAction.MatchString(path):
		var body json.RawMessage
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body); err != nil {
			sharedErr(w, http.StatusBadRequest, "E_BAD_REQUEST", "invalid JSON body")
			return
		}
		s.pass(w, r, id, path, body)
	case rest != "" && !strings.Contains(rest, "/") && r.Method == http.MethodDelete:
		s.leave(w, rest)
	default:
		http.NotFound(w, r)
	}
}

func sharedErr(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func (s *sharedWorkspaces) list(w http.ResponseWriter) {
	s.mu.Lock()
	items, err := s.load()
	s.mu.Unlock()
	if err != nil {
		sharedErr(w, http.StatusInternalServerError, "E_SHARED", err.Error())
		return
	}
	for i := range items {
		items[i].Token = ""
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *sharedWorkspaces) invitation(w http.ResponseWriter, r *http.Request) (plane, secret string, ok bool) {
	var req struct {
		Link string `json:"link"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		sharedErr(w, http.StatusBadRequest, "E_BAD_REQUEST", "invalid JSON body")
		return "", "", false
	}
	plane, secret, err := parseInvitation(req.Link)
	if err != nil {
		sharedErr(w, http.StatusBadRequest, "E_INVITE_LINK", err.Error())
		return "", "", false
	}
	return plane, secret, true
}

// relay passes the plane's answer on. It is always labelled JSON: the plane
// belongs to someone else, and its answers must not run as a page here.
func relay(w http.ResponseWriter, status int, body []byte, err error) {
	if err != nil {
		log.Printf("shared workspace: %v", err)
		sharedErr(w, http.StatusBadGateway, "E_SHARED_OFFLINE", "the other plane cannot be reached")
		return
	}
	if status >= 300 && status < 400 || !json.Valid(body) {
		sharedErr(w, http.StatusBadGateway, "E_SHARED_ANSWER", "the address did not answer like a plane that shares workspaces")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func (s *sharedWorkspaces) preview(w http.ResponseWriter, r *http.Request) {
	plane, secret, ok := s.invitation(w, r)
	if !ok {
		return
	}
	status, body, err := s.ask(r.Context(), plane, "", http.MethodPost, "invitation", map[string]string{"invite": secret})
	relay(w, status, body, err)
}

func (s *sharedWorkspaces) join(w http.ResponseWriter, r *http.Request) {
	plane, secret, ok := s.invitation(w, r)
	if !ok {
		return
	}
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		sharedErr(w, http.StatusInternalServerError, "E_INTERNAL", err.Error())
		return
	}
	// Prove the list can be saved before the invitation is spent.
	if err := s.update(func(items []sharedWorkspace) []sharedWorkspace { return items }); err != nil {
		sharedErr(w, http.StatusInternalServerError, "E_SHARED", err.Error())
		return
	}
	// Not the page's context: closing it midway would spend the invitation
	// and lose the credential.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 20*time.Second)
	defer cancel()
	status, body, err := s.ask(ctx, plane, "", http.MethodPost, "join", map[string]string{"invite": secret, "deviceName": agentdHostname()})
	if err != nil || status != http.StatusOK {
		relay(w, status, body, err)
		return
	}
	var joined struct {
		Token   string       `json:"token"`
		Session guestSession `json:"session"`
	}
	if err := json.Unmarshal(body, &joined); err != nil || joined.Token == "" {
		sharedErr(w, http.StatusBadGateway, "E_SHARED_ANSWER", "the address did not answer like a plane that shares workspaces")
		return
	}
	item := sharedWorkspace{ID: hex.EncodeToString(buf), Plane: plane, Token: joined.Token, WorkspaceName: joined.Session.WorkspaceName,
		Role: joined.Session.Role, ExpiresAt: joined.Session.ExpiresAt, JoinedAt: time.Now().UTC()}
	if err := s.update(func(items []sharedWorkspace) []sharedWorkspace { return append(items, item) }); err != nil {
		sharedErr(w, http.StatusInternalServerError, "E_SHARED", err.Error())
		return
	}
	item.Token = ""
	writeJSON(w, http.StatusCreated, item)
}

// leave forgets the credential on this computer. The owner sees the guest
// until they remove them.
func (s *sharedWorkspaces) leave(w http.ResponseWriter, id string) {
	err := s.update(func(items []sharedWorkspace) []sharedWorkspace {
		kept := []sharedWorkspace{}
		for _, item := range items {
			if item.ID != id {
				kept = append(kept, item)
			}
		}
		return kept
	})
	if err != nil {
		sharedErr(w, http.StatusInternalServerError, "E_SHARED", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// pass hands a page's request on with the credential: a read, or an action
// when it has a body.
func (s *sharedWorkspaces) pass(w http.ResponseWriter, r *http.Request, id, path string, body json.RawMessage) {
	for _, part := range strings.Split(path, "/") {
		if part == "" || part == "." || part == ".." {
			http.NotFound(w, r)
			return
		}
	}
	item, ok, err := s.find(id)
	if err != nil {
		sharedErr(w, http.StatusInternalServerError, "E_SHARED", err.Error())
		return
	}
	if !ok {
		sharedErr(w, http.StatusNotFound, "E_NOT_FOUND", "shared workspace not found")
		return
	}
	target := (&url.URL{Path: path, RawQuery: r.URL.RawQuery}).String()
	method, payload := http.MethodGet, any(nil)
	if body != nil {
		method, payload = http.MethodPost, body
	}
	status, answer, err := s.ask(r.Context(), item.Plane, item.Token, method, target, payload)
	relay(w, status, answer, err)
}
