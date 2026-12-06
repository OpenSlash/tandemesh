package remote

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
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
	if init.Protocol != Protocol {
		return nil, fmt.Errorf("plugin %q speaks protocol %d; this plane speaks %d", init.Manifest.ID, init.Protocol, Protocol)
	}
	c.id = init.Manifest.ID
	has := func(slot string) bool { return slices.Contains(init.Slots, slot) }
	it := &integration.Integration{Manifest: init.Manifest}
	if has(slotProbe) {
		it.Probe = probe{c}
	}
	if has(slotWebhook) {
		if has(slotWebhookSecret) {
			it.Webhook = webhookSecret{webhook{c}}
		} else {
			it.Webhook = webhook{c}
		}
	}
	if has(slotRegistrar) {
		if has(slotUnregistrar) {
			it.Registrar = unregistrar{registrar{c}}
		} else {
			it.Registrar = registrar{c}
		}
	}
	if has(slotWork) {
		it.Work = work{c}
	}
	if has(slotChat) {
		it.Chat = chat{c}
	}
	if has(slotApprover) {
		it.Approver = approver{c}
	}
	if has(slotListener) {
		it.Listener = listener{c}
	}
	if has(slotDocs) {
		it.Docs = docs{c}
	}
	if has(slotReader) {
		if has(slotCommentReader) {
			it.Reader = commentReader{reader{c}}
		} else {
			it.Reader = reader{c}
		}
	}
	if has(slotStates) {
		it.States = states{c}
	}
	if err := it.Validate(); err != nil {
		return nil, fmt.Errorf("plugin %q: %w", init.Manifest.ID, err)
	}
	return it, nil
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

type probe struct{ c *client }

func (p probe) Probe(ctx context.Context, cr integration.Credential) error {
	return p.c.call(ctx, methodProbe, params{Cred: cred(cr)}, nil)
}

type webhook struct{ c *client }

func wireRequest(r *http.Request) *request {
	if r == nil {
		return nil
	}
	return &request{Method: r.Method, URL: r.URL.String(), Header: r.Header}
}

func (w webhook) Verify(r *http.Request, body []byte) error {
	ctx, cancel := noCtx()
	defer cancel()
	return w.c.call(ctx, methodVerify, params{Request: wireRequest(r), Body: body}, nil)
}

func (w webhook) Parse(body []byte) (integration.Event, error) {
	ctx, cancel := noCtx()
	defer cancel()
	var ev integration.Event
	err := w.c.call(ctx, methodParse, params{Body: body}, &ev)
	return ev, err
}

func (w webhook) Normalize(ev integration.Event) (domain.WorkRef, domain.Snapshot, string, string, error) {
	ctx, cancel := noCtx()
	defer cancel()
	var n normalized
	err := w.c.call(ctx, methodNormalize, params{Event: &ev}, &n)
	return n.Work, n.Snap, n.Prompt, n.Skip, err
}

type webhookSecret struct{ webhook }

func (w webhookSecret) VerifyWithSecret(r *http.Request, body []byte, secret string) error {
	ctx, cancel := noCtx()
	defer cancel()
	return w.c.call(ctx, methodVerifySecret, params{Request: wireRequest(r), Body: body, Secret: secret}, nil)
}

type registrar struct{ c *client }

func (r registrar) RegisterWebhook(ctx context.Context, cr integration.Credential, instance, url, secret string) (string, error) {
	var id string
	err := r.c.call(ctx, methodRegister, params{Cred: cred(cr), Instance: instance, URL: url, Secret: secret}, &id)
	return id, err
}

type unregistrar struct{ registrar }

func (r unregistrar) UnregisterWebhook(ctx context.Context, cr integration.Credential, instance, url string) error {
	return r.c.call(ctx, methodUnregister, params{Cred: cred(cr), Instance: instance, URL: url}, nil)
}

type work struct{ c *client }

func (w work) Comment(ctx context.Context, ref domain.WorkRef, cr integration.Credential, markdown string) (string, error) {
	var link string
	err := w.c.call(ctx, methodComment, params{Cred: cred(cr), Work: &ref, Text: markdown}, &link)
	return link, err
}

func (w work) Transition(ctx context.Context, ref domain.WorkRef, cr integration.Credential, to string) error {
	return w.c.call(ctx, methodTransition, params{Cred: cred(cr), Work: &ref, Text: to}, nil)
}

func (w work) Attach(ctx context.Context, ref domain.WorkRef, cr integration.Credential, kind, url string) error {
	return w.c.call(ctx, methodAttach, params{Cred: cred(cr), Work: &ref, Kind: kind, URL: url}, nil)
}

