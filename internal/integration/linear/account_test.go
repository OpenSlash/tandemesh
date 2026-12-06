package linear

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func TestCurrentAccount(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"data":{"viewer":{"id":"usr-1","name":"Alice","email":"a@x.test"}}}`))
	}))
	defer srv.Close()
	a := &Adapter{BaseURL: srv.URL, HTTPClient: srv.Client()}
	got, err := a.CurrentAccount(t.Context(), integration.Credential{AccessToken: "lin_oauth_tok"})
	if err != nil {
		t.Fatal(err)
	}
	if want := (integration.Account{ID: "usr-1", Login: "Alice", Email: "a@x.test"}); got != want {
		t.Fatalf("account = %+v, want %+v", got, want)
	}
}

func TestAuthorization(t *testing.T) {
	for token, want := range map[string]string{
		"lin_api_abc": "lin_api_abc",
		"oauth-token": "Bearer oauth-token",
	} {
		if got := authorization(token); got != want {
			t.Errorf("authorization(%q) = %q, want %q", token, got, want)
		}
	}
}
