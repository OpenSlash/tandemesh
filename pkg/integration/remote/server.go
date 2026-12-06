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
		}},
	}, s)
	return srv, nil
}

type handler func(ctx context.Context, p params) (any, error)

type server struct {
	it      *integration.Integration
	methods map[string]handler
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

// slots lists what it fills, so the plane exposes only those.
func (s *server) slots() []string {
	it := s.it
	var out []string
	add := func(ok bool, slot string) {
		if ok {
			out = append(out, slot)
		}
	}
	add(it.Webhook != nil, slotWebhook)
	_, secret := it.Webhook.(integration.SecretVerifier)
	add(secret, slotWebhookSecret)
	add(it.Registrar != nil, slotRegistrar)
	_, unregister := it.Registrar.(integration.WebhookUnregistrar)
	add(unregister, slotUnregistrar)
	add(it.Work != nil, slotWork)
	add(it.Chat != nil, slotChat)
	add(it.Approver != nil, slotApprover)
	add(it.Listener != nil, slotListener)
	add(it.Docs != nil, slotDocs)
	add(it.Probe != nil, slotProbe)
	add(it.Reader != nil, slotReader)
	_, comments := it.Reader.(integration.CommentReader)
	add(comments, slotCommentReader)
	add(it.States != nil, slotStates)
	return out
}

func (s *server) table() map[string]handler {
	it := s.it
	m := map[string]handler{
		methodInitialize: func(context.Context, params) (any, error) {
			return initResult{Protocol: Protocol, Manifest: it.Manifest, Slots: s.slots()}, nil
		},
	}
	if it.Probe != nil {
		m[methodProbe] = func(ctx context.Context, p params) (any, error) { return nil, it.Probe.Probe(ctx, *p.Cred) }
	}
	if wh := it.Webhook; wh != nil {
		m[methodVerify] = func(_ context.Context, p params) (any, error) { return nil, wh.Verify(httpRequest(p), p.Body) }
		if v, ok := wh.(integration.SecretVerifier); ok {
			m[methodVerifySecret] = func(_ context.Context, p params) (any, error) {
				return nil, v.VerifyWithSecret(httpRequest(p), p.Body, p.Secret)
			}
		}
		m[methodParse] = func(_ context.Context, p params) (any, error) { return wh.Parse(p.Body) }
		m[methodNormalize] = func(_ context.Context, p params) (any, error) {
			if p.Event == nil {
				return nil, errors.New("normalize: no event")
			}
			work, snap, prompt, skip, err := wh.Normalize(*p.Event)
			return normalized{Work: work, Snap: snap, Prompt: prompt, Skip: skip}, err
		}
	}
	if r := it.Registrar; r != nil {
		m[methodRegister] = func(ctx context.Context, p params) (any, error) {
			return r.RegisterWebhook(ctx, *p.Cred, p.Instance, p.URL, p.Secret)
		}
		if u, ok := r.(integration.WebhookUnregistrar); ok {
			m[methodUnregister] = func(ctx context.Context, p params) (any, error) {
				return nil, u.UnregisterWebhook(ctx, *p.Cred, p.Instance, p.URL)
			}
		}
	}
	if w := it.Work; w != nil {
		m[methodComment] = func(ctx context.Context, p params) (any, error) { return w.Comment(ctx, workOf(p), *p.Cred, p.Text) }
		m[methodTransition] = func(ctx context.Context, p params) (any, error) {
			return nil, w.Transition(ctx, workOf(p), *p.Cred, p.Text)
		}
		m[methodAttach] = func(ctx context.Context, p params) (any, error) {
			return nil, w.Attach(ctx, workOf(p), *p.Cred, p.Kind, p.URL)
		}
	}
	if c := it.Chat; c != nil {
		m[methodSend] = func(ctx context.Context, p params) (any, error) { return c.Send(ctx, *p.Cred, messageOf(p)) }
		m[methodUpdate] = func(ctx context.Context, p params) (any, error) {
			return nil, c.Update(ctx, *p.Cred, p.Ref, messageOf(p))
		}
	}
	if a := it.Approver; a != nil {
		m[methodApproval] = func(ctx context.Context, p params) (any, error) {
			if p.Card == nil {
				return nil, errors.New("requestApproval: no card")
			}
			return a.RequestApproval(ctx, *p.Cred, *p.Card)
		}
	}
	if l := it.Listener; l != nil {
		m[methodCanListen] = func(_ context.Context, p params) (any, error) { return l.CanListen(*p.Cred), nil }
	}
	if d := it.Docs; d != nil {
		m[methodSearch] = func(ctx context.Context, p params) (any, error) { return d.Search(ctx, *p.Cred, p.Text, p.Limit) }
		m[methodFetch] = func(ctx context.Context, p params) (any, error) { return d.Fetch(ctx, *p.Cred, p.URL) }
	}
	if r := it.Reader; r != nil {
		m[methodListAssigned] = func(ctx context.Context, p params) (any, error) {
			var opts integration.ListOptions
			if p.Opts != nil {
				opts = *p.Opts
			}
			return r.ListAssigned(ctx, *p.Cred, opts)
		}
		if c, ok := r.(integration.CatalogReader); ok {
			m[methodWorkspaces] = func(ctx context.Context, p params) (any, error) { return c.ListWorkspaces(ctx, *p.Cred) }
			m[methodProjects] = func(ctx context.Context, p params) (any, error) { return c.ListProjects(ctx, *p.Cred, p.Instance) }
		}
		if a, ok := r.(integration.AccountReader); ok {
			m[methodAccount] = func(ctx context.Context, p params) (any, error) { return a.CurrentAccount(ctx, *p.Cred) }
		}
		if c, ok := r.(integration.CommentReader); ok {
			m[methodComments] = func(ctx context.Context, p params) (any, error) { return c.ListComments(ctx, *p.Cred, workOf(p)) }
		}
	}
	if st := it.States; st != nil {
		m[methodStates] = func(ctx context.Context, p params) (any, error) { return st.ListStates(ctx, *p.Cred, p.Instance) }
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
