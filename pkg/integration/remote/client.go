package remote

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// Dial connects to a plugin listening at target (unix:<path>), runs the
// handshake and returns the integration it serves. Its slots call the
// plugin; close the connection to stop using it.
func Dial(ctx context.Context, target string) (*integration.Integration, *grpc.ClientConn, error) {
	conn, err := grpc.NewClient(target,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultCallOptions(grpc.ForceCodec(codec{})))
	if err != nil {
		return nil, nil, err
	}
	it, err := handshake(ctx, conn)
	if err != nil {
		_ = conn.Close()
		return nil, nil, err
	}
	return it, conn, nil
}

func handshake(ctx context.Context, conn *grpc.ClientConn) (*integration.Integration, error) {
	c := &client{conn: conn}
	var init initResult
	if err := c.call(ctx, methodInitialize, params{}, &init, grpc.WaitForReady(true)); err != nil {
		return nil, fmt.Errorf("plugin handshake: %w", err)
	}
	if init.Protocol != 1 && init.Protocol != Protocol {
		return nil, fmt.Errorf("plugin %q speaks unsupported protocol %d; this plane supports 1 and %d", init.Manifest.ID, init.Protocol, Protocol)
	}
	c.id = init.Manifest.ID
	p := &proxy{c: c, slots: map[string]bool{}}
	for _, slot := range init.Slots {
		p.slots[slot] = true
	}
	p.protocol = init.Protocol
	it := &integration.Integration{Manifest: init.Manifest}
	// One proxy serves every slot, as an in-tree adapter usually does, so the
	// core finds an optional interface on whichever slot it looks.
	if p.slots[slotProbe] {
		it.Probe = p
	}
	if p.slots[slotWebhook] {
		it.Webhook = p
	}
	if p.slots[slotRegistrar] {
		it.Registrar = p
	}
	if p.slots[slotWork] {
		it.Work = p
	}
	if p.slots[slotChat] {
		it.Chat = p
	}
	if p.slots[slotApprover] {
		it.Approver = p
	}
	if p.slots[slotListener] {
		it.Listener = p
	}
	if p.slots[slotDocs] {
		it.Docs = p
	}
	if p.slots[slotReader] {
		it.Reader = p
	}
	if p.slots[slotStates] {
		it.States = p
	}
	if err := it.Validate(); err != nil {
		return nil, fmt.Errorf("plugin %q: %w", init.Manifest.ID, err)
	}
	return it, nil
}

// proxy carries every slot method to the plugin; Implements tells the core
// which optional interfaces the plugin really serves.
type proxy struct {
	c        *client
	slots    map[string]bool
	protocol int
}

func (p *proxy) Implements(target any) bool {
	switch target.(type) {
	case *integration.SecretVerifier:
		return p.slots[slotWebhookSecret]
	case *integration.SecretConfigured:
		return p.slots[slotSecretConfigured]
	case *integration.WebhookUnregistrar:
		return p.slots[slotUnregistrar]
	case *integration.CatalogReader, *integration.AccountReader:
		return p.slots[slotReader]
	case *integration.CommentReader:
		return p.slots[slotCommentReader]
	case *integration.UserSearcher:
		return p.slots[slotUsers]
	case *integration.FieldCatalog:
		return p.slots[slotFieldCatalog]
	case *integration.FieldMetadataReader:
		return p.slots[slotFieldMetadata]
	case *integration.FieldWriter:
		return p.slots[slotFieldWriter]
	case *integration.AssigneeWriter:
		return p.slots[slotAssign]
	case *integration.ImportReader:
		return p.slots[slotImport]
	case *integration.ImportPager:
		return p.slots[slotImportPage]
	case *integration.PullRequestReader:
		return p.slots[slotPullRequests]
	case *integration.CommitReader:
		return p.slots[slotCommits]
	case *integration.CommitReaderForRef:
		return p.slots[slotCommitsForRef]
	case *integration.AttachmentReader:
		return p.slots[slotAttachments]
	}
	// Slot interfaces: the proxy is only placed in slots the plugin fills.
	return true
}

type client struct {
	conn *grpc.ClientConn
	id   string
}

func (c *client) call(ctx context.Context, method string, p params, out any, opts ...grpc.CallOption) error {
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	var resp callResponse
	if err := c.conn.Invoke(ctx, "/"+serviceName+"/Call", &callRequest{Method: method, Params: raw}, &resp, opts...); err != nil {
		return fmt.Errorf("plugin %s: %s: %w", c.id, method, err)
	}
	if err := fromWire(resp.Error); err != nil {
		return err
	}
	if out == nil || len(resp.Result) == 0 {
		return nil
	}
	return json.Unmarshal(resp.Result, out)
}