type chat struct{ c *client }

func (ch chat) Send(ctx context.Context, cr integration.Credential, msg integration.ChatMessage) (string, error) {
	var ref string
	err := ch.c.call(ctx, methodSend, params{Cred: cred(cr), Msg: &msg}, &ref)
	return ref, err
}

func (ch chat) Update(ctx context.Context, cr integration.Credential, ref string, msg integration.ChatMessage) error {
	return ch.c.call(ctx, methodUpdate, params{Cred: cred(cr), Ref: ref, Msg: &msg}, nil)
}

type approver struct{ c *client }

func (a approver) RequestApproval(ctx context.Context, cr integration.Credential, card integration.ApprovalCard) (string, error) {
	var ref string
	err := a.c.call(ctx, methodApproval, params{Cred: cred(cr), Card: &card}, &ref)
	return ref, err
}

type docs struct{ c *client }

func (d docs) Search(ctx context.Context, cr integration.Credential, query string, limit int) ([]integration.DocHit, error) {
	var hits []integration.DocHit
	err := d.c.call(ctx, methodSearch, params{Cred: cred(cr), Text: query, Limit: limit}, &hits)
	return hits, err
}

func (d docs) Fetch(ctx context.Context, cr integration.Credential, url string) (integration.Document, error) {
	var doc integration.Document
	err := d.c.call(ctx, methodFetch, params{Cred: cred(cr), URL: url}, &doc)
	return doc, err
}

// reader also serves the catalog and account lookups, which the task
// profile requires.
type reader struct{ c *client }

func (r reader) ListAssigned(ctx context.Context, cr integration.Credential, opts integration.ListOptions) ([]integration.WorkItem, error) {
	var items []integration.WorkItem
	err := r.c.call(ctx, methodListAssigned, params{Cred: cred(cr), Opts: &opts}, &items)
	return items, err
}

func (r reader) ListWorkspaces(ctx context.Context, cr integration.Credential) ([]integration.CatalogItem, error) {
	var items []integration.CatalogItem
	err := r.c.call(ctx, methodWorkspaces, params{Cred: cred(cr)}, &items)
	return items, err
}

func (r reader) ListProjects(ctx context.Context, cr integration.Credential, workspace string) ([]integration.CatalogItem, error) {
	var items []integration.CatalogItem
	err := r.c.call(ctx, methodProjects, params{Cred: cred(cr), Instance: workspace}, &items)
	return items, err
}

func (r reader) CurrentAccount(ctx context.Context, cr integration.Credential) (integration.Account, error) {
	var account integration.Account
	err := r.c.call(ctx, methodAccount, params{Cred: cred(cr)}, &account)
	return account, err
}

type commentReader struct{ reader }

func (r commentReader) ListComments(ctx context.Context, cr integration.Credential, ref domain.WorkRef) ([]integration.Comment, error) {
	var comments []integration.Comment
	err := r.c.call(ctx, methodComments, params{Cred: cred(cr), Work: &ref}, &comments)
	return comments, err
}

type states struct{ c *client }

func (s states) ListStates(ctx context.Context, cr integration.Credential, instance string) ([]integration.State, error) {
	var out []integration.State
	err := s.c.call(ctx, methodStates, params{Cred: cred(cr), Instance: instance}, &out)
	return out, err
}

type listener struct{ c *client }

func (l listener) CanListen(cr integration.Credential) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var ok bool
	return l.c.call(ctx, methodCanListen, params{Cred: cred(cr)}, &ok) == nil && ok
}

// Listen holds the plugin's long connection open; each press it reports is
// handled here and the reply sent back.
func (l listener) Listen(ctx context.Context, cr integration.Credential, handle func(context.Context, integration.ChatAction) string) error {
	stream, err := l.c.conn.NewStream(ctx, &grpc.StreamDesc{StreamName: "Listen", ServerStreams: true, ClientStreams: true}, "/"+serviceName+"/Listen")
	if err != nil {
		return fmt.Errorf("plugin %s: listen: %w", l.c.id, err)
	}
	if err := stream.SendMsg(&listenUp{Cred: &cr}); err != nil {
		return fmt.Errorf("plugin %s: listen: %w", l.c.id, err)
	}
	var sendMu sync.Mutex
	for {
		var down listenDown
		if err := stream.RecvMsg(&down); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("plugin %s: listen: %w", l.c.id, err)
		}
		go func(down listenDown) {
			text := handle(ctx, down.Action)
			sendMu.Lock()
			defer sendMu.Unlock()
			_ = stream.SendMsg(&listenUp{Reply: &listenReply{ID: down.ID, Text: text}})
		}(down)
	}
}
