package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

const (
	// maxDocWrite bounds what one call writes.
	maxDocWrite = 200_000
	// docWriteApprovalTTL leaves a person a working day to look at a write.
	docWriteApprovalTTL = 24 * time.Hour
	// docWriteTool names the approval a write waits on.
	docWriteTool = "write_doc"
	docWriteWait = 45 * time.Second
)

// errNoDocTarget means no document platform here lets agents write.
var errNoDocTarget = errors.New("no connected document platform here lets agents write: set where agents write on the connection (Integrations → the platform → Edit)")

// writableSources are the document sources of a workspace agents may write
// to: those whose platform writes and whose connection says where.
func (s *Server) writableSources(ctx context.Context, workspaceID, provider string) []docSource {
	var out []docSource
	for _, src := range s.docSources(ctx, workspaceID, provider) {
		if _, ok := integration.As[integration.DocWriter](src.docs); ok && strings.TrimSpace(src.conn.Settings[integration.SettingWriteParent]) != "" {
			out = append(out, src)
		}
	}
	return out
}

type docWriteRequest struct {
	Action     string `json:"action"`
	Title      string `json:"title"`
	Markdown   string `json:"markdown"`
	URL        string `json:"url"`
	Provider   string `json:"provider"`
	Connection string `json:"connection"`
	Workspace  string `json:"workspace"`
}

// docWriteTarget picks the connection a write goes to.
func (s *Server) docWriteTarget(ctx context.Context, workspaceID string, req docWriteRequest) (docSource, error) {
	sources := s.writableSources(ctx, workspaceID, req.Provider)
	if req.Connection != "" {
		for _, src := range sources {
			if src.conn.ID == req.Connection {
				return src, nil
			}
		}
		return docSource{}, errNoDocTarget
	}
	if req.Action == domain.DocAppend {
		for _, src := range sources {
			if linker, ok := integration.As[integration.DocLinks](src.docs); ok && linker.OwnsLink(src.cred, req.URL) {
				return src, nil
			}
		}
		return docSource{}, errNoDocTarget
	}
	switch len(sources) {
	case 0:
		return docSource{}, errNoDocTarget
	case 1:
		return sources[0], nil
	}
	var names []string
	for _, src := range sources {
		names = append(names, src.conn.Provider+" ("+src.conn.Name+")")
	}
	return docSource{}, fmt.Errorf("several document platforms take writes here: %s; choose one with provider", strings.Join(names, ", "))
}

// writeDoc records a write and either does it at once or waits for a
// person: an agent's run asks first unless the connection writes freely.
func (s *Server) writeDoc(ctx context.Context, workspaceID, runID string, req docWriteRequest) (*domain.DocWrite, error) {
	req.Markdown = strings.TrimSpace(req.Markdown)
	req.Title = strings.TrimSpace(req.Title)
	switch {
	case req.Action != domain.DocCreate && req.Action != domain.DocAppend:
		return nil, badRequest("action must be create or append")
	case req.Markdown == "":
		return nil, badRequest("markdown is required")
	case len(req.Markdown) > maxDocWrite:
		return nil, badRequest("markdown is over 200 KB; write less at a time")
	case req.Action == domain.DocCreate && req.Title == "":
		return nil, badRequest("title is required")
	case req.Action == domain.DocAppend && !isLink(req.URL):
		return nil, badRequest("url of the document to append to is required")
	}
	src, err := s.docWriteTarget(ctx, workspaceID, req)
	if err != nil {
		return nil, err
	}
	target := req.URL
	if req.Action == domain.DocCreate {
		target = src.conn.Settings[integration.SettingWriteParent]
	}
	write := &domain.DocWrite{
		ID: "dw_" + ulid.Make().String(), WorkspaceID: workspaceID, RunID: runID,
		ConnectionID: src.conn.ID, Provider: src.conn.Provider, Action: req.Action,
		Target: target, Title: req.Title, Body: req.Markdown, Status: domain.DocWriteWriting,
	}
	if runID == "" || src.conn.Settings[integration.SettingWriteAuto] == "true" {
		if err := s.store.CreateDocWrite(ctx, write); err != nil {
			return nil, err
		}
		s.performDocWrite(ctx, write)
		return write, nil
	}
	now := time.Now().UTC()
	approval := &domain.Approval{
		ID: "apr_" + ulid.Make().String(), WorkspaceID: workspaceID, RunID: runID, Tool: docWriteTool,
		Command: docWritePreview(write, src.conn.Name), Risk: "medium", Status: domain.ApprovalPending,
		RequestedAt: now, ExpiresAt: now.Add(docWriteApprovalTTL),
	}
	write.Status, write.ApprovalID = domain.DocWritePending, approval.ID
	if err := s.store.CreateDocWrite(ctx, write); err != nil {
		return nil, err
	}
	if err := s.store.CreateApproval(ctx, approval); err != nil {
		return nil, fmt.Errorf("ask to write: %w", err)
	}
	_, _ = s.store.AppendEvent(ctx, runID, "approval.requested", map[string]any{"approvalId": approval.ID, "tool": approval.Tool, "risk": approval.Risk})
	s.notifyApproval(ctx, approval)
	return write, nil
}