// noCtx bounds the webhook methods, whose Go signatures carry no context.
func noCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 20*time.Second)
}

func cred(c integration.Credential) *integration.Credential { return &c }

func (p *proxy) Probe(ctx context.Context, cr integration.Credential) error {
	return p.c.call(ctx, methodProbe, params{Cred: cred(cr)}, nil)
}

func wireRequest(r *http.Request) *request {
	if r == nil {
		return nil
	}
	return &request{Method: r.Method, URL: r.URL.String(), Header: r.Header}
}

func (p *proxy) Verify(r *http.Request, body []byte) error {
	ctx, cancel := noCtx()
	defer cancel()
	return p.c.call(ctx, methodVerify, params{Request: wireRequest(r), Body: body}, nil)
}

func (p *proxy) Parse(body []byte) (integration.Event, error) {
	ctx, cancel := noCtx()
	defer cancel()
	var ev integration.Event
	err := p.c.call(ctx, methodParse, params{Body: body}, &ev)
	return ev, err
}

func (p *proxy) Normalize(ev integration.Event) (domain.WorkRef, domain.Snapshot, string, string, error) {
	ctx, cancel := noCtx()
	defer cancel()
	var n normalized
	err := p.c.call(ctx, methodNormalize, params{Event: &ev}, &n)
	return n.Work, n.Snap, n.Prompt, n.Skip, err
}

func (p *proxy) VerifyWithSecret(r *http.Request, body []byte, secret string) error {
	ctx, cancel := noCtx()
	defer cancel()
	return p.c.call(ctx, methodVerifySecret, params{Request: wireRequest(r), Body: body, Secret: secret}, nil)
}

func (p *proxy) HasWebhookSecret() bool {
	ctx, cancel := noCtx()
	defer cancel()
	var configured bool
	if err := p.c.call(ctx, methodSecretConfigured, params{}, &configured); err != nil {
		return false
	}
	return configured
}

func (p *proxy) RegisterWebhook(ctx context.Context, cr integration.Credential, instance, url, secret string) (string, error) {
	var id string
	err := p.c.call(ctx, methodRegister, params{Cred: cred(cr), Instance: instance, URL: url, Secret: secret}, &id)
	return id, err
}

func (p *proxy) UnregisterWebhook(ctx context.Context, cr integration.Credential, instance, url string) error {
	return p.c.call(ctx, methodUnregister, params{Cred: cred(cr), Instance: instance, URL: url}, nil)
}

func (p *proxy) Comment(ctx context.Context, ref domain.WorkRef, cr integration.Credential, markdown string) (string, error) {
	var link string
	err := p.c.call(ctx, methodComment, params{Cred: cred(cr), Work: &ref, Text: markdown}, &link)
	return link, err
}

func (p *proxy) Transition(ctx context.Context, ref domain.WorkRef, cr integration.Credential, to string) error {
	return p.c.call(ctx, methodTransition, params{Cred: cred(cr), Work: &ref, Text: to}, nil)
}

func (p *proxy) Attach(ctx context.Context, ref domain.WorkRef, cr integration.Credential, kind, url string) error {
	return p.c.call(ctx, methodAttach, params{Cred: cred(cr), Work: &ref, Kind: kind, URL: url}, nil)
}

func (p *proxy) Send(ctx context.Context, cr integration.Credential, msg integration.ChatMessage) (string, error) {
	var ref string
	err := p.c.call(ctx, methodSend, params{Cred: cred(cr), Msg: &msg}, &ref)
	return ref, err
}

func (p *proxy) Update(ctx context.Context, cr integration.Credential, ref string, msg integration.ChatMessage) error {
	return p.c.call(ctx, methodUpdate, params{Cred: cred(cr), Ref: ref, Msg: &msg}, nil)
}

func (p *proxy) RequestApproval(ctx context.Context, cr integration.Credential, card integration.ApprovalCard) (string, error) {
	var ref string
	err := p.c.call(ctx, methodApproval, params{Cred: cred(cr), Card: &card}, &ref)
	return ref, err
}

func (p *proxy) Search(ctx context.Context, cr integration.Credential, query string, limit int) ([]integration.DocHit, error) {
	var hits []integration.DocHit
	err := p.c.call(ctx, methodSearch, params{Cred: cred(cr), Text: query, Limit: limit}, &hits)
	return hits, err
}

func (p *proxy) Fetch(ctx context.Context, cr integration.Credential, url string) (integration.Document, error) {
	var doc integration.Document
	err := p.c.call(ctx, methodFetch, params{Cred: cred(cr), URL: url}, &doc)
	return doc, err
}

func (p *proxy) ListAssigned(ctx context.Context, cr integration.Credential, opts integration.ListOptions) ([]integration.WorkItem, error) {
	var items []integration.WorkItem
	err := p.c.call(ctx, methodListAssigned, params{Cred: cred(cr), Opts: &opts}, &items)
	return items, err
}

