package github

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func TestAddLabel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/repos/acme/api/issues/7/labels" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		var body struct {
			Labels []string `json:"labels"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if len(body.Labels) != 1 || body.Labels[0] != "bug" {
			t.Errorf("labels = %v", body.Labels)
		}
		_, _ = w.Write([]byte(`[{"name":"bug"}]`))
	}))
	defer srv.Close()
	a := &Adapter{BaseURL: srv.URL, HTTPClient: srv.Client()}
	err := a.AddLabel(t.Context(), domain.WorkRef{Instance: "acme/api", ID: "7"}, integration.Credential{AccessToken: "tok"}, "bug")
	if err != nil {
		t.Fatal(err)
	}
}
