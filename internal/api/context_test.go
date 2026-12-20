package api

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/assistant"
	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/store"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// fakeDocs answers with its token, so a test sees which credential was used.
type fakeDocs struct {
	host   string
	fail   bool
	writes *[]string
}

func (f fakeDocs) CreateDoc(_ context.Context, cred integration.Credential, d integration.DocDraft) (integration.Document, error) {
	*f.writes = append(*f.writes, "create "+d.Parent+" "+d.Title+" "+cred.AccessToken)
	return integration.Document{Title: d.Title, URL: "https://" + f.host + "/p/new"}, nil
}

func (f fakeDocs) AppendDoc(_ context.Context, _ integration.Credential, link, md string) (integration.Document, error) {
	*f.writes = append(*f.writes, "append "+link+" "+md)
	return integration.Document{URL: link}, nil
}

func (f fakeDocs) Search(_ context.Context, cred integration.Credential, query string, _ int) ([]integration.DocHit, error) {
	if f.fail {
		return nil, errors.New("down")
	}
	return []integration.DocHit{{Title: query + " in " + cred.AccessToken, URL: "https://" + f.host + "/p/1"}}, nil
}

func (f fakeDocs) Fetch(_ context.Context, cred integration.Credential, link string) (integration.Document, error) {
	if f.fail {
		return integration.Document{}, errors.New("down")
	}
	return integration.Document{Title: "read with " + cred.AccessToken, URL: link, Text: "body"}, nil
}

func (f fakeDocs) OwnsLink(_ integration.Credential, link string) bool {
	return strings.HasPrefix(link, "https://"+f.host+"/")
}

// docWrites are what the fake platforms were asked to write.
var docWrites []string

