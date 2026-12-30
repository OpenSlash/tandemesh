package jira

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func (a *Adapter) ListComments(ctx context.Context, cred integration.Credential, ref domain.WorkRef) ([]integration.Comment, error) {
	instance := strings.TrimRight(ref.Instance, "/")
	if instance == "" {
		return nil, fmt.Errorf("jira: instance is required")
	}
	var result []integration.Comment
	for startAt := 0; ; {
		endpoint := fmt.Sprintf("%s/rest/api/2/issue/%s/comment?maxResults=100&startAt=%d&expand=properties", instance, url.PathEscape(ref.ID), startAt)
		resp, err := a.do(ctx, http.MethodGet, endpoint, cred, nil)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode == 404 {
			_ = resp.Body.Close()
			return result, nil
		}
		if resp.StatusCode >= 300 {
			_ = resp.Body.Close()
			return nil, fmt.Errorf("jira comments: status %d", resp.StatusCode)
		}
		var out struct {
			StartAt    int `json:"startAt"`
			MaxResults int `json:"maxResults"`
			Total      int `json:"total"`
			Comments   []struct {
				ID      string          `json:"id"`
				Body    json.RawMessage `json:"body"`
				Created string          `json:"created"`
				Author  *struct {
					DisplayName string `json:"displayName"`
				} `json:"author"`
				Properties []struct {
					Key string `json:"key"`
				} `json:"properties"`
			} `json:"comments"`
		}
		err = json.NewDecoder(resp.Body).Decode(&out)
		_ = resp.Body.Close()
		if err != nil {
			return nil, err
		}
		for _, row := range out.Comments {
			body := string(row.Body)
			var text string
			if err := json.Unmarshal(row.Body, &text); err == nil {
				body = wikiToMarkdown(text)
			} else if markdown := adfToMarkdown(row.Body); markdown != "" {
				body = markdown
			}
			author := ""
			if row.Author != nil {
				author = row.Author.DisplayName
			}
			for _, prop := range row.Properties {
				if prop.Key == outboundProperty {
					body += "\n\n" + integration.OutboundCommentMarker
				}
			}
			created, _ := time.Parse("2006-01-02T15:04:05.000-0700", row.Created)
			result = append(result, integration.Comment{ID: row.ID, Author: author, Body: body, CreatedAt: created})
		}
		if len(out.Comments) == 0 {
			return result, nil
		}
		startAt += len(out.Comments)
		pageSize := out.MaxResults
		if pageSize <= 0 {
			pageSize = 100
		}
		if len(out.Comments) < pageSize || (out.Total > 0 && startAt >= out.Total) {
			return result, nil
		}
	}
}
