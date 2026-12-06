package dingtalk

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/pkg/integration"
	"github.com/OpenSlash/tandemesh/pkg/integration/conformance"
)

func TestConformance(t *testing.T) {
	var mu sync.Mutex
	var sent []string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		mac := hmac.New(sha256.New, []byte("SECx"))
		mac.Write([]byte(q.Get("timestamp") + "\nSECx"))
		if q.Get("access_token") != "good" || q.Get("sign") != base64.StdEncoding.EncodeToString(mac.Sum(nil)) {
			// DingTalk reports failures with a 200.
			_, _ = w.Write([]byte(`{"errcode":310000,"errmsg":"sign not match"}`))
			return
		}
		var body struct {
			Text struct {
				Content string `json:"content"`
			} `json:"text"`
			ActionCard struct {
				Text string `json:"text"`
				Btns []struct {
					ActionURL string `json:"actionURL"`
				} `json:"btns"`
			} `json:"actionCard"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.ActionCard.Text != "" && len(body.ActionCard.Btns) != 2 {
			t.Errorf("card buttons = %+v", body.ActionCard.Btns)
		}
		mu.Lock()
		sent = append(sent, body.Text.Content+body.ActionCard.Text)
		mu.Unlock()
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
	}))
	defer fake.Close()

	cred := func(hook string) integration.Credential {
		return integration.Credential{Provider: "dingtalk", Fields: map[string]string{"webhookUrl": hook, "secret": "SECx"}}
	}
	plugin := New(fake.Client())
	conformance.RunChat(t, conformance.Chat{
		Plugin:    plugin,
		Cred:      cred(fake.URL + "/robot/send?access_token=good"),
		BadCred:   cred(fake.URL + "/robot/send"),
		NoChannel: cred(""),
		Sent: func() []string {
			mu.Lock()
			defer mu.Unlock()
			return append([]string(nil), sent...)
		},
	})

	// A wrong token passes the address check but fails on send.
	if _, err := plugin.Chat.Send(t.Context(), cred(fake.URL+"/robot/send?access_token=bad"), integration.ChatMessage{Text: "x"}); err == nil || !strings.Contains(err.Error(), "310000") {
		t.Fatalf("errcode not reported: %v", err)
	}
}

func TestSigned(t *testing.T) {
	got, err := signed("https://oapi.dingtalk.com/robot/send?access_token=t", "SECx", time.UnixMilli(1700000000000))
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(got)
	mac := hmac.New(sha256.New, []byte("SECx"))
	mac.Write([]byte("1700000000000\nSECx"))
	if q := u.Query(); q.Get("access_token") != "t" || q.Get("timestamp") != "1700000000000" || q.Get("sign") != base64.StdEncoding.EncodeToString(mac.Sum(nil)) {
		t.Fatal(got)
	}
	if plain, _ := signed("https://x/robot/send?access_token=t", "", time.Now()); plain != "https://x/robot/send?access_token=t" {
		t.Fatal(plain)
	}
}
