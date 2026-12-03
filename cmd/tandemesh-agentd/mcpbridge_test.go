package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMCPBridgeRelaysOverStdio(t *testing.T) {
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		body, _ := io.ReadAll(r.Body)
		if !bytes.Contains(body, []byte(`"id"`)) {
			w.WriteHeader(http.StatusAccepted) // a notification
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{\n  \"jsonrpc\": \"2.0\",\n  \"id\": 1,\n  \"result\": {}\n}\n"))
	}))
	defer srv.Close()
	t.Setenv(mcpHeadersEnv, `{"Authorization":"Bearer ast_x"}`)
	in := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}` + "\n" + `{"jsonrpc":"2.0","method":"notifications/initialized"}` + "\n")
	var out, errs bytes.Buffer
	if code := runMCPBridge([]string{srv.URL}, in, &out, &errs); code != 0 {
		t.Fatalf("exit %d: %s", code, errs.String())
	}
	if out.String() != `{"jsonrpc":"2.0","id":1,"result":{}}`+"\n" || auth != "Bearer ast_x" {
		t.Fatalf("out = %q, auth = %q", out.String(), auth)
	}
}

func TestMCPBridgeAnswersRequestsWhenThePlaneIsDown(t *testing.T) {
	t.Setenv(mcpHeadersEnv, "")
	var out, errs bytes.Buffer
	runMCPBridge([]string{"http://127.0.0.1:1/api/v1/mcp"}, strings.NewReader(`{"jsonrpc":"2.0","id":7,"method":"tools/list"}`+"\n"), &out, &errs)
	if !strings.Contains(out.String(), `"id":7`) || !strings.Contains(out.String(), "plane unreachable") {
		t.Fatalf("out = %q", out.String())
	}
}
