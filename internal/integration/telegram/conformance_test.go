package telegram

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/OpenSlash/tandemesh/pkg/integration"
	"github.com/OpenSlash/tandemesh/pkg/integration/conformance"
	"github.com/OpenSlash/tandemesh/pkg/integration/sendonly"
)

func TestConformance(t *testing.T) {
	var mu sync.Mutex
	var sent []string
	var markup []bool
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, method, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/bot"), "/")
		if token != "42:good" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"ok":false,"description":"Unauthorized"}`))
			return
		}
		var body struct {
			Text   string          `json:"text"`
			Markup json.RawMessage `json:"reply_markup"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch method {
		case "getMe":
			_, _ = w.Write([]byte(`{"ok":true,"result":{"id":42}}`))
		case "sendMessage", "editMessageText":
			mu.Lock()
			sent = append(sent, body.Text)
			markup = append(markup, body.Markup != nil)
			mu.Unlock()
			_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":7}}`))
		default:
			t.Errorf("unexpected method %s", method)
		}
	}))
	defer fake.Close()

	cred := func(token, chat string) integration.Credential {
		return integration.Credential{Provider: "telegram", AccessToken: token, Fields: map[string]string{"channel": chat}}
	}
	plugin := New(fake.URL, fake.Client())
	// The same suite runs across the plugin protocol, as an out-of-process
	// plugin would be seen by the plane.
	for name, p := range map[string]*integration.Integration{"in-tree": plugin, "remote": conformance.OutOfProcess(t, plugin)} {
		t.Run(name, func(t *testing.T) {
			conformance.RunChat(t, conformance.Chat{
				Plugin:    p,
				Cred:      cred("42:good", "-100"),
				BadCred:   cred("42:revoked", "-100"),
				NoChannel: cred("42:good", ""),
				Sent: func() []string {
					mu.Lock()
					defer mu.Unlock()
					return append([]string(nil), sent...)
				},
			})
		})
	}

	// The kit's card links are public, so they became buttons; links to
	// this computer go in the text instead.
	card := integration.ApprovalCard{Tool: "bash", Command: "ls", ApproveURL: "http://127.0.0.1:8080/a", DenyURL: "http://127.0.0.1:8080/d"}
	ref, err := plugin.Approver.RequestApproval(t.Context(), cred("42:good", "-100"), card)
	if err != nil || ref != "-100:7" {
		t.Fatalf("ref = %q, %v", ref, err)
	}
	mu.Lock()
	last, buttons := sent[len(sent)-1], markup[len(markup)-1]
	mu.Unlock()
	if buttons || !strings.Contains(last, "Approve: http://127.0.0.1:8080/a") {
		t.Fatalf("local links: buttons=%v text=%q", buttons, last)
	}
	if err := plugin.Chat.Update(t.Context(), cred("42:good", "-100"), ref, integration.ChatMessage{Text: "Approved"}); err != nil {
		t.Fatal(err)
	}
	if !sendonly.PublicURL("https://plane.example.com/a") || sendonly.PublicURL("https://100.79.1.2/a") {
		t.Fatal("PublicURL misjudges addresses")
	}
}

func TestErrorsHideTheToken(t *testing.T) {
	plugin := New("http://127.0.0.1:1", nil)
	err := plugin.Probe.Probe(t.Context(), integration.Credential{AccessToken: "42:secret"})
	if err == nil || strings.Contains(err.Error(), "42:secret") {
		t.Fatalf("err = %v", err)
	}
}