func (p *proxy) ListWorkspaces(ctx context.Context, cr integration.Credential) ([]integration.CatalogItem, error) {
	var items []integration.CatalogItem
	err := p.c.call(ctx, methodWorkspaces, params{Cred: cred(cr)}, &items)
	return items, err
}

func (p *proxy) ListProjects(ctx context.Context, cr integration.Credential, workspace string) ([]integration.CatalogItem, error) {
	var items []integration.CatalogItem
	err := p.c.call(ctx, methodProjects, params{Cred: cred(cr), Instance: workspace}, &items)
	return items, err
}

func (p *proxy) CurrentAccount(ctx context.Context, cr integration.Credential) (integration.Account, error) {
	var account integration.Account
	err := p.c.call(ctx, methodAccount, params{Cred: cred(cr)}, &account)
	return account, err
}

func (p *proxy) ListComments(ctx context.Context, cr integration.Credential, ref domain.WorkRef) ([]integration.Comment, error) {
	var comments []integration.Comment
	err := p.c.call(ctx, methodComments, params{Cred: cred(cr), Work: &ref}, &comments)
	return comments, err
}

func (p *proxy) ListStates(ctx context.Context, cr integration.Credential, instance string) ([]integration.State, error) {
	var out []integration.State
	err := p.c.call(ctx, methodStates, params{Cred: cred(cr), Instance: instance}, &out)
	return out, err
}

func (p *proxy) CanListen(cr integration.Credential) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var ok bool
	return p.c.call(ctx, methodCanListen, params{Cred: cred(cr)}, &ok) == nil && ok
}

// Listen holds the plugin's long connection open; each press it reports is
// handled here and the reply sent back.
func (p *proxy) Listen(ctx context.Context, cr integration.Credential, handle func(context.Context, integration.ChatAction) string) error {
	stream, err := p.c.conn.NewStream(ctx, &grpc.StreamDesc{StreamName: "Listen", ServerStreams: true, ClientStreams: true}, "/"+serviceName+"/Listen")
	if err != nil {
		return fmt.Errorf("plugin %s: listen: %w", p.c.id, err)
	}
	if err := stream.SendMsg(&listenUp{Cred: &cr}); err != nil {
		return fmt.Errorf("plugin %s: listen: %w", p.c.id, err)
	}
	var sendMu sync.Mutex
	for {
		var down listenDown
		if err := stream.RecvMsg(&down); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("plugin %s: listen: %w", p.c.id, err)
		}
		go func(down listenDown) {
			text := handle(ctx, down.Action)
			sendMu.Lock()
			defer sendMu.Unlock()
			_ = stream.SendMsg(&listenUp{Reply: &listenReply{ID: down.ID, Text: text}})
		}(down)
	}
}

func (p *proxy) SearchUsers(ctx context.Context, cr integration.Credential, query string, limit int) ([]integration.User, error) {
	var users []integration.User
	err := p.c.call(ctx, methodUsers, params{Cred: cred(cr), Text: query, Limit: limit}, &users)
	return users, err
}

func (p *proxy) ListFieldOptions(ctx context.Context, cr integration.Credential, instance, project string) (map[string][]string, error) {
	var out map[string][]string
	err := p.c.call(ctx, methodFieldOptions, params{Cred: cred(cr), Instance: instance, Project: project}, &out)
	return out, err
}

func (p *proxy) ListFieldMetadata(ctx context.Context, cr integration.Credential, instance, issue string) ([]integration.FieldMetadata, error) {
	var out []integration.FieldMetadata
	err := p.c.call(ctx, methodFieldMeta, params{Cred: cred(cr), Instance: instance, Ref: issue}, &out)
	return out, err
}

