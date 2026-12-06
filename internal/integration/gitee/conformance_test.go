package gitee

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/pkg/integration"
	"github.com/OpenSlash/tandemesh/pkg/integration/conformance"
)

func TestConformance(t *testing.T) {
	var mu sync.Mutex
	var comments []string
	var fake *httptest.Server
	issue := func(repo, n string) string {
		return fmt.Sprintf(`{"number":"%s","title":"Fix it","state":"open","html_url":"%s/%s/issues/%s","updated_at":"2026-12-01T00:00:00+08:00","repository":{"full_name":"%s"}}`, n, fake.URL, repo, n, repo)
	}
	fake = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("access_token") != "tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch path := r.URL.Path; {
		case path == "/api/v5/user":
			_, _ = w.Write([]byte(`{"id":1,"login":"alice"}`))
		case path == "/api/v5/user/orgs":
			_, _ = w.Write([]byte(`[{"login":"acme"}]`))
		case path == "/api/v5/orgs/acme/repos":
			// 130 repositories over two pages; acme/api is on the second.
			from, to := 0, 100
			if q.Get("page") == "2" {
				from, to = 100, 130
			}
			var rows []string
			for i := from; i < to; i++ {
				name := fmt.Sprintf("r%03d", i)
				if i == 129 {
					name = "api"
				}
				rows = append(rows, fmt.Sprintf(`{"name":"%s","full_name":"acme/%s"}`, name, name))
			}
			_, _ = w.Write([]byte("[" + strings.Join(rows, ",") + "]"))
		case path == "/api/v5/user/repos":
			_, _ = w.Write([]byte(`[{"name":"dots","full_name":"alice/dots"}]`))
		case path == "/api/v5/user/issues":
			_, _ = w.Write([]byte("[" + issue("acme/api", "I7") + "," + issue("acme/r001", "I3") + "]"))
		case path == "/api/v5/repos/acme/api/issues" && q.Get("assignee") == "alice":
			_, _ = w.Write([]byte("[" + issue("acme/api", "I7") + "]"))
		case path == "/api/v5/repos/acme/api/issues/I7/comments" && r.Method == http.MethodGet:
			mu.Lock()
			var rows []string
			for i, body := range comments {
				raw, _ := json.Marshal(body)
				rows = append(rows, fmt.Sprintf(`{"id":%d,"body":%s,"user":{"login":"alice"},"created_at":"2026-12-01T00:00:00+08:00"}`, i, raw))
			}
			mu.Unlock()
			_, _ = w.Write([]byte("[" + strings.Join(rows, ",") + "]"))
		case path == "/api/v5/repos/acme/api/issues/I7/comments" && r.Method == http.MethodPost:
			var body struct {
				Body string `json:"body"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			comments = append(comments, body.Body)
			mu.Unlock()
			_, _ = w.Write([]byte(`{"id":11}`))
		case path == "/api/v5/repos/acme/issues/I7" && r.Method == http.MethodPatch:
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["repo"] != "api" || body["state"] != "closed" {
				t.Errorf("transition body %v", body)
			}
			_, _ = w.Write([]byte(`{"number":"I7","state":"closed"}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer fake.Close()

	plugin := New("hooksecret")
	adapter := plugin.Webhook.(*Adapter)
	adapter.BaseURL, adapter.HTTPClient = fake.URL, fake.Client()

	conformance.RunTask(t, conformance.Task{
		Plugin:   plugin,
		Cred:     integration.Credential{Provider: "gitee", AccessToken: "tok"},
		BadCred:  integration.Credential{Provider: "gitee", AccessToken: "revoked"},
		Work:     integration.WorkRef{Provider: "gitee", Instance: "acme/api", Type: "issue", ID: "I7"},
		Projects: 131,
		State:    "closed",
		Comments: func() []string {
			mu.Lock()
			defer mu.Unlock()
			return append([]string(nil), comments...)
		},
		Webhook: conformance.WebhookSample{
			Body: []byte(`{"hook_name":"issue_hooks","action":"open","issue":{"number":"I7","title":"Fix it","state":"open","html_url":"https://gitee.com/acme/api/issues/I7","updated_at":"2026-12-01T00:00:00+08:00"},"repository":{"full_name":"acme/api"},"sender":{"login":"bob"}}`),
			Sign: func(r *http.Request, _ []byte) {
				ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
				r.Header.Set("X-Gitee-Timestamp", ts)
				r.Header.Set("X-Gitee-Token", sign(ts, "hooksecret"))
			},
			// The signature covers the timestamp, not the body.
			SharedToken: true,
			Want:        integration.WorkRef{Instance: "acme/api", ID: "I7"},
		},
	})
}

func TestVerifyWithSecret(t *testing.T) {
	a := &Adapter{}
	req := func(token, ts string) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/", nil)
		r.Header.Set("X-Gitee-Token", token)
		if ts != "" {
			r.Header.Set("X-Gitee-Timestamp", ts)
		}
		return r
	}
	now := strconv.FormatInt(time.Now().UnixMilli(), 10)
	old := strconv.FormatInt(time.Now().Add(-2*time.Hour).UnixMilli(), 10)
	cases := []struct {
		name string
		r    *http.Request
		ok   bool
	}{
		{"signed", req(sign(now, "s"), now), true},
		{"password", req("s", ""), true},
		{"wrong password", req("x", ""), false},
		{"replayed", req(sign(old, "s"), old), false},
		{"wrong secret", req(sign(now, "x"), now), false},
	}
	for _, c := range cases {
		if err := a.VerifyWithSecret(c.r, nil, "s"); (err == nil) != c.ok {
			t.Errorf("%s: err = %v", c.name, err)
		}
	}
}

func TestParse(t *testing.T) {
	a := &Adapter{}
	cases := []struct{ name, body, kind, text string }{
		{"closed", `{"hook_name":"issue_hooks","action":"close","issue":{"number":"I7"},"repository":{"full_name":"acme/api"}}`, "closed", ""},
		{"comment", `{"hook_name":"note_hooks","action":"comment","noteable_type":"Issue","issue":{"number":"I7"},"comment":{"id":3,"body":"retry"},"repository":{"full_name":"acme/api"}}`, "comment", "retry"},
		{"pull request comment", `{"hook_name":"note_hooks","action":"comment","noteable_type":"PullRequest","issue":{"number":"I7"},"comment":{"id":3,"body":"x"},"repository":{"full_name":"acme/api"}}`, "skip", ""},
		{"push", `{"hook_name":"push_hooks","repository":{"full_name":"acme/api"}}`, "skip", ""},
	}
	for _, c := range cases {
		ev, err := a.Parse([]byte(c.body))
		if err != nil || ev.Kind != c.kind || ev.Text != c.text {
			t.Errorf("%s: %+v, %v", c.name, ev, err)
		}
	}
}
