package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"google.golang.org/grpc"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// Serve runs it as a plugin: it listens where the plane says, and returns
// when the plane closes stdin or stops the process.
func Serve(it *integration.Integration) error {
	addr, ok := strings.CutPrefix(os.Getenv(AddrEnv), "unix:")
	if !ok || addr == "" {
		return fmt.Errorf("%s is not set; plugins are started by the Tandemesh plane", AddrEnv)
	}
	_ = os.Remove(addr) // a socket left by a previous run
	lis, err := net.Listen("unix", addr)
	if err != nil {
		return err
	}
	srv, err := NewServer(it)
	if err != nil {
		return err
	}
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		close(done)
	}()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() {
		select {
		case <-done:
		case <-sig:
		}
		srv.GracefulStop()
	}()
	return srv.Serve(lis)
}

// NewServer returns a gRPC server exposing it, for Serve and for tests.
// it must pass Validate.
func NewServer(it *integration.Integration) (*grpc.Server, error) {
	if err := it.Validate(); err != nil {
		return nil, err
	}
	s := &server{it: it}
	s.methods = s.table()
	srv := grpc.NewServer(grpc.ForceServerCodec(codec{}))
	srv.RegisterService(&grpc.ServiceDesc{
		ServiceName: serviceName,
		HandlerType: (*any)(nil),
		Methods: []grpc.MethodDesc{{
			MethodName: "Call",
			Handler: func(_ any, ctx context.Context, dec func(any) error, _ grpc.UnaryServerInterceptor) (any, error) {
				var req callRequest
				if err := dec(&req); err != nil {
					return nil, err
				}
				return s.call(ctx, req), nil
			},
		}},
		Streams: []grpc.StreamDesc{{
			StreamName:    "Listen",
			ServerStreams: true,
			ClientStreams: true,
			Handler:       func(_ any, stream grpc.ServerStream) error { return s.listen(stream) },
		}, {
			StreamName:    "Attachment",
			ServerStreams: true,
			Handler:       func(_ any, stream grpc.ServerStream) error { return s.attachment(stream) },
		}},
	}, s)
	return srv, nil
}

type handler func(ctx context.Context, p params) (any, error)

type server struct {
	it          *integration.Integration
	methods     map[string]handler
	attachments integration.AttachmentReader
}

func (s *server) call(ctx context.Context, req callRequest) *callResponse {
	h, ok := s.methods[req.Method]
	if !ok {
		return &callResponse{Error: toWire(fmt.Errorf("%w: %s", integration.ErrUnsupported, req.Method))}
	}
	var p params
	if len(req.Params) > 0 {
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return &callResponse{Error: toWire(fmt.Errorf("decode %s: %w", req.Method, err))}
		}
	}
	if p.Cred == nil {
		p.Cred = &integration.Credential{}
	}
	out, err := h(ctx, p)
	if err != nil {
		return &callResponse{Error: toWire(err)}
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return &callResponse{Error: toWire(err)}
	}
	return &callResponse{Result: raw}
}

// find returns the first slot value that serves the optional interface T,
// since an adapter usually fills several slots and the core may look for T
// on any of them.
func find[T any](it *integration.Integration) (T, bool) {
	for _, v := range []any{it.Webhook, it.Registrar, it.Work, it.Chat, it.Approver, it.Listener, it.Docs, it.Probe, it.Reader, it.States} {
		if v == nil {
			continue
		}
		if t, ok := integration.As[T](v); ok {
			return t, true
		}
	}
	var zero T
	return zero, false
}

