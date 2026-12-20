package outline

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func TestSearchAndFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/documents.search":
			_, _ = w.Write([]byte(`{"data":[{"document":{"id":"doc-1","title":"Runbook","url":"/doc/runbook-abc123"},"context":"restart steps"}]}`))
		case "/api/documents.info":
			_, _ = w.Write([]byte(`{"data":{"id":"abc123","title":"Runbook","text":"# Restart\nDo the thing.","url":"/doc/runbook-abc123","updatedAt":"2026-10-30T00:00:00Z"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	// The instance address comes from the connection, as set in the UI.
	a := &Adapter{HTTPClient: srv.Client()}
	cred := integration.Credential{Provider: "outline", AccessToken: "tok", BaseURL: srv.URL}

	hits, err := a.Search(t.Context(), cred, "runbook", 5)
	if err != nil || len(hits) != 1 {
		t.Fatalf("hits = %+v err=%v", hits, err)
	}
	if hits[0].ID != "doc-1" || !strings.HasPrefix(hits[0].URL, srv.URL+"/doc/") {
		t.Fatalf("hit = %+v", hits[0])
	}

	doc, err := a.Fetch(t.Context(), cred, "abc123")
	if err != nil || doc.Title != "Runbook" || !strings.Contains(doc.Text, "Restart") {
		t.Fatalf("doc = %+v err=%v", doc, err)
	}
	byURL, err := a.Fetch(t.Context(), cred, srv.URL+"/doc/runbook-abc123")
	if err != nil || byURL.Text == "" {
		t.Fatalf("fetch by url: %+v err=%v", byURL, err)
	}
}

func TestUnauthorized(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	a := &Adapter{BaseURL: srv.URL, HTTPClient: srv.Client()}
	if _, err := a.Search(t.Context(), integration.Credential{AccessToken: "bad"}, "q", 1); err == nil {
		t.Fatal("unauthorized accepted")
	}
}

func TestOwnsLink(t *testing.T) {
	a := &Adapter{}
	cred := integration.Credential{BaseURL: "https://wiki.acme.test"}
	for link, want := range map[string]bool{
		"https://wiki.acme.test/doc/release-plan-AbC123": true,
		"https://wiki.acme.test/collection/eng":          false,
		"https://other.test/doc/release-plan-AbC123":     false,
	} {
		if got := a.OwnsLink(cred, link); got != want {
			t.Errorf("OwnsLink(%s) = %v, want %v", link, got, want)
		}
	}
}

// A document goes into the collection the link names; an append uses
// Outline's own append and never sends the existing text.
func TestWriteDocuments(t *testing.T) {
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		calls = append(calls, r.URL.Path)
		switch r.URL.Path {
		case "/api/collections.list":
			_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{
				{"id": "c-other", "urlId": "Zz9"}, {"id": "c-eng", "urlId": "AbC123", "url": "/collection/engineering-AbC123"},
			}})
		case "/api/documents.create":
			if body["collectionId"] != "c-eng" || body["title"] != "Plan" || body["publish"] != true {
				t.Errorf("create = %v", body)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"id": "d1", "title": "Plan", "url": "/doc/plan-Xy1"}})
		case "/api/documents.update":
			if body["id"] != "Xy1" || body["append"] != true || body["text"] != "\n\n## More" {
				t.Errorf("update = %v", body)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"id": "d1", "title": "Plan", "url": "/doc/plan-Xy1"}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	a := &Adapter{HTTPClient: srv.Client()}
	cred := integration.Credential{BaseURL: srv.URL, AccessToken: "k"}
	doc, err := a.CreateDoc(t.Context(), cred, integration.DocDraft{Parent: srv.URL + "/collection/engineering-AbC123", Title: "Plan", Markdown: "# Plan"})
	if err != nil || doc.URL != srv.URL+"/doc/plan-Xy1" {
		t.Fatalf("create = %+v, %v", doc, err)
	}
	if _, err := a.AppendDoc(t.Context(), cred, srv.URL+"/doc/plan-Xy1", "## More"); err != nil {
		t.Fatal(err)
	}
	if strings.Join(calls, ",") != "/api/collections.list,/api/documents.create,/api/documents.update" {
		t.Fatalf("calls = %v", calls)
	}
}
