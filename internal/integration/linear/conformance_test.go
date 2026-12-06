package linear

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
	var comments []string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"errors":[{"message":"authentication required"}]}`))
			return
		}
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		q := req.Query
		switch {
		case strings.Contains(q, "commentCreate"):
			mu.Lock()
			comments = append(comments, req.Variables["body"].(string))
			mu.Unlock()
			_, _ = w.Write([]byte(`{"data":{"commentCreate":{"success":true,"comment":{"url":"https://linear.app/acme/issue/ENG-1#c1"}}}}`))
		case strings.Contains(q, "issueUpdate"):
			if req.Variables["stateId"] != "s-done" {
				t.Errorf("transition to %v", req.Variables["stateId"])
			}
			_, _ = w.Write([]byte(`{"data":{"issueUpdate":{"success":true}}}`))
		case strings.Contains(q, "IssueStates"):
			_, _ = w.Write([]byte(`{"data":{"issue":{"team":{"states":{"nodes":[{"id":"s-todo","name":"Todo","type":"unstarted"},{"id":"s-done","name":"Done","type":"completed"}]}}}}}`))
		case strings.Contains(q, "teams(filter"):
			_, _ = w.Write([]byte(`{"data":{"teams":{"nodes":[{"states":{"nodes":[{"id":"s-todo","name":"Todo","type":"unstarted"},{"id":"s-done","name":"Done","type":"completed"}]}}]}}}`))
		case strings.Contains(q, "issue(id"):
			mu.Lock()
			var nodes []string
			for i, body := range comments {
				raw, _ := json.Marshal(body)
				nodes = append(nodes, fmt.Sprintf(`{"id":"c%d","body":%s,"createdAt":"2026-12-01T00:00:00Z","user":{"name":"tandemesh"}}`, i, raw))
			}
			mu.Unlock()
			_, _ = w.Write([]byte(`{"data":{"issue":{"comments":{"nodes":[` + strings.Join(nodes, ",") + `]}}}}`))
		case strings.Contains(q, "assignedIssues"):
			_, _ = w.Write([]byte(`{"data":{"viewer":{"assignedIssues":{"nodes":[
				{"id":"i1","identifier":"ENG-1","title":"Fix login","url":"https://linear.app/acme/issue/ENG-1","updatedAt":"2026-12-01T00:00:00Z","team":{"key":"ENG"},"state":{"name":"Todo"},"labels":{"nodes":[]}},
				{"id":"i2","identifier":"OPS-2","title":"Rotate keys","url":"https://linear.app/acme/issue/OPS-2","updatedAt":"2026-12-01T00:00:00Z","team":{"key":"OPS"},"labels":{"nodes":[]}}]}}}}`))
		case strings.Contains(q, "organization"):
			_, _ = w.Write([]byte(`{"data":{"organization":{"name":"Acme","urlKey":"acme"}}}`))
		case strings.Contains(q, "teams("):
			_, _ = w.Write([]byte(`{"data":{"teams":{"nodes":[{"key":"ENG","name":"Engineering"},{"key":"OPS","name":"Operations"}]}}}`))
		case strings.Contains(q, "viewer"):
			_, _ = w.Write([]byte(`{"data":{"viewer":{"id":"u1","name":"alice","email":"alice@example.com"}}}`))
		default:
			t.Errorf("unexpected query %s", q)
		}
	}))
	defer fake.Close()

	plugin := New("whsec")
	adapter := plugin.Webhook.(*Adapter)
	adapter.BaseURL, adapter.HTTPClient = fake.URL, fake.Client()

	conformance.RunTask(t, conformance.Task{
		Plugin:   plugin,
		Cred:     integration.Credential{Provider: "linear", AccessToken: "tok"},
		BadCred:  integration.Credential{Provider: "linear", AccessToken: "expired"},
		Work:     integration.WorkRef{Provider: "linear", Instance: "ENG", Type: "issue", ID: "ENG-1"},
		Projects: 2,
		State:    "Done",
		Comments: func() []string {
			mu.Lock()
			defer mu.Unlock()
			return append([]string(nil), comments...)
		},
		Webhook: conformance.WebhookSample{
			Body: []byte(`{"action":"create","type":"Issue","data":{"id":"i1","identifier":"ENG-1","title":"Fix login","url":"https://linear.app/acme/issue/ENG-1","updatedAt":"2026-12-01T00:00:00Z","team":{"key":"ENG"}}}`),
			Sign: func(r *http.Request, body []byte) {
				mac := hmac.New(sha256.New, []byte("whsec"))
				mac.Write(body)
				r.Header.Set("Linear-Signature", hex.EncodeToString(mac.Sum(nil)))
			},
			Want: integration.WorkRef{Instance: "ENG", ID: "ENG-1"},
		},
	})
}
