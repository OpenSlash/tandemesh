package api

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/coder/websocket"
)

func previewServer(t *testing.T) *Server {
	t.Helper()
	srv := &Server{cfg: config.Config{Listen: "127.0.0.1:0"}, previews: newPreviewHub(), log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	t.Cleanup(func() {
		for id := range srv.previews.open {
			srv.previews.close(id)
		}
	})
	return srv
}

// servePreview stands in for the machine: it joins the preview's sockets to
// a local handler.
func servePreview(t *testing.T, srv *Server, dev http.Handler) (*preview, *httptest.Server) {
	t.Helper()
	backend := httptest.NewServer(dev)
	t.Cleanup(backend.Close)
	u, err := url.Parse(backend.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}
	p, err := srv.previewFor(previewSource{workspaceID: "ws", machineID: "m"}, port)
	if err != nil {
		t.Fatal(err)
	}
	return p, backend
}

func noRedirects(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{Jar: jar, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func previewGet(t *testing.T, c *http.Client, address string) *http.Response {
	t.Helper()
	resp, err := c.Get(address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func TestPreviewOpensOnlyWithItsTicketOnce(t *testing.T) {
	srv := previewServer(t)
	p, _ := servePreview(t, srv, http.NotFoundHandler())
	base := "http://127.0.0.1:" + strconv.Itoa(p.listenPort)
	if resp := previewGet(t, noRedirects(t), base+"/"); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("without a ticket: %d", resp.StatusCode)
	}
	link := base + "//evil.example/a?x=1&" + previewTicketParam + "=" + p.ticket(time.Now())
	resp := previewGet(t, noRedirects(t), link)
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/evil.example/a?x=1" {
		t.Fatalf("with a ticket: %d to %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	if resp := previewGet(t, noRedirects(t), link); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("a used ticket: %d", resp.StatusCode)
	}
	expired := p.ticket(time.Now().Add(-2 * previewTicketTTL))
	if p.redeem(expired, time.Now()) {
		t.Fatal("an expired ticket was accepted")
	}
}

func TestPreviewPagesMayNotUseThePlane(t *testing.T) {
	srv := previewServer(t)
	p, _ := servePreview(t, srv, http.NotFoundHandler())
	page := "http://127.0.0.1:" + strconv.Itoa(p.listenPort)
	h := srv.refusePreviewPages(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	check := func(when, origin string, want int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/runs", nil)
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s: %d, want %d", when, rec.Code, want)
		}
	}
	check("the panel", "http://127.0.0.1:1", http.StatusNoContent)
	check("no browser", "", http.StatusNoContent)
	check("the page", page, http.StatusForbidden)
	srv.previews.close(p.id)
	check("the page, after its preview closed", page, http.StatusForbidden)
}

func TestIdlePreviewsClose(t *testing.T) {
	srv := previewServer(t)
	p, _ := servePreview(t, srv, http.NotFoundHandler())
	srv.previews.closeIdle(time.Now().Add(previewIdle - time.Minute))
	if srv.previews.get(p.id) == nil {
		t.Fatal("closed too early")
	}
	p.mu.Lock()
	p.active = 1
	p.mu.Unlock()
	srv.previews.closeIdle(time.Now().Add(2 * previewIdle))
	if srv.previews.get(p.id) == nil {
		t.Fatal("closed while a page is connected")
	}
	p.mu.Lock()
	p.active = 0
	p.mu.Unlock()
	srv.previews.closeIdle(time.Now().Add(2 * previewIdle))
	if srv.previews.get(p.id) != nil {
		t.Fatal("still open")
	}
}

func TestPreviewIsReusedAndLimited(t *testing.T) {
	srv := previewServer(t)
	src := previewSource{workspaceID: "ws", machineID: "m"}
	first, err := srv.previewFor(src, 3000)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := srv.previewFor(src, 3000); err != nil || again != first {
		t.Fatalf("asked again: %v %v", again, err)
	}
	if other, err := srv.previewFor(previewSource{workspaceID: "ws2", machineID: "m"}, 3000); err != nil || other == first {
		t.Fatalf("another workspace shares it: %v", err)
	}
	for port := 4000; err == nil; port++ {
		_, err = srv.previewFor(src, port)
	}
	if len(srv.previews.open) != maxPreviews {
		t.Fatalf("%d open, %v", len(srv.previews.open), err)
	}
}

func TestPreviewSocketIsForItsMachine(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	token := testMachineToken(t, st, "m1")
	resp, _ := doJSON(t, http.MethodGet, ts.URL+"/api/v1/agentd/previews/prv_unknown/ws", nil, token)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("got %d", resp.StatusCode)
	}
	if _, _, err := websocket.Dial(t.Context(), ts.URL+"/api/v1/agentd/previews/prv_unknown/ws", nil); err == nil {
		t.Fatal("connected without a machine token")
	}
}

func TestPreviewRequests(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	for _, m := range []*domain.Machine{{ID: "off", Status: "offline"}, {ID: "quiet", Status: "online", Labels: []string{TerminalOffLabel}}} {
		if err := st.UpsertMachine(t.Context(), m); err != nil {
			t.Fatal(err)
		}
		if err := st.CreateConversation(t.Context(), &domain.Conversation{ID: "on_" + m.ID, WorkspaceID: "ws_default", MachineID: m.ID, CWD: "/w"}); err != nil {
			t.Fatal(err)
		}
	}
	for _, tt := range []struct {
		name, id, body string
		want           int
	}{
		{"no port", "on_quiet", `{}`, http.StatusBadRequest},
		{"a port too high", "on_quiet", `{"port":70000}`, http.StatusBadRequest},
		{"another host", "on_quiet", `{"port":3000,"path":"//evil.example/"}`, http.StatusBadRequest},
		{"unknown conversation", "nope", `{"port":3000}`, http.StatusNotFound},
		{"offline machine", "on_off", `{"port":3000}`, http.StatusConflict},
		{"owner refuses remote shells", "on_quiet", `{"port":3000}`, http.StatusForbidden},
	} {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := http.Post(ts.URL+"/api/v1/conversations/"+tt.id+"/previews", "application/json", strings.NewReader(tt.body))
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != tt.want {
				t.Fatalf("got %d, want %d", resp.StatusCode, tt.want)
			}
		})
	}
}

func TestPreviewPagesGetThePickScript(t *testing.T) {
	const page = "<!doctype html><title>x</title><body>hi</body>"
	for _, tt := range []struct {
		name, contentType, encoding, body string
		want                              bool
	}{
		{"a page", "text/html; charset=utf-8", "", page, true},
		{"part of a page", "text/html", "", "<li>one</li>", false},
		{"a script", "text/javascript", "", "let a = '<html>'", false},
		{"a page it cannot read", "text/html", "br", page, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			resp := &http.Response{StatusCode: http.StatusOK, Request: httptest.NewRequest(http.MethodGet, "/", nil),
				Header: http.Header{"Content-Type": {tt.contentType}, "Content-Length": {strconv.Itoa(len(tt.body))}}, Body: io.NopCloser(strings.NewReader(tt.body))}
			if tt.encoding != "" {
				resp.Header.Set("Content-Encoding", tt.encoding)
			}
			addPickScript(resp)
			got, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(string(got), tt.body) || strings.Contains(string(got), previewPickPath) != tt.want {
				t.Fatalf("got %q", got)
			}
			if tt.want && resp.Header.Get("Content-Length") != "" {
				t.Fatal("the old length was kept")
			}
		})
	}
}

