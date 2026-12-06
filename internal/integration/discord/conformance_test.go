package discord

import (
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
	var sent []string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/webhooks/1/good") {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"Unknown Webhook","code":10015}`))
			return
		}
		switch r.Method {
		case http.MethodGet:
			_, _ = w.Write([]byte(`{"id":"1","name":"Tandemesh"}`))
		case http.MethodPost, http.MethodPatch:
			var p payload
			_ = json.NewDecoder(r.Body).Decode(&p)
			if p.AllowedMentions.Parse == nil {
				t.Error("allowed_mentions is missing, so a command could ping @everyone")
			}
			text := p.Content
			for _, e := range p.Embeds {
				text += e.Title + "\n" + e.Description
			}
			mu.Lock()
			sent = append(sent, text)
			mu.Unlock()
			_, _ = w.Write([]byte(`{"id":"m1"}`))
		}
	}))
	defer fake.Close()

	cred := func(url string) integration.Credential {
		return integration.Credential{Provider: "discord", Fields: map[string]string{"webhookUrl": url}}
	}
	conformance.RunChat(t, conformance.Chat{
		Plugin:    New(fake.Client()),
		Cred:      cred(fake.URL + "/api/webhooks/1/good"),
		BadCred:   cred(fake.URL + "/api/webhooks/1/deleted"),
		NoChannel: cred(""),
		Sent: func() []string {
			mu.Lock()
			defer mu.Unlock()
			return append([]string(nil), sent...)
		},
	})
}
