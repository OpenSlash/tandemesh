package plane

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
	var comments, sources []string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != "tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		const project = "/api/v1/workspaces/acme/projects/p1"
		switch path := r.URL.Path; {
		case path == "/api/v1/users/me/":
			_, _ = w.Write([]byte(`{"id":"u1","display_name":"alice"}`))
		case path == "/api/v1/workspaces/":
			_, _ = w.Write([]byte(`[{"slug":"acme","name":"Acme"}]`))
		case path == "/api/v1/workspaces/acme/projects/":
			_, _ = w.Write([]byte(`[{"id":"p1","name":"Web","identifier":"WEB"},{"id":"p2","name":"Ops","identifier":"OPS"}]`))
		case path == project+"/work-items/":
			_, _ = w.Write([]byte(`{"results":[{"id":"wi1","name":"Fix login","updated_at":"2026-12-01T00:00:00Z","state":"s1"}],"next_page_results":false}`))
		case path == project+"/states/":
			_, _ = w.Write([]byte(`[{"id":"s1","name":"Todo","group":"unstarted"},{"id":"s2","name":"Done","group":"completed"}]`))
		case path == project+"/work-items/wi1/comments/" && r.Method == http.MethodPost:
			var body struct {
				HTML   string `json:"comment_html"`
				Source string `json:"external_source"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if strings.Contains(body.HTML, "&lt;!--") {
				t.Errorf("the marker is escaped into visible text: %s", body.HTML)
			}
			mu.Lock()
			comments = append(comments, body.HTML)
			sources = append(sources, body.Source)
			mu.Unlock()
			_, _ = w.Write([]byte(`{"id":"c1"}`))
		case path == project+"/issues/wi1/comments/":
			mu.Lock()
			rows := make([]map[string]string, 0, len(comments))
			for i, c := range comments {
				// Like Plane, comment_stripped is recomputed from the HTML,
				// which drops HTML comments.
				rows = append(rows, map[string]string{"id": "c1", "comment_html": c, "comment_stripped": stripHTML(c), "external_source": sources[i], "created_at": "2026-12-01T00:00:00Z"})
			}
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(rows)
		case path == project+"/work-items/wi1/" && r.Method == http.MethodPatch:
			_, _ = w.Write([]byte(`{"id":"wi1","state":"s2"}`))
		case r.Method == http.MethodGet:
			// Labels and members are best-effort lookups.
			w.WriteHeader(http.StatusNotFound)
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
		Cred:     integration.Credential{Provider: "plane", AccessToken: "tok"},
		BadCred:  integration.Credential{Provider: "plane", AccessToken: "revoked"},
		Work:     integration.WorkRef{Provider: "plane", Instance: "acme/p1", Type: "issue", ID: "wi1"},
		Projects: 3, // the workspace and its two projects
		State:    "s2",
		Comments: func() []string {
			mu.Lock()
			defer mu.Unlock()
			return append([]string(nil), comments...)
		},
		Webhook: conformance.WebhookSample{
			Body: []byte(`{"event":"issue","action":"created","webhook_id":"wh1","data":{"id":"wi1","name":"Fix login","project":"p1","workspace_slug":"acme","updated_at":"2026-12-01T00:00:00Z"}}`),
			Sign: func(r *http.Request, body []byte) {
				mac := hmac.New(sha256.New, []byte("whsec"))
				mac.Write(body)
				r.Header.Set("X-Plane-Signature", hex.EncodeToString(mac.Sum(nil)))
			},
			Want: integration.WorkRef{Instance: "acme/p1", ID: "wi1"},
		},
	})
}
