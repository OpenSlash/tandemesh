package wecom

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"github.com/OpenSlash/tandemesh/pkg/integration"
	"github.com/OpenSlash/tandemesh/pkg/integration/conformance"
)

func TestConformance(t *testing.T) {
	var mu sync.Mutex
	var sent []string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("key") != "good" {
			_, _ = w.Write([]byte(`{"errcode":93000,"errmsg":"invalid webhook url"}`))
			return
		}
		var body struct {
			Text, Markdown struct {
				Content string `json:"content"`
			}
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		sent = append(sent, body.Text.Content+body.Markdown.Content)
		mu.Unlock()
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
	}))
	defer fake.Close()

	cred := func(hook string) integration.Credential {
		return integration.Credential{Provider: "wecom", Fields: map[string]string{"webhookUrl": hook}}
	}
	conformance.RunChat(t, conformance.Chat{
		Plugin:    New(fake.Client()),
		Cred:      cred(fake.URL + "/cgi-bin/webhook/send?key=good"),
		BadCred:   cred(fake.URL + "/cgi-bin/webhook/send"),
		NoChannel: cred(""),
		Sent: func() []string {
			mu.Lock()
			defer mu.Unlock()
			return append([]string(nil), sent...)
		},
	})
	mu.Lock()
	last := sent[len(sent)-1]
	mu.Unlock()
	if !strings.Contains(last, "[Approve](https://plane.test/approve)") {
		t.Fatalf("card lacks its links: %q", last)
	}
}

func TestClipBytes(t *testing.T) {
	got := clipBytes(strings.Repeat("审批", 2000), 4096)
	if len(got) > 4096 || !utf8.ValidString(got) || !strings.HasSuffix(got, "…") {
		t.Fatalf("len %d valid %v", len(got), utf8.ValidString(got))
	}
}