func (p *proxy) UpdateFields(ctx context.Context, ref domain.WorkRef, cr integration.Credential, update integration.FieldUpdate) error {
	payload := any(update)
	if p.protocol > 0 && p.protocol < 2 {
		legacy, err := legacyFieldUpdate(update)
		if err != nil {
			return err
		}
		payload = legacy
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return p.c.call(ctx, methodFieldUpdate, params{Cred: cred(cr), Work: &ref, Update: raw}, nil)
}

// legacyFieldUpdate translates the protocol-2 values map to the field update
// payload protocol-1 plugins expect. Protocol 1 sends a custom field as one
// string, so a cleared one goes as ""; it reads an empty priority, component
// or version list as "unchanged", so clearing those is refused rather than
// reported as done.
func legacyFieldUpdate(update integration.FieldUpdate) (map[string]any, error) {
	for _, key := range []string{"priority", "components", "fixVersions"} {
		if values, ok := update.Values[key]; ok && len(values) == 0 {
			return nil, fmt.Errorf("clear %s: the plugin speaks protocol 1, which cannot clear it", key)
		}
	}
	first := func(key string) string {
		if values := update.Values[key]; len(values) > 0 {
			return values[0]
		}
		return ""
	}
	custom := map[string]string{}
	for key, values := range update.Values {
		switch key {
		case "priority", "components", "fixVersions":
			continue
		}
		custom[key] = ""
		if len(values) > 0 {
			custom[key] = values[0]
		}
	}
	return map[string]any{
		"priority":     first("priority"),
		"components":   update.Values["components"],
		"fixVersions":  update.Values["fixVersions"],
		"customFields": custom,
	}, nil
}

func (p *proxy) Assign(ctx context.Context, ref domain.WorkRef, cr integration.Credential, assignee string) error {
	return p.c.call(ctx, methodAssign, params{Cred: cred(cr), Work: &ref, Text: assignee}, nil)
}

func (p *proxy) SearchIssues(ctx context.Context, cr integration.Credential, instance, query string, limit int) ([]integration.WorkItem, error) {
	var items []integration.WorkItem
	err := p.c.call(ctx, methodImport, params{Cred: cred(cr), Instance: instance, Text: query, Limit: limit}, &items)
	return items, err
}

func (p *proxy) SearchIssuesPage(ctx context.Context, cr integration.Credential, instance, query string, startAt, limit int) ([]integration.WorkItem, error) {
	var items []integration.WorkItem
	err := p.c.call(ctx, methodImportPage, params{Cred: cred(cr), Instance: instance, Text: query, StartAt: startAt, Limit: limit}, &items)
	return items, err
}

func (p *proxy) ListPullRequests(ctx context.Context, cr integration.Credential, repo string) ([]integration.PullRequest, error) {
	var prs []integration.PullRequest
	err := p.c.call(ctx, methodPullRequests, params{Cred: cred(cr), Instance: repo}, &prs)
	return prs, err
}

func (p *proxy) ListCommits(ctx context.Context, cr integration.Credential, repo string, limit int) ([]integration.Commit, error) {
	var commits []integration.Commit
	err := p.c.call(ctx, methodCommits, params{Cred: cred(cr), Instance: repo, Limit: limit}, &commits)
	return commits, err
}

func (p *proxy) ListCommitsForRef(ctx context.Context, cr integration.Credential, repo, ref string, limit int) ([]integration.Commit, error) {
	var commits []integration.Commit
	err := p.c.call(ctx, methodCommitsRef, params{Cred: cred(cr), Instance: repo, Ref: ref, Limit: limit}, &commits)
	return commits, err
}

// OpenAttachment streams the attachment from the plugin; closing the body
// ends the stream.
func (p *proxy) OpenAttachment(ctx context.Context, cr integration.Credential, file integration.Attachment) (io.ReadCloser, string, error) {
	ctx, cancel := context.WithCancel(ctx)
	stream, err := p.c.conn.NewStream(ctx, &grpc.StreamDesc{StreamName: "Attachment", ServerStreams: true}, "/"+serviceName+"/Attachment")
	if err != nil {
		cancel()
		return nil, "", fmt.Errorf("plugin %s: attachment: %w", p.c.id, err)
	}
	if err := stream.SendMsg(&params{Cred: cred(cr), File: &file}); err != nil {
		cancel()
		return nil, "", fmt.Errorf("plugin %s: attachment: %w", p.c.id, err)
	}
	if err := stream.CloseSend(); err != nil {
		cancel()
		return nil, "", fmt.Errorf("plugin %s: attachment: %w", p.c.id, err)
	}
	var head attachmentChunk
	if err := stream.RecvMsg(&head); err != nil {
		cancel()
		return nil, "", fmt.Errorf("plugin %s: attachment: %w", p.c.id, err)
	}
	if err := fromWire(head.Error); err != nil {
		cancel()
		return nil, "", err
	}
	return &attachmentBody{stream: stream, cancel: cancel, buf: head.Data}, head.Mime, nil
}

type attachmentBody struct {
	stream grpc.ClientStream
	cancel context.CancelFunc
	buf    []byte
	err    error
}

func (b *attachmentBody) Read(out []byte) (int, error) {
	for len(b.buf) == 0 {
		if b.err != nil {
			return 0, b.err
		}
		var chunk attachmentChunk
		if err := b.stream.RecvMsg(&chunk); err != nil {
			b.err = err
			continue
		}
		b.buf = chunk.Data
	}
	n := copy(out, b.buf)
	b.buf = b.buf[n:]
	return n, nil
}

func (b *attachmentBody) Close() error {
	b.cancel()
	return nil
}