// docWritePreview is what the person approving reads: where it goes and the
// start of what will be written.
func docWritePreview(w *domain.DocWrite, source string) string {
	body := w.Body
	if utf8.RuneCountInString(body) > 1200 {
		body = string([]rune(body)[:1200]) + "\n…"
	}
	if w.Action == domain.DocCreate {
		return fmt.Sprintf("Create %q in %s under %s\n\n%s", w.Title, source, w.Target, body)
	}
	return fmt.Sprintf("Append to %s in %s\n\n%s", w.Target, source, body)
}

// performDocWrite writes a recorded write with its connection's current
// credential and records the outcome on the write and its run.
func (s *Server) performDocWrite(ctx context.Context, w *domain.DocWrite) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), docWriteWait)
	defer cancel()
	doc, err := s.docWriteOnce(ctx, w)
	status, errText := domain.DocWriteDone, ""
	if err != nil {
		status, errText = domain.DocWriteFailed, err.Error()
	}
	if _, ferr := s.store.FinishDocWrite(ctx, w.ID, domain.DocWriteWriting, status, doc.URL, errText); ferr != nil {
		s.log.Warn("record doc write", "id", w.ID, "err", ferr)
	}
	w.Status, w.URL, w.Error = status, doc.URL, errText
	if w.RunID == "" {
		return
	}
	if err != nil {
		_, _ = s.store.AppendEvent(ctx, w.RunID, "doc.write_failed", map[string]any{"writeId": w.ID, "provider": w.Provider, "action": w.Action, "title": w.Title, "error": errText})
		return
	}
	_, _ = s.store.AppendEvent(ctx, w.RunID, "doc.written", map[string]any{"writeId": w.ID, "provider": w.Provider, "action": w.Action, "title": doc.Title, "url": doc.URL})
}

func (s *Server) docWriteOnce(ctx context.Context, w *domain.DocWrite) (integration.Document, error) {
	conn, err := s.store.GetConnection(ctx, w.ConnectionID)
	if err != nil || conn == nil || !conn.Enabled {
		return integration.Document{}, errors.New("the document connection is gone or turned off")
	}
	ad, ok := s.integrations.Get(conn.Provider)
	if !ok || ad.Docs == nil {
		return integration.Document{}, errors.New("the document platform is not installed")
	}
	writer, ok := integration.As[integration.DocWriter](ad.Docs)
	if !ok {
		return integration.Document{}, integration.ErrUnsupported
	}
	cred := s.providerCredential(ctx, conn.Provider, conn.ID)
	if cred.BaseURL == "" {
		cred.BaseURL = conn.BaseURL
	}
	if w.Action == domain.DocCreate {
		return writer.CreateDoc(ctx, cred, integration.DocDraft{Parent: w.Target, Title: w.Title, Markdown: w.Body})
	}
	return writer.AppendDoc(ctx, cred, w.Target, w.Body)
}

// decideDocWrite carries out, or drops, the write an approval was about.
func (s *Server) decideDocWrite(ctx context.Context, approval *domain.Approval, decision string) {
	if approval.Tool != docWriteTool {
		return
	}
	w, err := s.store.DocWriteForApproval(ctx, approval.ID)
	if err != nil || w == nil {
		return
	}
	next := domain.DocWriteDenied
	if decision == domain.ApprovalApproved {
		next = domain.DocWriteWriting
	}
	if ok, err := s.store.FinishDocWrite(ctx, w.ID, domain.DocWritePending, next, "", ""); err != nil || !ok {
		return
	}
	if next == domain.DocWriteWriting {
		s.performDocWrite(ctx, w)
	}
}

// contextWrite writes a document for the caller: a task run through its
// document token, the assistant, or a person's AI tool.
func (s *Server) contextWrite(w http.ResponseWriter, r *http.Request) {
	var req docWriteRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	workspaceID := targetWorkspace(r, req.Workspace)
	runID := ""
	if claims, ok := assistantClaims(r.Context()); ok {
		runID = claims.RunID
		if claims.Workspace != "" {
			workspaceID = claims.Workspace
		}
	}
	if !s.requireWorkspace(w, r, workspaceID) {
		return
	}
	write, err := s.writeDoc(r.Context(), workspaceID, runID, req)
	var bad badRequest
	switch {
	case errors.As(err, &bad):
		writeErr(w, http.StatusBadRequest, "E_FIELDS", err.Error())
		return
	case errors.Is(err, errNoDocTarget):
		writeErr(w, http.StatusConflict, "E_NO_TARGET", err.Error())
		return
	case err != nil:
		writeErr(w, http.StatusBadRequest, "E_TARGET", err.Error())
		return
	}
	write.Body = ""
	writeJSON(w, http.StatusOK, write)
}

// badRequest is a write the caller must change.
type badRequest string

func (b badRequest) Error() string { return string(b) }
