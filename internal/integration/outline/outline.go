// Package outline implements the Outline wiki document source.
package outline

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// Adapter implements integration.Docs over the Outline API.
type Adapter struct {
	BaseURL    string // e.g. https://app.getoutline.com or a self-hosted instance
	HTTPClient *http.Client
}

// New builds the Outline integration.
func New() *integration.Integration {
	a := &Adapter{HTTPClient: &http.Client{Timeout: 20 * time.Second}}
	return &integration.Integration{
		Manifest: integration.Manifest{
			ID:           "outline",
			Name:         "Outline",
			Kind:         integration.KindDoc,
			Auth:         integration.AuthToken,
			Capabilities: []integration.Capability{integration.CapSearch, integration.CapFetch},
			ConfigFields: []integration.ConfigField{
				{Key: "token", LabelKey: "providers.token", Type: "password", Required: true, Secret: true},
				{Key: "baseUrl", LabelKey: "providers.baseUrl", Type: "url", Required: true, Placeholder: "https://app.getoutline.com"},
			},
			Settings: integration.WriteSettings(),
		},
		Docs:  a,
		Probe: a,
	}
}

// Search implements integration.Docs.
func (a *Adapter) Search(ctx context.Context, cred integration.Credential, query string, limit int) ([]integration.DocHit, error) {
	if strings.TrimSpace(query) == "" {
		return nil, errors.New("outline: empty query")
	}
	if limit <= 0 || limit > 25 {
		limit = 10
	}
	var out struct {
		Data []struct {
			Document struct {
				ID    string `json:"id"`
				Title string `json:"title"`
				URL   string `json:"url"`
			} `json:"document"`
			Context string `json:"context"`
		} `json:"data"`
	}
	if err := a.post(ctx, cred, "/api/documents.search", map[string]any{"query": query, "limit": limit}, &out); err != nil {
		return nil, err
	}
	hits := make([]integration.DocHit, 0, len(out.Data))
	for _, item := range out.Data {
		hits = append(hits, integration.DocHit{
			ID:      item.Document.ID,
			Title:   item.Document.Title,
			URL:     a.absolute(cred, item.Document.URL),
			Snippet: item.Context,
		})
	}
	return hits, nil
}

// Fetch implements integration.Docs by document id or URL.
func (a *Adapter) Fetch(ctx context.Context, cred integration.Credential, ref string) (integration.Document, error) {
	id := documentID(ref)
	if id == "" {
		return integration.Document{}, errors.New("outline: cannot resolve document id")
	}
	var out struct {
		Data struct {
			ID        string `json:"id"`
			Title     string `json:"title"`
			Text      string `json:"text"`
			URL       string `json:"url"`
			UpdatedAt string `json:"updatedAt"`
		} `json:"data"`
	}
	if err := a.post(ctx, cred, "/api/documents.info", map[string]any{"id": id}, &out); err != nil {
		return integration.Document{}, err
	}
	return integration.Document{
		Title:     out.Data.Title,
		URL:       a.absolute(cred, out.Data.URL),
		Text:      strings.TrimSpace(out.Data.Text),
		UpdatedAt: out.Data.UpdatedAt,
	}, nil
}

