package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestParseInvitation(t *testing.T) {
	for link, want := range map[string]string{
		"https://plane.example.com/join#tmi_a":        "https://plane.example.com",
		" https://example.com/tandemesh/join#tmi_a\n": "https://example.com/tandemesh",
		"http://box.tail1234.ts.net/join#tmi_a":       "http://box.tail1234.ts.net",
		"http://100.100.1.2/join#tmi_a":               "http://100.100.1.2",
		"http://192.168.1.4:8080/join#tmi_a":          "http://192.168.1.4:8080",
		// Refused: the invitation would cross the internet in the clear.
		"http://plane.example.com/join#tmi_a": "",
		"http://8.8.8.8/join#tmi_a":           "",
		"https://plane.example.com/join":      "",
		"https://plane.example.com/#tmi_a":    "",
		"https://a:b@example.com/join#tmi_a":  "",
		"file:///join#tmi_a":                  "",
		"tmi_a":                               "",
	} {
		plane, secret, err := parseInvitation(link)
		if (err == nil) != (want != "") || plane != want || (err == nil && secret != "tmi_a") {
			t.Errorf("%q = %q, %q, %v", link, plane, secret, err)
		}
	}
}

func TestSharedSkipsTheProxyForPrivateAddresses(t *testing.T) {
	proxy, _ := url.Parse("http://127.0.0.1:7890")
	pick := directToPrivate(func(*http.Request) (*url.URL, error) { return proxy, nil })
	for address, proxied := range map[string]bool{
		"http://box.tail1234.ts.net/": false,
		"http://100.100.1.2/":         false,
		"http://192.168.1.4:8080/":    false,
		"https://plane.example.com/":  true,
	} {
		got, err := pick(httptest.NewRequest("GET", address, nil))
		if err != nil || (got != nil) != proxied {
			t.Errorf("%s through proxy = %v, %v", address, got != nil, err)
		}
	}
}

// sharingPlane answers the guest routes the way a plane does, and records
// every path it is asked for.
func sharingPlane(t *testing.T, asked *[]string) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*asked = append(*asked, r.URL.RequestURI())
		switch {
		case r.URL.Path == "/api/v1/guest/join":
			_, _ = w.Write([]byte(`{"token":"tmg_secret","session":{"workspaceName":"Acme","role":"viewer","expiresAt":"2030-01-01T00:00:00Z"}}`))
		case r.Header.Get("Authorization") != "Bearer tmg_secret":
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"code":"E_GUEST_TOKEN","message":"this access has ended"}}`))
		case r.URL.Path == "/api/v1/guest/tasks/page":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<script>alert(1)</script>`))
		case r.URL.Path == "/api/v1/guest/tasks/moved":
			http.Redirect(w, r, "/elsewhere", http.StatusFound)
		default:
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`{"items":[]}`))
		}
	}))
	t.Cleanup(ts.Close)
	return ts
}

func askShared(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("X-Tandemesh-Desktop", "1")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func joinShared(t *testing.T, h http.Handler, plane string) string {
	t.Helper()
	rec := askShared(t, h, "POST", "/desktop/shared", `{"link":"`+plane+`/join#tmi_x"}`)
	var item sharedWorkspace
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &item) != nil || item.WorkspaceName != "Acme" {
		t.Fatalf("join: %d %s", rec.Code, rec.Body)
	}
	return item.ID
}

func TestSharedCredentialStaysInTheDesktop(t *testing.T) {
	var asked []string
	dir := t.TempDir()
	h := newSharedWorkspaces(dir)
	plane := sharingPlane(t, &asked)
	joinShared(t, h, plane.URL)
	if list := askShared(t, h, "GET", "/desktop/shared", ""); !strings.Contains(list.Body.String(), "Acme") || strings.Contains(list.Body.String(), "tmg_") {
		t.Fatalf("list: %s", list.Body)
	}
	info, err := os.Stat(filepath.Join(dir, sharedFile))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("credential file mode %v", info.Mode().Perm())
	}
}

