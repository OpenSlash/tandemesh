// Package conformance checks that an integration plugin behaves the way the
// core relies on. A plugin's tests wire it to a local fake of its platform
// (httptest; tests never reach the network) and call RunTask or RunChat.
package conformance

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// Task describes a task plugin wired to a fake of its platform.
type Task struct {
	Plugin *integration.Integration
	// Cred is accepted by the fake; BadCred is rejected.
	Cred, BadCred integration.Credential
	// Work is an item the fake serves among the credential's assigned items.
	Work integration.WorkRef
	// Comments returns the comment bodies the fake received, in order. The
	// fake serves them back when the plugin reads comments.
	Comments func() []string
	// State is a state the fake accepts for Transition. Required when the
	// plugin declares the transition capability.
	State string
	// Projects is how many bindable projects the fake serves in all, across
	// every workspace and page; the catalog must return them all.
	Projects int
	Webhook  WebhookSample
}

// WebhookSample is one delivery as the platform sends it.
type WebhookSample struct {
	Body []byte
	// Sign adds the platform's signature to r, made with the secret the
	// plugin was built with. Nil when the platform does not sign.
	Sign func(r *http.Request, body []byte)
	// SharedToken means Sign sends the secret itself (GitLab) instead of
	// signing the body, so only a missing or wrong token can be detected.
	SharedToken bool
	// Want is the work item the delivery is about; Instance and ID are
	// compared.
	Want integration.WorkRef
}

