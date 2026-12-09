package gitea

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
	var fake *httptest.Server
	issue := func(repo string, n int) string {
		return fmt.Sprintf(`{"number":%d,"title":"Fix it","state":"open","html_url":"%s/%s/issues/%d","updated_at":"2026-12-01T00:00:00Z","repository":{"full_name":"%s"}}`, n, fake.URL, repo, n, repo)
	}
	fake = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "token tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		q := r.URL.Query()
		switch path := r.URL.Path; {
		case path == "/api/v1/user":
			_, _ = w.Write([]byte(`{"id":1,"login":"alice"}`))
		case path == "/api/v1/user/orgs":
			_, _ = w.Write([]byte(`[{"username":"acme"}]`))
		case path == "/api/v1/orgs/acme/repos":
			// 60 repositories over two pages; acme/api is on the second.
			from, to := 0, 50
			if q.Get("page") == "2" {
				from, to = 50, 60
			}
			var rows []string
			for i := from; i < to; i++ {
				name := fmt.Sprintf("r%02d", i)
				if i == 59 {
					name = "api"
				}
				rows = append(rows, fmt.Sprintf(`{"name":"%s","full_name":"acme/%s"}`, name, name))
			}
			_, _ = w.Write([]byte("[" + strings.Join(rows, ",") + "]"))
		case path == "/api/v1/orgs/alice/repos":
			w.WriteHeader(http.StatusNotFound)
		case path == "/api/v1/users/alice/repos":
			_, _ = w.Write([]byte(`[{"name":"dots","full_name":"alice/dots"}]`))
		case path == "/api/v1/repos/issues/search":
			_, _ = w.Write([]byte("[" + issue("acme/api", 7) + "," + issue("acme/r01", 3) + "]"))
		case path == "/api/v1/repos/acme/api/issues" && r.Method == http.MethodGet && q.Get("assigned_by") == "":
			// A binding reads the whole repository, not one person's issues.
			_, _ = w.Write([]byte("[" + issue("acme/api", 7) + "]"))
		case path == "/api/v1/repos/acme/api/issues/7/comments" && r.Method == http.MethodGet:
			mu.Lock()
			var rows []string
			for i, body := range comments {
				raw, _ := json.Marshal(body)
				rows = append(rows, fmt.Sprintf(`{"id":%d,"body":%s,"user":{"login":"alice"},"created_at":"2026-12-01T00:00:00Z"}`, i, raw))
			}
			mu.Unlock()
			_, _ = w.Write([]byte("[" + strings.Join(rows, ",") + "]"))
		case path == "/api/v1/repos/acme/api/issues/7/comments" && r.Method == http.MethodPost:
			var body struct {
				Body string `json:"body"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			comments = append(comments, body.Body)
			mu.Unlock()
			_, _ = w.Write([]byte(`{"id":11,"html_url":"` + fake.URL + `/acme/api/issues/7#issuecomment-11"}`))
		case path == "/api/v1/repos/acme/api/issues/7" && r.Method == http.MethodPatch:
			_, _ = w.Write([]byte(`{"number":7,"state":"closed"}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer fake.Close()

	plugin := New("hooksecret")
	plugin.Webhook.(*Adapter).HTTPClient = fake.Client()
	cred := func(token string) integration.Credential {
		return integration.Credential{Provider: "gitea", AccessToken: token, BaseURL: fake.URL}
	}

	// The same suite runs across the plugin protocol, as an out-of-process
	// plugin would be seen by the plane.
	for name, p := range map[string]*integration.Integration{"in-tree": plugin, "remote": conformance.OutOfProcess(t, plugin)} {
		t.Run(name, func(t *testing.T) {
			conformance.RunTask(t, conformance.Task{
				Plugin:   p,
				Cred:     cred("tok"),
				BadCred:  cred("revoked"),
				Work:     integration.WorkRef{Provider: "gitea", Instance: "acme/api", Type: "issue", ID: "7"},
				Projects: 61,
				State:    "closed",
				Comments: func() []string {
					mu.Lock()
					defer mu.Unlock()
					return append([]string(nil), comments...)
				},
				Webhook: conformance.WebhookSample{
					Body: []byte(`{"action":"opened","issue":{"number":7,"title":"Fix it","state":"open","html_url":"https://codeberg.org/acme/api/issues/7","updated_at":"2026-12-01T00:00:00Z"},"repository":{"full_name":"acme/api"},"sender":{"login":"bob"}}`),
					Sign: func(r *http.Request, body []byte) {
						mac := hmac.New(sha256.New, []byte("hooksecret"))
						mac.Write(body)
						r.Header.Set("X-Gitea-Signature", hex.EncodeToString(mac.Sum(nil)))
					},
					Want: integration.WorkRef{Instance: "acme/api", ID: "7"},
				},
			})
		})
	}
}

func TestParse(t *testing.T) {
	a := &Adapter{}
	cases := []struct {
		name, body, kind, text string
	}{
		{"opened", `{"action":"opened","issue":{"number":7},"repository":{"full_name":"acme/api"}}`, "opened", ""},
		{"closed", `{"action":"closed","issue":{"number":7,"state":"closed"},"repository":{"full_name":"acme/api"}}`, "closed", ""},
		{"comment", `{"action":"created","issue":{"number":7},"comment":{"id":3,"body":"please retry"},"repository":{"full_name":"acme/api"}}`, "comment", "please retry"},
		{"edited comment", `{"action":"edited","issue":{"number":7},"comment":{"id":3,"body":"x"},"repository":{"full_name":"acme/api"}}`, "skip", ""},
		{"pull request comment", `{"action":"created","issue":{"number":8,"pull_request":{}},"comment":{"id":4,"body":"x"},"repository":{"full_name":"acme/api"}}`, "skip", ""},
		{"push", `{"ref":"refs/heads/main","repository":{"full_name":"acme/api"}}`, "skip", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ev, err := a.Parse([]byte(c.body))
			if err != nil {
				t.Fatal(err)
			}
			if ev.Kind != c.kind || ev.Text != c.text {
				t.Fatalf("kind %q text %q, want %q %q", ev.Kind, ev.Text, c.kind, c.text)
			}
		})
	}
}

func TestForgejoSignatureHeader(t *testing.T) {
	body := []byte(`{}`)
	mac := hmac.New(sha256.New, []byte("s"))
	mac.Write(body)
	r := httptest.NewRequest(http.MethodPost, "/", nil)
	r.Header.Set("X-Forgejo-Signature", hex.EncodeToString(mac.Sum(nil)))
	if err := (&Adapter{}).VerifyWithSecret(r, body, "s"); err != nil {
		t.Fatal(err)
	}
}
