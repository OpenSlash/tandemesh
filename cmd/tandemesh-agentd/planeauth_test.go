package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPlaneClientAuthorization(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("Authorization")
	}))
	defer srv.Close()

	tests := []struct {
		name  string
		plane string
		token string
		want  string
	}{
		{"plane host gets token", srv.URL, "secret", "Bearer secret"},
		{"other host never sees token", "http://plane.invalid:1", "secret", ""},
		{"no token configured", srv.URL, "", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got = ""
			resp, err := newPlaneClient(tc.plane, tc.token, 5*time.Second).Get(srv.URL)
			if err != nil {
				t.Fatalf("get: %v", err)
			}
			resp.Body.Close()
			if got != tc.want {
				t.Fatalf("Authorization = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPlaneClientMachineToken(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("X-Tandemesh-Machine-Token")
	}))
	defer srv.Close()

	client := newPlaneClient(srv.URL, "", 5*time.Second)
	get := func() string {
		t.Helper()
		got = ""
		resp, err := client.Get(srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return got
	}
	if h := get(); h != "" {
		t.Fatalf("before registration header = %q", h)
	}
	setMachineToken(client, "mtk_1")
	if h := get(); h != "mtk_1" {
		t.Fatalf("after registration header = %q", h)
	}
	other := newPlaneClient("http://plane.invalid:1", "", 5*time.Second)
	setMachineToken(other, "mtk_1")
	got = ""
	resp, err := other.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if got != "" {
		t.Fatalf("other host saw machine token %q", got)
	}
}