func TestSharedReadsOnlyGuestRoutes(t *testing.T) {
	var asked []string
	h := newSharedWorkspaces(t.TempDir())
	plane := sharingPlane(t, &asked)
	base := "/desktop/shared/" + joinShared(t, h, plane.URL) + "/api/"
	asked = nil
	if rec := askShared(t, h, "GET", base+"tasks?status=open", ""); rec.Code != 200 || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("read: %d %s", rec.Code, rec.Header())
	}
	for _, path := range []string{"../runs", "tasks/../../runs", "%2e%2e/runs", "tasks//x"} {
		if rec := askShared(t, h, "GET", base+path, ""); rec.Code != 404 {
			t.Errorf("%s = %d", path, rec.Code)
		}
	}
	if rec := askShared(t, h, "POST", base+"tasks", "{}"); rec.Code != 404 {
		t.Errorf("write = %d", rec.Code)
	}
	if len(asked) != 1 || asked[0] != "/api/v1/guest/tasks?status=open" {
		t.Errorf("the plane was asked for %v", asked)
	}
}

func TestSharedPassesOnlyGuestActions(t *testing.T) {
	var asked []string
	h := newSharedWorkspaces(t.TempDir())
	base := "/desktop/shared/" + joinShared(t, h, sharingPlane(t, &asked).URL) + "/api/"
	asked = nil
	for path, want := range map[string]int{
		"tasks/t1/runs": 200, "runs/r1/cancel": 200, "join": 404,
		"tasks/t1/conversations": 200, "conversations/c1/messages": 200, "conversations/c1/stop": 200, "conversations": 404, "conversations/c1": 404,
		 "tasks/../runs": 404, "tasks/t1/runs/x": 404, "runs/r1/diff": 404,
	} {
		if rec := askShared(t, h, "POST", base+path, `{"agentId":"a"}`); rec.Code != want {
			t.Errorf("%s = %d", path, rec.Code)
		}
	}
	if len(asked) != 5 {
		t.Errorf("the plane was asked for %v", asked)
	}
}

func TestSharedRefusesPagesAndRedirects(t *testing.T) {
	var asked []string
	h := newSharedWorkspaces(t.TempDir())
	plane := sharingPlane(t, &asked)
	base := "/desktop/shared/" + joinShared(t, h, plane.URL) + "/api/"
	for _, path := range []string{"tasks/page", "tasks/moved"} {
		if rec := askShared(t, h, "GET", base+path, ""); rec.Code != http.StatusBadGateway || strings.Contains(rec.Body.String(), "script") {
			t.Errorf("%s = %d %s", path, rec.Code, rec.Body)
		}
	}
	if strings.Contains(strings.Join(asked, " "), "elsewhere") {
		t.Error("followed a redirect")
	}
}

func TestLeavingForgetsTheCredential(t *testing.T) {
	var asked []string
	dir := t.TempDir()
	h := newSharedWorkspaces(dir)
	id := joinShared(t, h, sharingPlane(t, &asked).URL)
	if rec := askShared(t, h, "DELETE", "/desktop/shared/"+id, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("leave: %d", rec.Code)
	}
	raw, err := os.ReadFile(filepath.Join(dir, sharedFile))
	if err != nil || strings.Contains(string(raw), "tmg_") {
		t.Fatalf("after leaving: %s %v", raw, err)
	}
	if rec := askShared(t, h, "GET", "/desktop/shared/"+id+"/api/tasks", ""); rec.Code != 404 {
		t.Errorf("read after leaving = %d", rec.Code)
	}
}

func TestSharedNeedsTheDesktopHeader(t *testing.T) {
	rec := httptest.NewRecorder()
	newSharedWorkspaces(t.TempDir()).ServeHTTP(rec, httptest.NewRequest("GET", "/desktop/shared", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("without the header: %d", rec.Code)
	}
}
