package jira

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func TestCurrentAccount(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/api/3/myself" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"accountId":"acc-1","displayName":"Alice","emailAddress":"a@x.test"}`))
	}))
	defer srv.Close()
	a := &Adapter{HTTPClient: srv.Client()}
	got, err := a.CurrentAccount(t.Context(), integration.Credential{AccessToken: "tok", BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	if want := (integration.Account{ID: "acc-1", Login: "Alice", Email: "a@x.test"}); got != want {
		t.Fatalf("account = %+v, want %+v", got, want)
	}
}