func TestPickScriptWaitsForNoPage(t *testing.T) {
	in, out := io.Pipe()
	resp := &http.Response{StatusCode: http.StatusOK, Request: httptest.NewRequest(http.MethodGet, "/", nil), Header: http.Header{"Content-Type": {"text/html"}}, Body: in}
	addPickScript(resp)
	go func() { _, _ = out.Write([]byte("<!doctype html>first")) }() // the page goes on after this
	b := make([]byte, 64)
	if n, err := resp.Body.Read(b); err != nil || string(b[:n]) != "<!doctype html>first" {
		t.Fatalf("got %q, %v", b[:n], err)
	}
	_ = out.Close()
	if rest, err := io.ReadAll(resp.Body); err != nil || !strings.Contains(string(rest), previewPickPath) {
		t.Fatalf("ended with %q, %v", rest, err)
	}
}

func TestPagePolicyAllowsThePickScript(t *testing.T) {
	for _, tt := range []struct{ name, policy, want string }{
		{"no rule on scripts", "img-src 'self'", "img-src 'self'"},
		{"own files allowed", "script-src 'self'; img-src *", "script-src 'self'; img-src *"},
		{"its nonce", "script-src 'nonce-n' 'strict-dynamic'", "script-src 'nonce-n' 'strict-dynamic'"},
		{"nothing allowed", "script-src 'none'; img-src *", "script-src 'nonce-n'; img-src *"},
		{"hashes", "script-src 'sha256-a' 'strict-dynamic'", "script-src 'sha256-a' 'strict-dynamic' 'nonce-n'"},
		{"inline scripts go on working", "script-src 'unsafe-inline'", "script-src 'unsafe-inline' 'self'"},
		{"only scripts are widened", "default-src 'none'", "default-src 'none'; script-src 'nonce-n'"},
		{"files have a rule of their own", "script-src 'self'; script-src-elem https://cdn.example", "script-src 'self'; script-src-elem https://cdn.example 'nonce-n'"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := allowPickScript(tt.policy, "n"); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPickScriptIgnoresThePagesBase(t *testing.T) {
	srv := previewServer(t)
	p, _ := servePreview(t, srv, http.NotFoundHandler())
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r = r.WithContext(context.WithValue(r.Context(), previewHostKey{}, "plane.example:"+strconv.Itoa(p.listenPort)))
	resp := &http.Response{StatusCode: http.StatusOK, Request: r, Header: http.Header{"Content-Type": {"text/html"}},
		Body: io.NopCloser(strings.NewReader(`<!doctype html><base href="https://cdn.example/">`))}
	addPickScript(resp)
	got, err := io.ReadAll(resp.Body)
	if want := `src="//plane.example:` + strconv.Itoa(p.listenPort) + previewPickPath + `"`; err != nil || !strings.Contains(string(got), want) {
		t.Fatalf("got %q, %v, want %s", got, err, want)
	}
}

func TestPickScriptIsServedInsideThePreviewOnly(t *testing.T) {
	srv := previewServer(t)
	p, _ := servePreview(t, srv, http.NotFoundHandler())
	base := "http://127.0.0.1:" + strconv.Itoa(p.listenPort)
	c := noRedirects(t)
	if resp := previewGet(t, c, base+previewPickPath); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("without a ticket: %d", resp.StatusCode)
	}
	previewGet(t, c, base+"/?"+previewTicketParam+"="+p.ticket(time.Now()))
	if resp := previewGet(t, c, base+previewPickPath); resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/javascript") {
		t.Fatalf("inside: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
}