func (a *Adapter) post(ctx context.Context, cred integration.Credential, path string, body any, out any) error {
	raw, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURLFor(cred)+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	a.headers(req, cred)
	resp, err := a.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return errors.New("outline: unauthorized")
	}
	if resp.StatusCode >= 300 {
		var failed struct {
			Message string `json:"message"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&failed)
		if resp.StatusCode == http.StatusForbidden {
			return fmt.Errorf("outline: the API key may not do this (%s); give it write access", failed.Message)
		}
		return fmt.Errorf("outline: status %d %s", resp.StatusCode, failed.Message)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (a *Adapter) headers(req *http.Request, cred integration.Credential) {
	req.Header.Set("Authorization", "Bearer "+cred.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
}

// baseURLFor prefers the instance configured on the connection, so
// self-hosted Outline works without a process-wide setting.
func (a *Adapter) baseURLFor(cred integration.Credential) string {
	if cred.BaseURL != "" {
		return strings.TrimRight(cred.BaseURL, "/")
	}
	return a.baseURL()
}

func (a *Adapter) baseURL() string {
	if a.BaseURL != "" {
		return strings.TrimRight(a.BaseURL, "/")
	}
	return "https://app.getoutline.com"
}

func (a *Adapter) client() *http.Client {
	if a.HTTPClient != nil {
		return a.HTTPClient
	}
	return http.DefaultClient
}

func (a *Adapter) absolute(cred integration.Credential, link string) string {
	if link == "" || strings.HasPrefix(link, "http://") || strings.HasPrefix(link, "https://") {
		return link
	}
	return a.baseURLFor(cred) + "/" + strings.TrimLeft(link, "/")
}

// documentID accepts a raw id or an Outline document URL.
func documentID(ref string) string {
	ref = strings.TrimSpace(ref)
	ref = strings.TrimPrefix(ref, "outline:")
	if ref == "" {
		return ""
	}
	if u, err := url.Parse(ref); err == nil && u.Host != "" {
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) >= 2 && parts[0] == "doc" {
			slug := parts[1]
			if idx := strings.LastIndex(slug, "-"); idx >= 0 && idx+1 < len(slug) {
				return slug[idx+1:]
			}
			return slug
		}
		return ""
	}
	return ref
}

// OwnsLink implements integration.DocLinks: an Outline document lives on the
// instance the connection points at.
func (a *Adapter) OwnsLink(cred integration.Credential, link string) bool {
	base := cred.BaseURL
	if base == "" {
		base = a.BaseURL
	}
	b, err := url.Parse(base)
	if err != nil || b.Host == "" {
		return false
	}
	u, err := url.Parse(link)
	return err == nil && strings.EqualFold(u.Host, b.Host) && strings.HasPrefix(u.Path, "/doc/")
}

// outlineDoc is a document as Outline returns it after a write.
type outlineDoc struct {
	Data struct {
		ID           string `json:"id"`
		Title        string `json:"title"`
		URL          string `json:"url"`
		CollectionID string `json:"collectionId"`
		UpdatedAt    string `json:"updatedAt"`
	} `json:"data"`
}

func (a *Adapter) written(cred integration.Credential, d outlineDoc) integration.Document {
	return integration.Document{Title: d.Data.Title, URL: a.absolute(cred, d.Data.URL), UpdatedAt: d.Data.UpdatedAt}
}

// CreateDoc implements integration.DocWriter. The parent is a collection's
// link, or a document's, which the new one then nests under.
func (a *Adapter) CreateDoc(ctx context.Context, cred integration.Credential, draft integration.DocDraft) (integration.Document, error) {
	body := map[string]any{"title": draft.Title, "text": draft.Markdown, "publish": true}
	if id := documentID(draft.Parent); id != "" {
		var parent outlineDoc
		if err := a.post(ctx, cred, "/api/documents.info", map[string]any{"id": id}, &parent); err != nil {
			return integration.Document{}, fmt.Errorf("outline: read the parent document: %w", err)
		}
		body["collectionId"], body["parentDocumentId"] = parent.Data.CollectionID, parent.Data.ID
	} else {
		id, err := a.collectionID(ctx, cred, draft.Parent)
		if err != nil {
			return integration.Document{}, err
		}
		body["collectionId"] = id
	}
	var out outlineDoc
	if err := a.post(ctx, cred, "/api/documents.create", body, &out); err != nil {
		return integration.Document{}, err
	}
	return a.written(cred, out), nil
}

// AppendDoc implements integration.DocWriter with Outline's own append, so
// the document's text is never rewritten.
func (a *Adapter) AppendDoc(ctx context.Context, cred integration.Credential, link, markdown string) (integration.Document, error) {
	id := documentID(link)
	if id == "" {
		return integration.Document{}, errors.New("outline: not a document link")
	}
	var out outlineDoc
	if err := a.post(ctx, cred, "/api/documents.update", map[string]any{"id": id, "text": "\n\n" + markdown, "append": true}, &out); err != nil {
		return integration.Document{}, err
	}
	return a.written(cred, out), nil
}

// collectionID finds the collection a link such as
// https://wiki.example.com/collection/engineering-AbC123 names, by the
// urlId at its end.
func (a *Adapter) collectionID(ctx context.Context, cred integration.Credential, link string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(link))
	parts := []string{}
	if err == nil {
		parts = strings.Split(strings.Trim(u.Path, "/"), "/")
	}
	if len(parts) < 2 || parts[0] != "collection" {
		return "", fmt.Errorf("outline: where agents write must be a collection or document link, not %q", link)
	}
	slug := parts[1]
	urlID := slug[strings.LastIndex(slug, "-")+1:]
	for offset := 0; offset < 1000; offset += 100 {
		var page struct {
			Data []struct {
				ID    string `json:"id"`
				URLID string `json:"urlId"`
				URL   string `json:"url"`
			} `json:"data"`
		}
		if err := a.post(ctx, cred, "/api/collections.list", map[string]any{"limit": 100, "offset": offset}, &page); err != nil {
			return "", err
		}
		for _, c := range page.Data {
			if c.URLID == urlID || c.ID == urlID || strings.HasSuffix(c.URL, "/"+slug) {
				return c.ID, nil
			}
		}
		if len(page.Data) < 100 {
			break
		}
	}
	return "", fmt.Errorf("outline: no collection at %s that this API key can see", link)
}
