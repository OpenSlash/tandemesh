package plane

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

type commentRow struct {
	ID              string `json:"id"`
	CommentStripped string `json:"comment_stripped"`
	CommentHTML     string `json:"comment_html"`
	ExternalSource  string `json:"external_source"`
	CreatedAt       string `json:"created_at"`
	CreatedBy       string `json:"created_by"`
	Actor           string `json:"actor"`
}

type commentPage struct {
	Results         []commentRow `json:"results"`
	NextCursor      string       `json:"next_cursor"`
	NextPageResults bool         `json:"next_page_results"`
}

func (a *Adapter) ListComments(ctx context.Context, cred integration.Credential, ref domain.WorkRef) ([]integration.Comment, error) {
	slug, project, err := splitProjectInstance(ref.Instance)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("/workspaces/%s/projects/%s/issues/%s/comments/?per_page=100", url.PathEscape(slug), url.PathEscape(project), url.PathEscape(ref.ID))
	var list []commentRow
	cursor := ""
	seenCursors := map[string]bool{}
	for {
		pagePath := path
		if cursor != "" {
			pagePath += "&cursor=" + url.QueryEscape(cursor)
		}
		raw, status, err := a.do(ctx, "GET", a.apiAt(cred, pagePath), cred, nil)
		if err != nil {
			if status == 404 && cursor == "" {
				return nil, nil
			}
			return nil, err
		}
		var rows []commentRow
		if json.Unmarshal(raw, &rows) == nil {
			list = append(list, rows...)
			break
		}
		var page commentPage
		if err := json.Unmarshal(raw, &page); err != nil {
			return nil, fmt.Errorf("plane: decode comments: %w", err)
		}
		list = append(list, page.Results...)
		if !page.NextPageResults {
			break
		}
		if page.NextCursor == "" || seenCursors[page.NextCursor] {
			return nil, fmt.Errorf("plane: invalid comments pagination cursor")
		}
		cursor = page.NextCursor
		seenCursors[cursor] = true
	}
	if len(list) == 0 {
		return nil, nil
	}
	out := make([]integration.Comment, 0, len(list))
	members := a.memberIndex(ctx, cred, slug)
	for _, row := range list {
		body := row.CommentStripped
		if body == "" {
			body = stripHTML(row.CommentHTML)
		}
		body = markOutbound(body, row.CommentHTML, row.ExternalSource)
		created, _ := time.Parse(time.RFC3339, row.CreatedAt)
		author := row.Actor
		if author == "" {
			author = row.CreatedBy
		}
		if name, ok := members[author]; ok && name != "" {
			author = name
		}
		out = append(out, integration.Comment{ID: row.ID, Author: author, Body: body, CreatedAt: created})
	}
	return out, nil
}
