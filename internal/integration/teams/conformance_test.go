package teams

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/OpenSlash/tandemesh/pkg/integration"
	"github.com/OpenSlash/tandemesh/pkg/integration/conformance"
)

func TestConformance(t *testing.T) {
	var mu sync.Mutex
	var sent []string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p struct {
			Attachments []struct {
				ContentType string `json:"contentType"`
				Content     struct {
					Body []struct {
						Text string `json:"text"`
					} `json:"body"`
				} `json:"content"`
			} `json:"attachments"`
		}
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil || len(p.Attachments) != 1 || p.Attachments[0].ContentType != "application/vnd.microsoft.card.adaptive" {
			t.Errorf("not an Adaptive Card message: %v", err)
		}
		text := ""
		for _, b := range p.Attachments[0].Content.Body {
			text += b.Text + "\n"
		}
		mu.Lock()
		sent = append(sent, text)
		mu.Unlock()
		w.WriteHeader(http.StatusAccepted)
	}))
	defer fake.Close()

	cred := func(url string) integration.Credential {
		return integration.Credential{Provider: "teams", Fields: map[string]string{"webhookUrl": url}}
	}
	conformance.RunChat(t, conformance.Chat{
		Plugin:    New(fake.Client()),
		Cred:      cred(fake.URL + "/workflows/1"),
		BadCred:   cred("not a url"),
		NoChannel: cred(""),
		Sent: func() []string {
			mu.Lock()
			defer mu.Unlock()
			return append([]string(nil), sent...)
		},
	})
}