// table builds the method handlers and the slots they serve.
func (s *server) table() map[string]handler {
	it := s.it
	m := map[string]handler{}
	var slots []string
	serve := func(slot string, methods map[string]handler) {
		slots = append(slots, slot)
		for name, h := range methods {
			m[name] = h
		}
	}
	if p := it.Probe; p != nil {
		serve(slotProbe, map[string]handler{
			methodProbe: func(ctx context.Context, q params) (any, error) { return nil, p.Probe(ctx, *q.Cred) },
		})
	}
	if wh := it.Webhook; wh != nil {
		serve(slotWebhook, map[string]handler{
			methodVerify: func(_ context.Context, q params) (any, error) { return nil, wh.Verify(httpRequest(q), q.Body) },
			methodParse:  func(_ context.Context, q params) (any, error) { return wh.Parse(q.Body) },
			methodNormalize: func(_ context.Context, q params) (any, error) {
				if q.Event == nil {
					return nil, errors.New("normalize: no event")
				}
				work, snap, prompt, skip, err := wh.Normalize(*q.Event)
				return normalized{Work: work, Snap: snap, Prompt: prompt, Skip: skip}, err
			},
		})
	}
	if v, ok := find[integration.SecretVerifier](it); ok {
		serve(slotWebhookSecret, map[string]handler{
			methodVerifySecret: func(_ context.Context, q params) (any, error) {
				return nil, v.VerifyWithSecret(httpRequest(q), q.Body, q.Secret)
			},
		})
	}
	if c, ok := find[integration.SecretConfigured](it); ok {
		serve(slotSecretConfigured, map[string]handler{
			methodSecretConfigured: func(context.Context, params) (any, error) {
				return c.HasWebhookSecret(), nil
			},
		})
	}
	if r := it.Registrar; r != nil {
		serve(slotRegistrar, map[string]handler{
			methodRegister: func(ctx context.Context, q params) (any, error) {
				return r.RegisterWebhook(ctx, *q.Cred, q.Instance, q.URL, q.Secret)
			},
		})
	}
	if u, ok := find[integration.WebhookUnregistrar](it); ok {
		serve(slotUnregistrar, map[string]handler{
			methodUnregister: func(ctx context.Context, q params) (any, error) {
				return nil, u.UnregisterWebhook(ctx, *q.Cred, q.Instance, q.URL)
			},
		})
	}
	if w := it.Work; w != nil {
		serve(slotWork, map[string]handler{
			methodComment: func(ctx context.Context, q params) (any, error) { return w.Comment(ctx, workOf(q), *q.Cred, q.Text) },
			methodTransition: func(ctx context.Context, q params) (any, error) {
				return nil, w.Transition(ctx, workOf(q), *q.Cred, q.Text)
			},
			methodAttach: func(ctx context.Context, q params) (any, error) {
				return nil, w.Attach(ctx, workOf(q), *q.Cred, q.Kind, q.URL)
			},
		})
	}
	if c := it.Chat; c != nil {
		serve(slotChat, map[string]handler{
			methodSend: func(ctx context.Context, q params) (any, error) { return c.Send(ctx, *q.Cred, messageOf(q)) },
			methodUpdate: func(ctx context.Context, q params) (any, error) {
				return nil, c.Update(ctx, *q.Cred, q.Ref, messageOf(q))
			},
		})
	}
	if a := it.Approver; a != nil {
		serve(slotApprover, map[string]handler{
			methodApproval: func(ctx context.Context, q params) (any, error) {
				if q.Card == nil {
					return nil, errors.New("requestApproval: no card")
				}
				return a.RequestApproval(ctx, *q.Cred, *q.Card)
			},
		})
	}
	if l := it.Listener; l != nil {
		serve(slotListener, map[string]handler{
			methodCanListen: func(_ context.Context, q params) (any, error) { return l.CanListen(*q.Cred), nil },
		})
	}
	if d := it.Docs; d != nil {
		serve(slotDocs, map[string]handler{
			methodSearch: func(ctx context.Context, q params) (any, error) { return d.Search(ctx, *q.Cred, q.Text, q.Limit) },
			methodFetch:  func(ctx context.Context, q params) (any, error) { return d.Fetch(ctx, *q.Cred, q.URL) },
		})
	}
	if r := it.Reader; r != nil {
		methods := map[string]handler{
			methodListAssigned: func(ctx context.Context, q params) (any, error) {
				var opts integration.ListOptions
				if q.Opts != nil {
					opts = *q.Opts
				}
				return r.ListAssigned(ctx, *q.Cred, opts)
			},
		}
		if c, ok := find[integration.CatalogReader](it); ok {
			methods[methodWorkspaces] = func(ctx context.Context, q params) (any, error) { return c.ListWorkspaces(ctx, *q.Cred) }
			methods[methodProjects] = func(ctx context.Context, q params) (any, error) { return c.ListProjects(ctx, *q.Cred, q.Instance) }
		}
		if a, ok := find[integration.AccountReader](it); ok {
			methods[methodAccount] = func(ctx context.Context, q params) (any, error) { return a.CurrentAccount(ctx, *q.Cred) }
		}
		serve(slotReader, methods)
	}
	if c, ok := find[integration.CommentReader](it); ok {
		serve(slotCommentReader, map[string]handler{
			methodComments: func(ctx context.Context, q params) (any, error) { return c.ListComments(ctx, *q.Cred, workOf(q)) },
		})
	}
	if st := it.States; st != nil {
		serve(slotStates, map[string]handler{
			methodStates: func(ctx context.Context, q params) (any, error) { return st.ListStates(ctx, *q.Cred, q.Instance) },
		})
	}
	if u, ok := find[integration.UserSearcher](it); ok {
		serve(slotUsers, map[string]handler{
			methodUsers: func(ctx context.Context, q params) (any, error) { return u.SearchUsers(ctx, *q.Cred, q.Text, q.Limit) },
		})
	}
	if f, ok := find[integration.FieldCatalog](it); ok {
		serve(slotFieldCatalog, map[string]handler{
			methodFieldOptions: func(ctx context.Context, q params) (any, error) {
				return f.ListFieldOptions(ctx, *q.Cred, q.Instance, q.Project)
			},
		})
	}
	if f, ok := find[integration.FieldMetadataReader](it); ok {
		serve(slotFieldMetadata, map[string]handler{
			methodFieldMeta: func(ctx context.Context, q params) (any, error) {
				return f.ListFieldMetadata(ctx, *q.Cred, q.Instance, q.Ref)
			},
		})
	}
	if f, ok := find[integration.FieldWriter](it); ok {
		serve(slotFieldWriter, map[string]handler{
			methodFieldUpdate: func(ctx context.Context, q params) (any, error) {
				if len(q.Update) == 0 {
					return nil, errors.New("fields.update: no update")
				}
				var update integration.FieldUpdate
				if err := json.Unmarshal(q.Update, &update); err != nil {
					return nil, fmt.Errorf("fields.update: %w", err)
				}
				return nil, f.UpdateFields(ctx, workOf(q), *q.Cred, update)
			},
		})
	}
	if a, ok := find[integration.AssigneeWriter](it); ok {
		serve(slotAssign, map[string]handler{
			methodAssign: func(ctx context.Context, q params) (any, error) {
				return nil, a.Assign(ctx, workOf(q), *q.Cred, q.Text)
			},
		})
	}
	if r, ok := find[integration.ImportReader](it); ok {
		serve(slotImport, map[string]handler{
			methodImport: func(ctx context.Context, q params) (any, error) {
				return r.SearchIssues(ctx, *q.Cred, q.Instance, q.Text, q.Limit)
			},
		})
	}
	if r, ok := find[integration.ImportPager](it); ok {
		serve(slotImportPage, map[string]handler{
			methodImportPage: func(ctx context.Context, q params) (any, error) {
				return r.SearchIssuesPage(ctx, *q.Cred, q.Instance, q.Text, q.StartAt, q.Limit)
			},
		})
	}
	if r, ok := find[integration.PullRequestReader](it); ok {
		serve(slotPullRequests, map[string]handler{
			methodPullRequests: func(ctx context.Context, q params) (any, error) { return r.ListPullRequests(ctx, *q.Cred, q.Instance) },
		})
	}
	if r, ok := find[integration.CommitReader](it); ok {
		serve(slotCommits, map[string]handler{
			methodCommits: func(ctx context.Context, q params) (any, error) {
				return r.ListCommits(ctx, *q.Cred, q.Instance, q.Limit)
			},
		})
	}
	if r, ok := find[integration.CommitReaderForRef](it); ok {
		serve(slotCommitsForRef, map[string]handler{
			methodCommitsRef: func(ctx context.Context, q params) (any, error) {
				return r.ListCommitsForRef(ctx, *q.Cred, q.Instance, q.Ref, q.Limit)
			},
		})
	}
	if r, ok := find[integration.AttachmentReader](it); ok {
		s.attachments = r
		slots = append(slots, slotAttachments)
	}
	m[methodInitialize] = func(context.Context, params) (any, error) {
		return initResult{Protocol: Protocol, Manifest: it.Manifest, Slots: slots}, nil
	}
	return m
}

