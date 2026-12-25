package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestRegisterWithAPlaneThatDoesNotKnowSignIn(t *testing.T) {
	calls := 0
	plane := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "signedIn") {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"code":"E_BODY","message":"json: unknown field \"signedIn\""}}`)
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"id":"mch_1"}`)
	}))
	defer plane.Close()

	no := false
	host := &runtimeHost{details: []domain.RuntimeStatus{{ID: "codex", Status: domain.RuntimeReady, SignedIn: &no}}}
	m, err := register(plane.Client(), plane.URL, "t", "box", nil, host, 1, nil, nil, nil)
	if err != nil || m.ID != "mch_1" || calls != 2 {
		t.Fatalf("machine %+v, err %v, calls %d", m, err, calls)
	}
	if host.details[0].SignedIn == nil {
		t.Fatal("the detection result itself was changed")
	}
}

func TestRegisterWithAPlaneThatDoesNotKnowIsolation(t *testing.T) {
	var last string
	plane := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		last = string(body)
		for _, field := range []string{"signedIn", "canIsolate", "isolationError", "models", "defaultModel"} {
			if strings.Contains(last, field) {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, `{"error":{"code":"E_BODY","message":"json: unknown field \"`+field+`\""}}`)
				return
			}
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"id":"mch_1"}`)
	}))
	defer plane.Close()

	no := false
	host := &runtimeHost{details: []domain.RuntimeStatus{{ID: "codex", SignedIn: &no, CanIsolate: &no, IsolationError: "x",
		Models: []domain.RuntimeModel{{ID: "large"}}, DefaultModel: "large"}}}
	if m, err := register(plane.Client(), plane.URL, "t", "box", nil, host, 1, nil, nil, nil); err != nil || m.ID != "mch_1" {
		t.Fatalf("machine %+v, err %v, last body %s", m, err, last)
	}
}
