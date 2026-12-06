package gitlab

import (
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
	var fake *httptest.Server
	issue := func(project string, iid int) string {
		return fmt.Sprintf(`{"iid":%d,"title":"Fix it","state":"opened","web_url":"%s/%s/-/issues/%d","updated_at":"2026-12-01T00:00:00Z"}`, iid, fake.URL, project, iid)
	}
	fake = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("PRIVATE-TOKEN") != "tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch path := r.URL.Path; {
		case path == "/api/v4/user":
			_, _ = w.Write([]byte(`{"id":1,"username":"alice"}`))
		case path == "/api/v4/namespaces":
			_, _ = w.Write([]byte(`[{"name":"acme","full_path":"acme"}]`))
		case path == "/api/v4/groups/acme/projects":
			// 120 projects over two pages; acme/api is on the second.
			from, to := 0, 100
			if r.URL.Query().Get("page") == "2" {
				from, to = 100, 120
			}
			var rows []string
			for i := from; i < to; i++ {
				name := fmt.Sprintf("p%03d", i)
				if i == 119 {
					name = "api"
				}
				rows = append(rows, fmt.Sprintf(`{"name":"%s","path_with_namespace":"acme/%s"}`, name, name))
			}
			_, _ = w.Write([]byte("[" + strings.Join(rows, ",") + "]"))
		case path == "/api/v4/issues":
			_, _ = w.Write([]byte("[" + issue("acme/api", 7) + "," + issue("acme/p001", 3) + "]"))
		case path == "/api/v4/projects/acme/api/issues" && r.Method == http.MethodGet:
			_, _ = w.Write([]byte("[" + issue("acme/api", 7) + "]"))
		case path == "/api/v4/projects/acme/api/issues/7/notes" && r.Method == http.MethodGet:
			mu.Lock()
			var rows []string
			for i, body := range comments {
				raw, _ := json.Marshal(body)
				rows = append(rows, fmt.Sprintf(`{"id":%d,"body":%s,"author":{"name":"tandemesh"},"created_at":"2026-12-01T00:00:00Z"}`, i, raw))
			}
			mu.Unlock()
			_, _ = w.Write([]byte("[" + strings.Join(rows, ",") + "]"))
		case path == "/api/v4/projects/acme/api/issues/7/notes" && r.Method == http.MethodPost:
			var body struct {
				Body string `json:"body"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			comments = append(comments, body.Body)
			mu.Unlock()
			_, _ = w.Write([]byte(`{"id":11}`))
		case path == "/api/v4/projects/acme/api/issues/7" && r.Method == http.MethodPut:
			_, _ = w.Write([]byte(`{"iid":7,"state":"closed"}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer fake.Close()

	plugin := New("hooktoken")
	adapter := plugin.Webhook.(*Adapter)
	adapter.BaseURL, adapter.HTTPClient = fake.URL, fake.Client()

	conformance.RunTask(t, conformance.Task{
		Plugin:   plugin,
		Cred:     integration.Credential{Provider: "gitlab", AccessToken: "tok"},
		BadCred:  integration.Credential{Provider: "gitlab", AccessToken: "revoked"},
		Work:     integration.WorkRef{Provider: "gitlab", Instance: "acme/api", Type: "issue", ID: "7"},
		Projects: 120,
		State:    "closed",
		Comments: func() []string {
			mu.Lock()
			defer mu.Unlock()
			return append([]string(nil), comments...)
		},
		Webhook: conformance.WebhookSample{
			Body:        []byte(`{"object_kind":"issue","user":{"name":"bob"},"project":{"path_with_namespace":"acme/api"},"object_attributes":{"iid":7,"title":"Fix it","state":"opened","action":"open","updated_at":"2026-12-01T00:00:00Z"}}`),
			Sign:        func(r *http.Request, _ []byte) { r.Header.Set("X-Gitlab-Token", "hooktoken") },
			SharedToken: true,
			Want:        integration.WorkRef{Instance: "acme/api", ID: "7"},
		},
	})
}
