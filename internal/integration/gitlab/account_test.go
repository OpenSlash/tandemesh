package gitlab

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func TestCurrentAccount(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v4/user" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":7,"username":"alice","email":"a@x.test"}`))
	}))
	defer srv.Close()
	a := &Adapter{BaseURL: srv.URL, HTTPClient: srv.Client()}
	got, err := a.CurrentAccount(t.Context(), integration.Credential{AccessToken: "tok", BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	if want := (integration.Account{ID: "7", Login: "alice", Email: "a@x.test"}); got != want {
		t.Fatalf("account = %+v, want %+v", got, want)
	}
}
