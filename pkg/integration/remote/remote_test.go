package remote_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/pkg/integration"
	"github.com/OpenSlash/tandemesh/pkg/integration/conformance"
)

// stubChat sends nowhere without a channel and reports one press per
// Listen, recording the reply the plane sends back.
type stubChat struct{ replies chan string }

func (stubChat) Probe(context.Context, integration.Credential) error { return nil }

func (stubChat) Send(_ context.Context, cred integration.Credential, _ integration.ChatMessage) (string, error) {
	if cred.Fields["channel"] == "" {
		return "", integration.ErrNotConfigured
	}
	return "m1", nil
}

func (stubChat) Update(context.Context, integration.Credential, string, integration.ChatMessage) error {
	return integration.ErrUnsupported
}

func (stubChat) CanListen(cred integration.Credential) bool { return cred.Fields["appToken"] != "" }

func (s stubChat) Listen(ctx context.Context, _ integration.Credential, handle func(context.Context, integration.ChatAction) string) error {
	s.replies <- handle(ctx, integration.ChatAction{ApprovalID: "apr_1", Decision: integration.ActionApprove, User: "alice"})
	<-ctx.Done()
	return ctx.Err()
}

func TestChatAcrossTheWire(t *testing.T) {
	stub := stubChat{replies: make(chan string, 1)}
	it := conformance.OutOfProcess(t, &integration.Integration{
		Manifest: integration.Manifest{ID: "stub", Name: "Stub", Kind: integration.KindChat, Capabilities: []integration.Capability{integration.CapSend}},
		Chat:     stub, Probe: stub, Listener: stub,
	})

	if _, err := it.Chat.Send(t.Context(), integration.Credential{}, integration.ChatMessage{Text: "x"}); !errors.Is(err, integration.ErrNotConfigured) {
		t.Fatalf("send without a channel = %v, want ErrNotConfigured", err)
	}
	if err := it.Chat.Update(t.Context(), integration.Credential{}, "m1", integration.ChatMessage{}); !errors.Is(err, integration.ErrUnsupported) {
		t.Fatalf("update = %v, want ErrUnsupported", err)
	}
	if it.Approver != nil || it.Webhook != nil {
		t.Fatal("slots the plugin does not fill are exposed")
	}
	listening := integration.Credential{Fields: map[string]string{"appToken": "xapp"}}
	if !it.Listener.CanListen(listening) || it.Listener.CanListen(integration.Credential{}) {
		t.Fatal("CanListen does not follow the plugin")
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	pressed := make(chan integration.ChatAction, 1)
	done := make(chan error, 1)
	go func() {
		done <- it.Listener.Listen(ctx, listening, func(_ context.Context, a integration.ChatAction) string {
			pressed <- a
			return "Approved bash by stub:alice"
		})
	}()
	select {
	case a := <-pressed:
		if a.ApprovalID != "apr_1" || a.User != "alice" {
			t.Fatalf("action = %+v", a)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the press did not reach the plane")
	}
	select {
	case reply := <-stub.replies:
		if reply != "Approved bash by stub:alice" {
			t.Fatalf("plugin got reply %q", reply)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the reply did not reach the plugin")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("listen ended with %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Listen did not return after its context ended")
	}
}
