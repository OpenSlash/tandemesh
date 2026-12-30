package jira

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// searchPageMax is the most issues asked for in one request.
const searchPageMax = 100

// searchIssues returns up to limit issues matching jql, after skipping the
// first skip ones. Jira Cloud pages by token only, so skipped issues are
// walked through, asking for nothing but their keys. custom names the custom
// fields to read, by their Jira ID.
func (a *Adapter) searchIssues(ctx context.Context, cred integration.Credential, instance, jql string, custom map[string]string, skip, limit int) ([]integration.WorkItem, error) {
	fields := "summary,description,labels,assignee,updated,status,priority,components,fixVersions,attachment"
	for id := range custom {
		fields += "," + id
	}
	var (
		found = []integration.WorkItem{}
		token string
	)
	for skip > 0 || len(found) < limit {
		query := url.Values{"jql": {jql}}
		if skip > 0 {
			query.Set("fields", "key")
			query.Set("maxResults", strconv.Itoa(min(skip, searchPageMax)))
		} else {
			query.Set("fields", fields)
			query.Set("maxResults", strconv.Itoa(min(limit-len(found), searchPageMax)))
		}
		if token != "" {
			query.Set("nextPageToken", token)
		}
		page, err := a.searchPage(ctx, cred, instance+"/rest/api/2/search/jql?"+query.Encode())
		if err != nil {
			return nil, err
		}
		// A page may hold fewer issues than asked for and still not be the last.
		if skip > 0 {
			skip -= len(page.Issues)
		} else {
			for _, raw := range page.Issues {
				item, err := workItem(instance, raw, custom)
				if err != nil {
					return nil, err
				}
				found = append(found, item)
			}
		}
		if page.NextPageToken == "" || page.NextPageToken == token {
			break
		}
		token = page.NextPageToken
	}
	return found, nil
}

type searchResult struct {
	Issues        []json.RawMessage `json:"issues"`
	NextPageToken string            `json:"nextPageToken"`
}

// searchPage reads one page, waiting when Jira limits the rate.
func (a *Adapter) searchPage(ctx context.Context, cred integration.Credential, endpoint string) (searchResult, error) {
	for attempt := 1; ; attempt++ {
		resp, err := a.do(ctx, http.MethodGet, endpoint, cred, nil)
		if err != nil {
			return searchResult{}, err
		}
		if resp.StatusCode == http.StatusTooManyRequests && attempt < 3 {
			_ = resp.Body.Close()
			wait := 5 * time.Second
			if seconds, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && seconds > 0 && seconds <= 60 {
				wait = time.Duration(seconds) * time.Second
			}
			select {
			case <-ctx.Done():
				return searchResult{}, ctx.Err()
			case <-time.After(wait):
			}
			continue
		}
		return decodeSearch(resp)
	}
}

func decodeSearch(resp *http.Response) (searchResult, error) {
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		// Jira explains what is wrong with a query or an endpoint.
		var problem struct {
			Messages []string `json:"errorMessages"`
		}
		// The status says enough when the body is something else.
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&problem)
		return searchResult{}, fmt.Errorf("jira search: status %d %s", resp.StatusCode, strings.Join(problem.Messages, " "))
	}
	var out searchResult
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return searchResult{}, fmt.Errorf("jira search: %w", err)
	}
	return out, nil
}

// workItem converts one issue of a search result.
func workItem(instance string, raw json.RawMessage, custom map[string]string) (integration.WorkItem, error) {
	var issue struct {
		Key    string `json:"key"`
		Fields struct {
			Summary     string          `json:"summary"`
			Description json.RawMessage `json:"description"`
			Labels      []string        `json:"labels"`
			Updated     string          `json:"updated"`
			Priority    *struct {
				Name string `json:"name"`
			} `json:"priority"`
			Components []struct {
				Name string `json:"name"`
			} `json:"components"`
			FixVersions []struct {
				Name string `json:"name"`
			} `json:"fixVersions"`
			Attachment []struct {
				ID       string `json:"id"`
				Filename string `json:"filename"`
				Content  string `json:"content"`
				MimeType string `json:"mimeType"`
				Size     int64  `json:"size"`
				Author   struct {
					DisplayName string `json:"displayName"`
				} `json:"author"`
			} `json:"attachment"`
			Status *struct {
				Name           string `json:"name"`
				StatusCategory struct {
					Key string `json:"key"`
				} `json:"statusCategory"`
			} `json:"status"`
			Assignee *struct {
				DisplayName string `json:"displayName"`
			} `json:"assignee"`
		} `json:"fields"`
	}
	if err := json.Unmarshal(raw, &issue); err != nil {
		return integration.WorkItem{}, fmt.Errorf("decode issue: %w", err)
	}
	var all struct {
		Fields map[string]json.RawMessage `json:"fields"`
	}
	if err := json.Unmarshal(raw, &all); err != nil {
		return integration.WorkItem{}, fmt.Errorf("decode issue: %w", err)
	}
	assignee := ""
	if issue.Fields.Assignee != nil {
		assignee = issue.Fields.Assignee.DisplayName
	}
	priority := ""
	if issue.Fields.Priority != nil {
		priority = issue.Fields.Priority.Name
	}
	components := make([]string, 0, len(issue.Fields.Components))
	for _, component := range issue.Fields.Components {
		components = append(components, component.Name)
	}
	versions := make([]string, 0, len(issue.Fields.FixVersions))
	for _, version := range issue.Fields.FixVersions {
		versions = append(versions, version.Name)
	}
	status, group := "", ""
	if issue.Fields.Status != nil {
		status = issue.Fields.Status.Name
		switch issue.Fields.Status.StatusCategory.Key {
		case "new":
			group = "unstarted"
		case "indeterminate":
			group = "started"
		case "done":
			group = "completed"
		}
	}
	attachments := make([]integration.Attachment, 0, len(issue.Fields.Attachment))
	for _, attachment := range issue.Fields.Attachment {
		attachments = append(attachments, integration.Attachment{
			ID: attachment.ID, Name: attachment.Filename, URL: attachment.Content,
			Mime: attachment.MimeType, Size: attachment.Size, Author: attachment.Author.DisplayName,
		})
	}
	fields := jiraFields(priority, components, versions)
	for id, name := range custom {
		if value, ok := all.Fields[id]; ok {
			if parsed := jiraRawValues(value); len(parsed) > 0 {
				fields[name] = parsed
			}
		}
	}
	// An issue without a readable time counts as never updated.
	updated, _ := time.Parse("2006-01-02T15:04:05.000-0700", issue.Fields.Updated)
	return integration.WorkItem{
		Ref: domain.WorkRef{
			Provider: "jira", Instance: instance, Type: "issue",
			ID: issue.Key, URL: instance + "/browse/" + issue.Key, Revision: issue.Fields.Updated,
		},
		Title: issue.Fields.Summary, Body: descriptionText(issue.Fields.Description),
		Labels: projectFields(issue.Fields.Labels, priority, components, versions),
		Fields: fields, Assignee: assignee, Attachments: attachments, Updated: updated, Status: status, StatusGroup: group,
	}, nil
}

// descriptionText reads a description: text from the version 2 API and
// webhooks, a document from version 3.
func descriptionText(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	}
	return strings.TrimSpace(adfToMarkdown(raw))
}