// RunTask runs the task profile's checks.
func RunTask(t *testing.T, c Task) {
	t.Helper()
	p := c.Plugin
	id := p.Manifest.ID
	ctx := t.Context()

	t.Run("validate", func(t *testing.T) {
		if err := p.Validate(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("probe", func(t *testing.T) { probe(t, p, c.Cred, c.BadCred) })

	t.Run("catalog", func(t *testing.T) {
		catalog, _ := integration.As[integration.CatalogReader](p.Reader)
		workspaces, err := catalog.ListWorkspaces(ctx, c.Cred)
		if err != nil || len(workspaces) == 0 {
			t.Fatalf("workspaces = %v, %v", workspaces, err)
		}
		// A workspace can be bindable itself (a Jira site).
		seen := map[string]bool{}
		for _, ws := range workspaces {
			if ws.Instance != "" {
				seen[ws.Instance] = true
			}
			projects, err := catalog.ListProjects(ctx, c.Cred, ws.ID)
			if err != nil {
				t.Fatalf("projects of %s: %v", ws.ID, err)
			}
			for _, project := range projects {
				if project.Instance != "" {
					seen[project.Instance] = true
				}
			}
		}
		if len(seen) < max(c.Projects, 1) {
			t.Fatalf("catalog returned %d bindable projects, the fake serves %d; is a page missed?", len(seen), c.Projects)
		}
		if !seen[c.Work.Instance] {
			t.Fatalf("catalog does not offer %q, the instance of the sample work item", c.Work.Instance)
		}
	})

	t.Run("reader", func(t *testing.T) {
		// A binding reads its own instance; that listing must find the
		// sample item and nothing from elsewhere.
		items, err := p.Reader.ListAssigned(ctx, c.Cred, integration.ListOptions{Limit: 50, Instance: c.Work.Instance})
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, item := range items {
			if item.Ref.Provider != id {
				t.Errorf("item %s has provider %q, want %q", item.Ref.ID, item.Ref.Provider, id)
			}
			if !strings.EqualFold(item.Ref.Instance, c.Work.Instance) {
				t.Errorf("listing %s returned %s from %s", c.Work.Instance, item.Ref.ID, item.Ref.Instance)
			}
			found = found || item.Ref.ID == c.Work.ID
		}
		if !found {
			t.Fatalf("listing %s does not include %s: %+v", c.Work.Instance, c.Work.ID, items)
		}
		// Platforms with a personal inbox list across instances too; those
		// that need an instance (Plane) may refuse.
		all, err := p.Reader.ListAssigned(ctx, c.Cred, integration.ListOptions{Limit: 50})
		if err != nil {
			return
		}
		for _, item := range all {
			if item.Ref.Provider != id || item.Ref.Instance == "" {
				t.Errorf("inbox item %+v lacks its provider or instance", item.Ref)
			}
		}
	})

	t.Run("account", func(t *testing.T) {
		reader, _ := integration.As[integration.AccountReader](p.Reader)
		account, err := reader.CurrentAccount(ctx, c.Cred)
		if err != nil || (account.ID == "" && account.Login == "") {
			t.Fatalf("account = %+v, %v", account, err)
		}
	})

	t.Run("comment", func(t *testing.T) {
		if _, err := p.Work.Comment(ctx, c.Work, c.Cred, "conformance comment"); err != nil {
			t.Fatal(err)
		}
		got := c.Comments()
		if len(got) == 0 || !strings.Contains(got[len(got)-1], "conformance comment") {
			t.Fatalf("the fake received %q", got)
		}
		// Sync reads comments back; one Tandemesh wrote must come back
		// marked, or it is taken for someone else's. How the mark is kept
		// is the platform's choice (hidden markup, comment properties).
		if reader, reads := integration.As[integration.CommentReader](p.Reader); reads {
			back, err := reader.ListComments(ctx, c.Cred, c.Work)
			if err != nil {
				t.Fatalf("read comments back: %v", err)
			}
			i := slices.IndexFunc(back, func(cm integration.Comment) bool { return strings.Contains(cm.Body, "conformance comment") })
			if i < 0 {
				t.Fatalf("the comment does not come back from ListComments: %+v", back)
			}
			if !strings.Contains(back[i].Body, integration.OutboundCommentMarker) {
				t.Fatalf("the comment comes back without integration.OutboundCommentMarker, so sync takes it for someone else's: %q", back[i].Body)
			}
		}
	})

	t.Run("transition", func(t *testing.T) {
		if !slices.Contains(p.Manifest.Capabilities, integration.CapTransition) {
			t.Skip("transition not declared")
		}
		if c.State == "" {
			t.Fatal("the plugin declares transition but the test gives no State")
		}
		if p.States != nil {
			states, err := p.States.ListStates(ctx, c.Cred, c.Work.Instance)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.ContainsFunc(states, func(s integration.State) bool { return s.Name == c.State || s.ID == c.State }) {
				t.Fatalf("State %q is not among the listed states %+v", c.State, states)
			}
		}
		if err := p.Work.Transition(ctx, c.Work, c.Cred, c.State); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("webhook", func(t *testing.T) {
		w := c.Webhook
		req := httptest.NewRequest(http.MethodPost, "/webhooks/"+id, strings.NewReader(string(w.Body)))
		if w.Sign != nil {
			w.Sign(req, w.Body)
		}
		if err := p.Webhook.Verify(req, w.Body); err != nil {
			t.Fatalf("signed delivery rejected: %v", err)
		}
		if w.Sign != nil {
			unsigned := httptest.NewRequest(http.MethodPost, "/webhooks/"+id, strings.NewReader(string(w.Body)))
			if err := p.Webhook.Verify(unsigned, w.Body); err == nil {
				t.Fatal("an unsigned delivery was accepted")
			}
		}
		if w.Sign != nil && !w.SharedToken {
			tampered := append([]byte(nil), w.Body...)
			tampered = append(tampered, ' ')
			if err := p.Webhook.Verify(req, tampered); err == nil {
				t.Fatal("a delivery whose body no longer matches its signature was accepted")
			}
		}
		ev, err := p.Webhook.Parse(w.Body)
		if err != nil {
			t.Fatal(err)
		}
		ref, _, _, _, err := p.Webhook.Normalize(ev)
		if err != nil {
			t.Fatal(err)
		}
		if ref.Provider != id || ref.Instance != w.Want.Instance || ref.ID != w.Want.ID {
			t.Fatalf("normalized %+v, want %s %s in %s", ref, id, w.Want.ID, w.Want.Instance)
		}
	})
}

// Chat describes a chat plugin wired to a fake of its platform.
type Chat struct {
	Plugin *integration.Integration
	// Cred posts to a channel the fake knows; BadCred is rejected;
	// NoChannel is valid but names no channel.
	Cred, BadCred, NoChannel integration.Credential
	// Sent returns the message texts the fake received, in order.
	Sent func() []string
	// ListenCred holds a long connection to the fake. Required when the
	// plugin has a Listener.
	ListenCred integration.Credential
}

// RunChat runs the chat profile's checks.
func RunChat(t *testing.T, c Chat) {
	t.Helper()
	p := c.Plugin
	ctx := t.Context()

	t.Run("validate", func(t *testing.T) {
		if err := p.Validate(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("probe", func(t *testing.T) { probe(t, p, c.Cred, c.BadCred) })

	t.Run("send", func(t *testing.T) {
		// Fan-out skips a platform without a channel quietly.
		if _, err := p.Chat.Send(ctx, c.NoChannel, integration.ChatMessage{Text: "x"}); !errors.Is(err, integration.ErrNotConfigured) {
			t.Fatalf("send without a channel = %v, want ErrNotConfigured", err)
		}
		if _, err := p.Chat.Send(ctx, c.Cred, integration.ChatMessage{Text: "conformance message"}); err != nil {
			t.Fatal(err)
		}
		if got := c.Sent(); len(got) == 0 || !strings.Contains(got[len(got)-1], "conformance message") {
			t.Fatalf("the fake received %q", got)
		}
	})

	t.Run("approval", func(t *testing.T) {
		if p.Approver == nil {
			t.Skip("no approval cards")
		}
		card := integration.ApprovalCard{ApprovalID: "apr_1", Tool: "bash", Command: "git push", Risk: "high", ApproveURL: "https://plane.test/approve", DenyURL: "https://plane.test/deny"}
		if _, err := p.Approver.RequestApproval(ctx, c.Cred, card); err != nil {
			t.Fatal(err)
		}
		if _, err := p.Approver.RequestApproval(ctx, c.NoChannel, card); err == nil {
			t.Fatal("a card without a channel was accepted")
		}
	})

	t.Run("listen", func(t *testing.T) {
		if p.Listener == nil {
			t.Skip("no long connection")
		}
		if !p.Listener.CanListen(c.ListenCred) {
			t.Fatal("CanListen is false for ListenCred")
		}
		// The plane stops a listener by cancelling it; it must return.
		lctx, cancel := context.WithCancel(ctx)
		done := make(chan error, 1)
		go func() {
			done <- p.Listener.Listen(lctx, c.ListenCred, func(context.Context, integration.ChatAction) string { return "" })
		}()
		time.Sleep(200 * time.Millisecond)
		cancel()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Fatal("Listen did not return after its context ended")
		}
	})
}

func probe(t *testing.T, p *integration.Integration, good, bad integration.Credential) {
	t.Helper()
	if err := p.Probe.Probe(t.Context(), good); err != nil {
		t.Fatalf("probe with a valid credential: %v", err)
	}
	if err := p.Probe.Probe(t.Context(), bad); err == nil {
		t.Fatal("probe accepted a rejected credential")
	}
}