func workOf(p params) (w integration.WorkRef) {
	if p.Work != nil {
		w = *p.Work
	}
	return w
}

func messageOf(p params) (m integration.ChatMessage) {
	if p.Msg != nil {
		m = *p.Msg
	}
	return m
}

func httpRequest(p params) *http.Request {
	in := p.Request
	if in == nil {
		in = &request{Method: http.MethodPost, URL: "/"}
	}
	r, err := http.NewRequest(in.Method, in.URL, bytes.NewReader(p.Body))
	if err != nil {
		r, _ = http.NewRequest(http.MethodPost, "/", bytes.NewReader(p.Body))
	}
	if in.Header != nil {
		r.Header = in.Header
	}
	return r
}

// listen runs the plugin's Listener for one credential. Each press goes to
// the plane, and the handler waits for the plane's reply.
func (s *server) listen(stream grpc.ServerStream) error {
	if s.it.Listener == nil {
		return integration.ErrUnsupported
	}
	var first listenUp
	if err := stream.RecvMsg(&first); err != nil {
		return err
	}
	if first.Cred == nil {
		return errors.New("listen: no credential")
	}
	ctx := stream.Context()
	var (
		mu      sync.Mutex
		next    int64
		waiting = map[int64]chan string{}
		sendMu  sync.Mutex
	)
	go func() {
		for {
			var up listenUp
			if err := stream.RecvMsg(&up); err != nil {
				return
			}
			if up.Reply == nil {
				continue
			}
			mu.Lock()
			ch := waiting[up.Reply.ID]
			delete(waiting, up.Reply.ID)
			mu.Unlock()
			if ch != nil {
				ch <- up.Reply.Text
			}
		}
	}()
	handle := func(ctx context.Context, a integration.ChatAction) string {
		ch := make(chan string, 1)
		mu.Lock()
		next++
		id := next
		waiting[id] = ch
		mu.Unlock()
		sendMu.Lock()
		err := stream.SendMsg(&listenDown{ID: id, Action: a})
		sendMu.Unlock()
		if err != nil {
			return ""
		}
		select {
		case text := <-ch:
			return text
		case <-ctx.Done():
			return ""
		case <-time.After(30 * time.Second):
			return ""
		}
	}
	return s.it.Listener.Listen(ctx, *first.Cred, handle)
}

// attachmentChunkSize keeps each message well under gRPC's 4 MiB default.
const attachmentChunkSize = 256 << 10

// attachment streams one platform attachment: the content type first, then
// the data in chunks.
func (s *server) attachment(stream grpc.ServerStream) error {
	var p params
	if err := stream.RecvMsg(&p); err != nil {
		return err
	}
	if s.attachments == nil {
		return stream.SendMsg(&attachmentChunk{Error: toWire(integration.ErrUnsupported)})
	}
	if p.Cred == nil {
		p.Cred = &integration.Credential{}
	}
	var file integration.Attachment
	if p.File != nil {
		file = *p.File
	}
	body, mime, err := s.attachments.OpenAttachment(stream.Context(), *p.Cred, file)
	if err != nil {
		return stream.SendMsg(&attachmentChunk{Error: toWire(err)})
	}
	defer body.Close()
	if err := stream.SendMsg(&attachmentChunk{Mime: mime}); err != nil {
		return err
	}
	buf := make([]byte, attachmentChunkSize)
	for {
		n, err := body.Read(buf)
		if n > 0 {
			if err := stream.SendMsg(&attachmentChunk{Data: buf[:n]}); err != nil {
				return err
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}
