package agent

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// throughRelay sends a request through a relay to a stand-in for the model.
func throughRelay(t *testing.T, base string, calls map[string]string, method, path, body string) (int, string, *http.Request) {
	t.Helper()
	var seen *http.Request
	model1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, _ := io.ReadAll(r.Body)
		seen = r
		w.Header().Set("Set-Cookie", "session=1")
		_, _ = w.Write(got)
	}))
	defer model1.Close()
	site, _ := url.Parse(model1.URL + base)
	m := &model{base: site, calls: calls, query: map[string]string{"api-version": "2"}, login: func(context.Context) (http.Header, error) {
		return http.Header{"Authorization": {"Bearer real"}}, nil
	}}
	socket, stop, err := m.relay()
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	client := &http.Client{Transport: &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) {
		return net.Dial("unix", socket)
	}}}
	req, _ := http.NewRequest(method, "http://"+relayHost+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer agent")
	req.Header.Set("X-Api-Key", "agent")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.Header.Get("Set-Cookie") != "" {
		t.Error("a cookie came through")
	}
	got, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(got), seen
}

func TestRelaySignsModelRequestsIn(t *testing.T) {
	status, body, seen := throughRelay(t, "/v1", codexCalls, http.MethodPost, "/responses?a=1", "hello")
	if status != http.StatusOK || body != "hello" {
		t.Fatalf("%d %q", status, body)
	}
	if seen.URL.String() != "/v1/responses?a=1&api-version=2" || seen.Header.Get("Authorization") != "Bearer real" || seen.Header.Get("X-Api-Key") != "" {
		t.Fatalf("sent %s", seen.URL)
	}
}

func TestRelayTakesAnAddressWithoutAPath(t *testing.T) {
	status, body, seen := throughRelay(t, "", claudeCalls, http.MethodPost, "/v1/messages?beta=true", "hello")
	if status != http.StatusOK || body != "hello" || seen.URL.Path != "/v1/messages" {
		t.Fatalf("%d %q", status, body)
	}
}

func TestRelayPassesNothingElse(t *testing.T) {
	for _, c := range []struct {
		calls        map[string]string
		method, path string
	}{
		{codexCalls, http.MethodGet, "/files"}, {codexCalls, http.MethodGet, "/responses/resp_1"}, {codexCalls, http.MethodDelete, "/models"},
		{codexCalls, http.MethodPost, "/responses/../files"}, {codexCalls, http.MethodPost, "//responses"}, {codexCalls, http.MethodPost, "/v1/messages"},
		{claudeCalls, http.MethodPost, "/v1/files"}, {claudeCalls, http.MethodPost, "/v1/messages/batches"}, {claudeCalls, http.MethodGet, "/v1/messages"},
		{claudeCalls, http.MethodGet, "/v1/organizations/api_keys"}, {claudeCalls, http.MethodPost, "/responses"},
	} {
		if status, _, seen := throughRelay(t, "/v1", c.calls, c.method, c.path, ""); status != http.StatusForbidden || seen != nil {
			t.Errorf("%s %s = %d", c.method, c.path, status)
		}
	}
}

func TestChatGPTLoginIsRenewedInTime(t *testing.T) {
	fresh := token("new", time.Hour)
	for name, c := range map[string]struct {
		left  time.Duration
		renew bool // whether Codex can
		want  string
	}{
		"still good":              {time.Hour, false, "old"},
		"about to end":            {time.Minute, true, "new"},
		"about to end, no answer": {time.Minute, false, "old"},
		"ended":                   {-time.Minute, true, "new"},
		"ended, no answer":        {-time.Minute, false, ""},
	} {
		t.Run(name, func(t *testing.T) {
			old := token("old", c.left)
			codexFiles(t, "", chatgptAuth(old))
			l := &chatgptLogin{renew: func(context.Context) error {
				if !c.renew {
					return errors.New("offline")
				}
				return os.WriteFile(filepath.Join(codexDir(), "auth.json"), []byte(chatgptAuth(fresh)), 0o600)
			}}
			got, err := l.headers(t.Context())
			want := map[string]string{"old": "Bearer " + old, "new": "Bearer " + fresh}[c.want]
			if got.Get("Authorization") != want || (err != nil) != (c.want == "") {
				t.Fatalf("err = %v", err)
			}
			if err == nil && got.Get("ChatGPT-Account-ID") != "acc" {
				t.Fatal("no account")
			}
		})
	}
}

func TestCodexIsAskedToRenewItsLogin(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell")
	}
	for reply, ok := range map[string]bool{
		`{"id":2,"result":{"account":null}}`:        true,
		`{"id":2,"error":{"message":"signed out"}}`: false,
		``: false,
	} {
		script := `read a; echo '{"id":1,"result":{}}'; read b; read c; case "$c" in *'"refreshToken":true'*) echo '` + reply + `';; esac`
		if err := renewCodexLogin("/bin/sh", "-c", script)(t.Context()); (err == nil) != ok {
			t.Errorf("%s: %v", reply, err)
		}
	}
}
