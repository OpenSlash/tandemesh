package jira

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/OpenSlash/tandemesh/pkg/integration"
	"github.com/OpenSlash/tandemesh/pkg/integration/conformance"
)

func TestConformance(t *testing.T) {
	var mu sync.Mutex
	type comment struct {
		Body       string `json:"body"`
		Properties []struct {
			Key string `json:"key"`
		} `json:"properties"`
	}
	var comments []comment
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch path := r.URL.Path; {
		case path == "/rest/api/3/myself":
			_, _ = w.Write([]byte(`{"accountId":"a1","displayName":"alice"}`))
		case path == "/rest/api/2/search/jql":
			_, _ = w.Write([]byte(`{"issues":[{"key":"ENG-1","fields":{"summary":"Fix login","updated":"2026-12-01T00:00:00.000+0000","status":{"name":"To Do"}}}]}`))
		case path == "/rest/api/2/issue/ENG-1/comment" && r.Method == http.MethodPost:
			var c comment
			_ = json.NewDecoder(r.Body).Decode(&c)
			mu.Lock()
			comments = append(comments, c)
			id := len(comments)
			mu.Unlock()
			fmt.Fprintf(w, `{"id":"%d","self":"https://acme.atlassian.net/rest/api/2/issue/ENG-1/comment/%d"}`, id, id)
		case path == "/rest/api/2/issue/ENG-1/comment":
			mu.Lock()
			rows := make([]map[string]any, 0, len(comments))
			for i, c := range comments {
				rows = append(rows, map[string]any{"id": fmt.Sprint(i + 1), "body": c.Body, "created": "2026-12-01T00:00:00.000+0000", "properties": c.Properties})
			}
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"comments": rows})
		case path == "/rest/api/2/status":
			_, _ = w.Write([]byte(`[{"id":"1","name":"To Do","statusCategory":{"key":"new"}},{"id":"10001","name":"Done","statusCategory":{"key":"done"}}]`))
		case path == "/rest/api/2/issue/ENG-1/transitions" && r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`{"transitions":[{"id":"31","name":"Finish","to":{"id":"10001","name":"Done"}}]}`))
		case path == "/rest/api/2/issue/ENG-1/transitions" && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer fake.Close()

	plugin := New("whsec")
	plugin.Webhook.(*Adapter).HTTPClient = fake.Client()

	conformance.RunTask(t, conformance.Task{
		Plugin:   plugin,
		Cred:     integration.Credential{Provider: "jira", AccessToken: "tok", BaseURL: fake.URL},
		BadCred:  integration.Credential{Provider: "jira", AccessToken: "revoked", BaseURL: fake.URL},
		Work:     integration.WorkRef{Provider: "jira", Instance: fake.URL, Type: "issue", ID: "ENG-1"},
		Projects: 1,
		State:    "Done",
		Comments: func() []string {
			mu.Lock()
			defer mu.Unlock()
			out := make([]string, 0, len(comments))
			for _, c := range comments {
				out = append(out, c.Body)
			}
			return out
		},
		Webhook: conformance.WebhookSample{
			Body: []byte(`{"webhookEvent":"jira:issue_created","issue":{"key":"ENG-1","self":"https://acme.atlassian.net/rest/api/2/issue/1","fields":{"summary":"Fix login","updated":"2026-12-01T00:00:00.000+0000"}},"user":{"displayName":"bob"}}`),
			Sign: func(r *http.Request, body []byte) {
				mac := hmac.New(sha256.New, []byte("whsec"))
				mac.Write(body)
				r.Header.Set("X-Hub-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
			},
			Want: integration.WorkRef{Instance: "https://acme.atlassian.net", ID: "ENG-1"},
		},
	})
}

// A delivery of a comment Tandemesh posted is marked, so it does not start
// another run; Jira's payload carries no comment properties.
func TestCommentWebhookEchoIsMarked(t *testing.T) {
	var posted struct {
		Body string `json:"body"`
	}
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&posted)
		_, _ = w.Write([]byte(`{"id":"77"}`))
	}))
	defer fake.Close()
	a := &Adapter{HTTPClient: fake.Client()}
	work := integration.WorkRef{Instance: fake.URL, ID: "ENG-1"}
	if _, err := a.Comment(t.Context(), work, integration.Credential{AccessToken: "tok"}, "Done <!-- tandemesh:run=run_1 -->"); err != nil {
		t.Fatal(err)
	}
	// Jira would show HTML comments as text.
	if posted.Body != "Done" {
		t.Fatalf("posted body = %q", posted.Body)
	}
	for id, echo := range map[string]bool{"77": true, "78": false} {
		ev, err := a.Parse([]byte(`{"webhookEvent":"comment_created","issue":{"key":"ENG-1","self":"https://acme.atlassian.net/rest/api/2/issue/1"},"comment":{"id":"` + id + `","body":"Done"}}`))
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(ev.Text, integration.OutboundCommentMarker); got != echo {
			t.Errorf("comment %s marked = %v, want %v", id, got, echo)
		}
	}
}
