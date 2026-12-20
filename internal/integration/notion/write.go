package notion

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// maxBlocksPerCall is how many children Notion takes in one request.
const maxBlocksPerCall = 100

// CreateDoc implements integration.DocWriter: a page under the parent page.
func (a *Adapter) CreateDoc(ctx context.Context, cred integration.Credential, draft integration.DocDraft) (integration.Document, error) {
	parent := pageID(draft.Parent)
	if parent == "" {
		return integration.Document{}, errors.New("notion: where agents write must be a page link")
	}
	blocks := markdownBlocks(draft.Markdown)
	first := blocks[:min(len(blocks), maxBlocksPerCall)]
	var page struct {
		ID  string `json:"id"`
		URL string `json:"url"`
	}
	body := map[string]any{
		"parent":     map[string]any{"page_id": parent},
		"properties": map[string]any{"title": map[string]any{"title": plainText(draft.Title)}},
		"children":   first,
	}
	if err := a.send(ctx, cred, http.MethodPost, "/v1/pages", body, &page); err != nil {
		return integration.Document{}, err
	}
	if err := a.appendBlocks(ctx, cred, page.ID, blocks[len(first):]); err != nil {
		return integration.Document{Title: draft.Title, URL: page.URL}, fmt.Errorf("notion: the page was made but not all of it was written: %w", err)
	}
	return integration.Document{Title: draft.Title, URL: page.URL}, nil
}

// AppendDoc implements integration.DocWriter: blocks after the page's last.
func (a *Adapter) AppendDoc(ctx context.Context, cred integration.Credential, link, markdown string) (integration.Document, error) {
	id := pageID(link)
	if id == "" {
		return integration.Document{}, errors.New("notion: not a page link")
	}
	if err := a.appendBlocks(ctx, cred, id, markdownBlocks(markdown)); err != nil {
		return integration.Document{}, err
	}
	title, _ := a.getPage(ctx, cred, id)
	return integration.Document{Title: title, URL: link}, nil
}

func (a *Adapter) appendBlocks(ctx context.Context, cred integration.Credential, id string, blocks []block) error {
	for len(blocks) > 0 {
		n := min(len(blocks), maxBlocksPerCall)
		if err := a.send(ctx, cred, http.MethodPatch, "/v1/blocks/"+url.PathEscape(id)+"/children", map[string]any{"children": blocks[:n]}, nil); err != nil {
			return err
		}
		blocks = blocks[n:]
	}
	return nil
}

// send calls the API and turns a refusal into what to do about it.
func (a *Adapter) send(ctx context.Context, cred integration.Credential, method, path string, body, out any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, a.baseURLFor(cred)+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	a.headers(req, cred)
	resp, err := a.client().Do(req)
	if err != nil {
		return fmt.Errorf("notion: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		var failed struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&failed)
		switch failed.Code {
		case "object_not_found", "restricted_resource":
			return fmt.Errorf("notion: the integration cannot reach this page (%s); share it with the integration under the page's Connections", failed.Message)
		}
		return fmt.Errorf("notion: status %d %s", resp.StatusCode, failed.Message)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