func docServer(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "docs.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	reg := integration.NewRegistry()
	for id, docs := range map[string]fakeDocs{"wiki": {host: "wiki.test", writes: &docWrites}, "notes": {host: "notes.test", writes: &docWrites}, "broken": {host: "broken.test", fail: true, writes: &docWrites}} {
		if err := reg.Register(&integration.Integration{Manifest: integration.Manifest{ID: id, Name: id, Kind: integration.KindDoc, Capabilities: []integration.Capability{integration.CapSearch, integration.CapFetch}}, Docs: docs}); err != nil {
			t.Fatal(err)
		}
	}
	vault := testVault(t, st,
		integration.Credential{Provider: "wiki", Subject: "conn_wiki", AccessToken: "wiki-token"},
		integration.Credential{Provider: "notes", Subject: "conn_notes", AccessToken: "notes-token"},
		integration.Credential{Provider: "broken", Subject: "conn_broken", AccessToken: "broken-token"},
	)
	for _, c := range []*domain.Connection{
		{ID: "conn_wiki", Provider: "wiki", Name: "Team wiki", Enabled: true, Status: domain.ConnectionConnected},
		{ID: "conn_notes", Provider: "notes", Name: "Other team", Enabled: true, Status: domain.ConnectionConnected},
		{ID: "conn_broken", Provider: "broken", Name: "Broken", Enabled: true, Status: domain.ConnectionConnected},
	} {
		if err := st.UpsertConnection(t.Context(), c); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.CreateWorkspace(t.Context(), &domain.Workspace{ID: "ws_other", Name: "Other", Slug: "other"}); err != nil {
		t.Fatal(err)
	}
	// notes belongs to another workspace; wiki and broken are shared.
	if err := st.UpsertBinding(t.Context(), &domain.ResourceBinding{ID: "bind_notes", WorkspaceID: "ws_other", ConnectionID: "conn_notes", Provider: "notes", ExternalID: "space", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	return New(config.Config{}, st, nil, hub.New(), reg, vault, slog.New(slog.NewTextHandler(io.Discard, nil))), st
}

// Search asks every document connection a workspace may read, each with its
// own credential, and a source that fails does not hide the others.
func TestDocSearchSpansAWorkspacesConnections(t *testing.T) {
	srv, _ := docServer(t)
	hits, failed := srv.searchDocs(t.Context(), "ws_default", "", "deploy", 5)
	if len(hits) != 1 || hits[0].Title != "deploy in wiki-token" || hits[0].Source != "Team wiki" {
		t.Fatalf("hits = %+v", hits)
	}
	if len(failed) != 1 || failed[0].ConnectionID != "conn_broken" {
		t.Fatalf("failed = %+v", failed)
	}
	hits, _ = srv.searchDocs(t.Context(), "ws_other", "", "deploy", 5)
	if len(hits) != 2 {
		t.Fatalf("a workspace with its own source sees %d hits, want both", len(hits))
	}
}

// A link goes to the connection that owns it, never to one bound elsewhere.
func TestDocFetchFollowsTheLink(t *testing.T) {
	srv, _ := docServer(t)
	doc, err := srv.fetchDoc(t.Context(), "ws_default", "", "https://wiki.test/p/9")
	if err != nil || doc.Title != "read with wiki-token" || doc.ConnectionID != "conn_wiki" {
		t.Fatalf("doc = %+v, %v", doc, err)
	}
	if _, err := srv.fetchDoc(t.Context(), "ws_default", "", "https://notes.test/p/9"); err == nil {
		t.Fatal("a workspace read a document source bound to another workspace")
	}
	if _, err := srv.fetchDoc(t.Context(), "ws_default", "", "https://elsewhere.test/x"); !errors.Is(err, errNoDocSource) {
		t.Fatalf("an unknown link = %v", err)
	}
}

// A task run's document token reads its own workspace's documents and
// reaches nothing else on the plane.
func TestDocsTokenReadsOnlyDocuments(t *testing.T) {
	srv, _ := docServer(t)
	srv.cfg.SessionKey = "session-key"
	srv.cfg.LocalToken = "console-token"
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	token, err := assistant.Issue([]byte("session-key"), assistant.Claims{User: "me", RunID: "run_1", Scope: assistant.ScopeDocs, Workspace: "ws_default"}, time.Now(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	get := func(path string) (int, string) {
		req, _ := http.NewRequest(http.MethodGet, ts.URL+path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(body)
	}
	// It asks for another workspace; the token's own is what it reads.
	code, body := get("/api/v1/context/search?q=deploy&workspace=ws_other")
	if code != http.StatusOK || strings.Contains(body, "notes-token") || !strings.Contains(body, "wiki-token") {
		t.Fatalf("search = %d %s", code, body)
	}
	if code, _ := get("/api/v1/tasks"); code != http.StatusUnauthorized {
		t.Fatalf("the document token reached tasks: %d", code)
	}
}

// A task run's MCP server offers the document tools alone, and what it reads
// arrives fenced as outside material.
func TestDocsMCPOffersOnlyDocumentTools(t *testing.T) {
	srv, _ := docServer(t)
	srv.cfg.SessionKey = "session-key"
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	token, err := assistant.Issue([]byte("session-key"), assistant.Claims{User: "me", Scope: assistant.ScopeDocs, Workspace: "ws_default"}, time.Now(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	c := &mcpClient{t: t, url: ts.URL, token: token, path: assistant.DocsMCPPath}
	_, list := c.post("tools/list", map[string]any{})
	var names []string
	for _, tool := range list["result"].(map[string]any)["tools"].([]any) {
		names = append(names, tool.(map[string]any)["name"].(string))
	}
	if strings.Join(names, ",") != "search_docs,fetch_doc,create_doc,append_doc" {
		t.Fatalf("tools = %v", names)
	}
	doc, errText := c.tool("fetch_doc", map[string]any{"url": "https://wiki.test/p/2"})
	if errText != "" {
		t.Fatal(errText)
	}
	m := doc.(map[string]any)
	content, _ := m["content"].(string)
	if !strings.HasPrefix(content, `<external-document source="Team wiki" url="https://wiki.test/p/2">`) || m["notice"] == nil {
		t.Fatalf("fetch_doc = %v", m)
	}
}

// Links to connected documents in a task reach its run already read, fenced
// as outside material; other links stay links.
func TestTaskPromptReadsLinkedDocuments(t *testing.T) {
	srv, _ := docServer(t)
	task := &domain.Task{ID: "task_1", WorkspaceID: "ws_default", Title: "Ship it",
		Body: "Spec: https://wiki.test/p/7. Old: https://wiki.test/p/7 and https://github.com/acme/api/issues/1"}
	prompt, err := srv.taskPrompt(t.Context(), task, "")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(prompt, "<external-document") != 1 || !strings.Contains(prompt, `url="https://wiki.test/p/7"`) || !strings.Contains(prompt, "read with wiki-token") {
		t.Fatalf("prompt = %s", prompt)
	}
	if strings.Contains(prompt, `url="https://github.com`) {
		t.Fatal("a link no document platform owns was fetched")
	}
	plain, _ := srv.taskPrompt(t.Context(), &domain.Task{ID: "task_2", WorkspaceID: "ws_default", Title: "No links"}, "")
	if strings.Contains(plain, "Linked documents") {
		t.Fatalf("a task without links got %q", plain)
	}
}

// A run's write waits for a person and happens once they approve; a denied
// one never reaches the platform, and a connection without a place to write
// stays read-only.
func TestDocWriteWaitsForApproval(t *testing.T) {
	srv, st := docServer(t)
	docWrites = nil
	ctx := t.Context()
	if _, err := srv.writeDoc(ctx, "ws_default", "", docWriteRequest{Action: "create", Title: "Plan", Markdown: "# Plan"}); !errors.Is(err, errNoDocTarget) {
		t.Fatalf("a read-only connection took a write: %v", err)
	}
	conn, _ := st.GetConnection(ctx, "conn_wiki")
	conn.Settings = map[string]string{"writeParent": "https://wiki.test/p/home"}
	if err := st.UpsertConnection(ctx, conn); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateRun(ctx, &domain.Run{ID: "run_w", WorkspaceID: "ws_default", Status: domain.RunRunning}); err != nil {
		t.Fatal(err)
	}
	write, err := srv.writeDoc(ctx, "ws_default", "run_w", docWriteRequest{Action: "create", Title: "Plan", Markdown: "# Plan"})
	if err != nil || write.Status != domain.DocWritePending || len(docWrites) != 0 {
		t.Fatalf("write = %+v, %v; platform saw %v", write, err, docWrites)
	}
	approval, _ := st.GetApproval(ctx, write.ApprovalID)
	if ok, err := srv.applyDecision(ctx, approval, domain.ApprovalApproved, "me"); err != nil || !ok {
		t.Fatalf("approve = %v, %v", ok, err)
	}
	if len(docWrites) != 1 || docWrites[0] != "create https://wiki.test/p/home Plan wiki-token" {
		t.Fatalf("platform saw %v", docWrites)
	}
	again, _ := srv.writeDoc(ctx, "ws_default", "run_w", docWriteRequest{Action: "append", URL: "https://wiki.test/p/9", Markdown: "## More"})
	approval, _ = st.GetApproval(ctx, again.ApprovalID)
	if _, err := srv.applyDecision(ctx, approval, domain.ApprovalDenied, "me"); err != nil || len(docWrites) != 1 {
		t.Fatalf("a denied write reached the platform: %v %v", docWrites, err)
	}
	conn.Settings["writeAuto"] = "true"
	_ = st.UpsertConnection(ctx, conn)
	auto, err := srv.writeDoc(ctx, "ws_default", "run_w", docWriteRequest{Action: "append", URL: "https://wiki.test/p/9", Markdown: "## Auto"})
	if err != nil || auto.Status != domain.DocWriteDone || len(docWrites) != 2 {
		t.Fatalf("a connection that writes freely: %+v %v %v", auto, err, docWrites)
	}
}

// Only settings the platform declares are kept, each of its own kind, and an
// empty value clears one.
func TestPatchConnectionSettings(t *testing.T) {
	srv, _ := docServer(t)
	conn := &domain.Connection{ID: "c", Provider: "wiki"}
	ad, _ := srv.integrations.Get("wiki")
	ad.Manifest.Settings = integration.WriteSettings()
	if err := srv.patchConnectionSettings(conn, map[string]string{"writeParent": "https://wiki.test/p/home", "writeAuto": "true"}); err != nil || conn.Settings["writeAuto"] != "true" {
		t.Fatalf("settings = %v, %v", conn.Settings, err)
	}
	for _, bad := range []map[string]string{{"writeParent": "home"}, {"writeAuto": "yes"}, {"other": "x"}} {
		if err := srv.patchConnectionSettings(conn, bad); err == nil {
			t.Errorf("%v was accepted", bad)
		}
	}
	if err := srv.patchConnectionSettings(conn, map[string]string{"writeAuto": ""}); err != nil || conn.Settings["writeAuto"] != "" || conn.Settings["writeParent"] == "" {
		t.Fatalf("clearing one setting = %v, %v", conn.Settings, err)
	}
}
