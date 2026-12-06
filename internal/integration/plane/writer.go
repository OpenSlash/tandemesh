package plane

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// Comment implements integration.WorkWriter.
func (a *Adapter) Comment(ctx context.Context, work domain.WorkRef, cred integration.Credential, markdown string) (string, error) {
	slug, project, err := splitProjectInstance(work.Instance)
	if err != nil {
		return "", err
	}
	if !strings.Contains(markdown, integration.OutboundCommentMarker) {
		markdown += "\n\n" + integration.OutboundCommentMarker
	}
	// The markers stay HTML comments so Plane does not show them; Plane drops
	// them from comment_stripped, so external_source marks the comment too.
	body := map[string]any{
		"comment_html":     commentHTML(markdown),
		"comment_stripped": strings.TrimSpace(hiddenMarker.ReplaceAllString(markdown, "")),
		"external_source":  outboundSource,
		"external_id":      strconv.FormatInt(time.Now().UnixNano(), 36),
	}
	paths := []string{
		fmt.Sprintf("/workspaces/%s/projects/%s/work-items/%s/comments/", url.PathEscape(slug), url.PathEscape(project), url.PathEscape(work.ID)),
		fmt.Sprintf("/workspaces/%s/projects/%s/issues/%s/comments/", url.PathEscape(slug), url.PathEscape(project), url.PathEscape(work.ID)),
	}
	for _, path := range paths {
		raw, status, err := a.do(ctx, "POST", a.apiAt(cred, path), cred, body)
		if err != nil {
			if status == 404 {
				continue
			}
			return "", err
		}
		var out struct {
			ID json.RawMessage `json:"id"`
		}
		_ = json.Unmarshal(raw, &out)
		var id string
		if json.Unmarshal(out.ID, &id) != nil {
			var n int
			if json.Unmarshal(out.ID, &n) == nil {
				id = fmt.Sprintf("%d", n)
			}
		}
		if id != "" {
			return id, nil
		}
		return "comment", nil
	}
	return "", fmt.Errorf("plane: comment endpoint not found")
}

// outboundSource is the external_source of comments Tandemesh writes.
const outboundSource = "tandemesh"

var hiddenMarker = regexp.MustCompile(`<!-- tandemesh:[^>]*-->`)

// commentHTML renders text as one paragraph, escaped except for the hidden
// markers.
func commentHTML(text string) string {
	escape := func(s string) string { return strings.ReplaceAll(html.EscapeString(s), "\n", "<br/>") }
	var b strings.Builder
	last := 0
	for _, loc := range hiddenMarker.FindAllStringIndex(text, -1) {
		b.WriteString(escape(text[last:loc[0]]))
		b.WriteString(text[loc[0]:loc[1]])
		last = loc[1]
	}
	b.WriteString(escape(text[last:]))
	return "<p>" + b.String() + "</p>"
}

// markOutbound restores the marker on a comment Tandemesh wrote, which Plane
// strips from comment_stripped, so sync does not take it for someone else's.
func markOutbound(text, commentHTML, source string) string {
	if strings.Contains(text, integration.OutboundCommentMarker) {
		return text
	}
	if source == outboundSource || strings.Contains(commentHTML, integration.OutboundCommentMarker) {
		return strings.TrimSpace(text) + "\n\n" + integration.OutboundCommentMarker
	}
	return text
}

// Transition implements integration.WorkWriter by patching the work item state.
func (a *Adapter) Transition(ctx context.Context, work domain.WorkRef, cred integration.Credential, to string) error {
	slug, project, err := splitProjectInstance(work.Instance)
	if err != nil {
		return err
	}
	body := map[string]any{"state": to}
	paths := []string{
		fmt.Sprintf("/workspaces/%s/projects/%s/work-items/%s/", url.PathEscape(slug), url.PathEscape(project), url.PathEscape(work.ID)),
		fmt.Sprintf("/workspaces/%s/projects/%s/issues/%s/", url.PathEscape(slug), url.PathEscape(project), url.PathEscape(work.ID)),
	}
	for _, path := range paths {
		_, status, err := a.do(ctx, "PATCH", a.apiAt(cred, path), cred, body)
		if err != nil {
			if status == 404 {
				continue
			}
			return err
		}
		return nil
	}
	return fmt.Errorf("plane: transition endpoint not found")
}

// Attach implements integration.WorkWriter. Plane attachments need an upload
// handshake that is not implemented yet.
func (a *Adapter) Attach(context.Context, domain.WorkRef, integration.Credential, string, string) error {
	return integration.ErrUnsupported
}

// Assign implements integration.AssigneeWriter.
func (a *Adapter) Assign(ctx context.Context, work domain.WorkRef, cred integration.Credential, assignee string) error {
	slug, project, err := splitProjectInstance(work.Instance)
	if err != nil {
		return err
	}
	body := map[string]any{"assignees": []string{assignee}}
	paths := []string{
		fmt.Sprintf("/workspaces/%s/projects/%s/work-items/%s/", url.PathEscape(slug), url.PathEscape(project), url.PathEscape(work.ID)),
		fmt.Sprintf("/workspaces/%s/projects/%s/issues/%s/", url.PathEscape(slug), url.PathEscape(project), url.PathEscape(work.ID)),
	}
	for _, path := range paths {
		_, status, err := a.do(ctx, "PATCH", a.apiAt(cred, path), cred, body)
		if err != nil {
			if status == 404 {
				continue
			}
			return err
		}
		return nil
	}
	return fmt.Errorf("plane: assign endpoint not found")
}
