package github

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
	issue := func(repo string, n int) string {
		return fmt.Sprintf(`{"number":%d,"title":"Fix it","html_url":"https://github.com/%s/issues/%d","repository_url":"https://api.github.com/repos/%s","updated_at":"2026-12-01T00:00:00Z","state":"open"}`, n, repo, n, repo)
	}
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.URL.Path == "/user":
			_, _ = w.Write([]byte(`{"login":"alice","id":1}`))
		case r.URL.Path == "/user/repos":
			// 150 repositories over two pages; acme/api is on the second.
			from, to := 0, 100
			if r.URL.Query().Get("page") == "2" {
				from, to = 100, 150
			}
			var rows []string
			for i := from; i < to; i++ {
				name := fmt.Sprintf("r%03d", i)
				if i == 149 {
					name = "api"
				}
				rows = append(rows, fmt.Sprintf(`{"full_name":"acme/%s","name":"%s","owner":{"login":"acme"}}`, name, name))
			}
			_, _ = w.Write([]byte("[" + strings.Join(rows, ",") + "]"))
		case r.URL.Path == "/issues":
			_, _ = w.Write([]byte("[" + issue("acme/api", 7) + "," + issue("acme/r001", 3) + "]"))
		case r.URL.Path == "/repos/acme/api/issues":
			_, _ = w.Write([]byte("[" + issue("acme/api", 7) + "]"))
		case r.URL.Path == "/repos/acme/api/issues/7/comments" && r.Method == http.MethodGet:
			mu.Lock()
			var rows []string
			for i, body := range comments {
				raw, _ := json.Marshal(body)
				rows = append(rows, fmt.Sprintf(`{"id":%d,"body":%s,"user":{"login":"tandemesh"},"created_at":"2026-12-01T00:00:00Z"}`, i, raw))
			}
			mu.Unlock()
			_, _ = w.Write([]byte("[" + strings.Join(rows, ",") + "]"))
		case r.URL.Path == "/repos/acme/api/issues/7/comments" && r.Method == http.MethodPost:
			var body struct {
				Body string `json:"body"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			comments = append(comments, body.Body)
			mu.Unlock()
			_, _ = w.Write([]byte(`{"html_url":"https://github.com/acme/api/issues/7#issuecomment-1"}`))
		case r.URL.Path == "/repos/acme/api/issues/7" && r.Method == http.MethodPatch:
			_, _ = w.Write([]byte(`{"number":7,"state":"closed"}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer fake.Close()

	plugin := New("whsec")
	adapter := plugin.Webhook.(*Adapter)
	adapter.BaseURL, adapter.HTTPClient = fake.URL, fake.Client()

	conformance.RunTask(t, conformance.Task{
		Plugin:   plugin,
		Cred:     integration.Credential{Provider: "github", AccessToken: "tok"},
		BadCred:  integration.Credential{Provider: "github", AccessToken: "revoked"},
		Work:     integration.WorkRef{Provider: "github", Instance: "acme/api", Type: "issue", ID: "7"},
		Projects: 150,
		State:    "closed",
		Comments: func() []string {
			mu.Lock()
			defer mu.Unlock()
			return append([]string(nil), comments...)
		},
		Webhook: conformance.WebhookSample{
			Body: []byte(`{"action":"opened","issue":{"number":7,"title":"Fix it","html_url":"https://github.com/acme/api/issues/7","user":{"login":"bob"}},"repository":{"full_name":"acme/api"},"sender":{"login":"bob"}}`),
			Sign: func(r *http.Request, body []byte) {
				mac := hmac.New(sha256.New, []byte("whsec"))
				mac.Write(body)
				r.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
			},
			Want: integration.WorkRef{Instance: "acme/api", ID: "7"},
		},
	})
}
