package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/OpenSlash/tandemesh/internal/api"
	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/store"
)

// previewSetup runs a plane, a machine's job loop and a dev server, and
// returns a function that opens a preview of the server's port.
func previewSetup(t *testing.T, dev http.Handler) (open func(path string) (string, *http.Client), devServer *httptest.Server) {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	path := filepath.Join(t.TempDir(), "plane.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	srv := api.New(config.Config{User: "alice", DBPath: path, JoinToken: "join", Listen: "127.0.0.1:0"}, st, nil, hub.New(), nil, nil, log)
	plane := httptest.NewServer(srv.Router())
	t.Cleanup(plane.Close)

	host := &runtimeHost{log: log}
	client := newPlaneClient(plane.URL, "", time.Minute)
	reg, err := register(client, plane.URL, "join", "dev", nil, host, 1, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	setMachineToken(client, reg.Token)
	if err := st.CreateConversation(t.Context(), &domain.Conversation{ID: "conv", WorkspaceID: "ws_default", MachineID: reg.ID, CWD: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	host.previews = newPreviews(client, plane.URL, log)
	ctx, stop := context.WithCancel(t.Context())
	t.Cleanup(stop)
	go machineJobLoop(ctx, client, plane.URL, reg.ID, host, nil, func() {}, log)

	devServer = httptest.NewServer(dev)
	t.Cleanup(devServer.Close)
	port := devServer.Listener.Addr().(*net.TCPAddr).Port
	return func(path string) (string, *http.Client) {
		t.Helper()
		resp, err := http.Post(plane.URL+"/api/v1/conversations/conv/previews", "application/json", strings.NewReader(fmt.Sprintf(`{"port":%d,"path":%q}`, port, path)))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var opened struct {
			ListenPort int
			Path       string
		}
		if err := json.NewDecoder(resp.Body).Decode(&opened); err != nil || resp.StatusCode != http.StatusCreated {
			t.Fatalf("open preview: %s %v", resp.Status, err)
		}
		jar, err := cookiejar.New(nil)
		if err != nil {
			t.Fatal(err)
		}
		// Cookies of the control panel, which shares the host.
		base := fmt.Sprintf("http://127.0.0.1:%d", opened.ListenPort)
		u, err := url.Parse(base)
		if err != nil {
			t.Fatal(err)
		}
		jar.SetCookies(u, []*http.Cookie{{Name: "tandemesh_local_token", Value: "secret"}, {Name: "theirs", Value: "1"}})
		return base + opened.Path, &http.Client{Jar: jar, Timeout: 10 * time.Second}
	}, devServer
}

func TestPreviewCarriesADevServer(t *testing.T) {
	seen := make(chan *http.Request, 1)
	open, dev := previewSetup(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/app":
			seen <- r.Clone(context.Background())
			w.Header().Set("X-Frame-Options", "DENY")
			w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'")
			w.Header().Add("Set-Cookie", "tandemesh_local_token=forged; Path=/")
			w.Header().Add("Set-Cookie", "mine=2; Path=/")
			_, _ = io.WriteString(w, "hello from dev")
		case "/page":
			_, _ = io.WriteString(w, "<!doctype html><base href=\"https://cdn.example/\"><p>hi")
		case "/moved":
			http.Redirect(w, r, "http://"+r.Host+"/app?x=1", http.StatusFound)
		case "/big":
			_, _ = w.Write(bytes.Repeat([]byte("x"), 5<<20))
		}
	}))
	address, client := open("/moved")
	resp, err := client.Get(address)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "hello from dev" || resp.Request.URL.RawQuery != "x=1" || strings.Contains(address, resp.Request.URL.Host+"/app") {
		t.Fatalf("got %q from %s", body, resp.Request.URL)
	}
	r := <-seen
	if want := "localhost:" + dev.URL[strings.LastIndex(dev.URL, ":")+1:]; r.Host != want {
		t.Fatalf("host = %q, want %q", r.Host, want)
	}
	if got := r.Header.Get("Cookie"); got != "theirs=1" {
		t.Fatalf("the dev server saw the cookies %q", got)
	}
	if got := resp.Header.Values("Set-Cookie"); len(got) != 1 || !strings.HasPrefix(got[0], "mine=") {
		t.Fatalf("set cookies %q", got)
	}
	if resp.Header.Get("X-Frame-Options") != "" || resp.Header.Get("Content-Security-Policy") != "default-src 'self'" {
		t.Fatalf("framing is refused: %v", resp.Header)
	}

	base := "http://" + resp.Request.URL.Host
	page, err := client.Get(base + "/page")
	if err != nil {
		t.Fatal(err)
	}
	defer page.Body.Close()
	body, _ = io.ReadAll(page.Body)
	_, script, _ := strings.Cut(string(body), ` src="`)
	script, _, _ = strings.Cut(script, `"`)
	if !strings.HasPrefix(script, "//"+resp.Request.URL.Host+"/") {
		t.Fatalf("the page came as %q", body)
	}
	pick, err := client.Get("http:" + script)
	if err != nil {
		t.Fatal(err)
	}
	defer pick.Body.Close()
	if pick.StatusCode != http.StatusOK {
		t.Fatalf("the script to pick elements: %d", pick.StatusCode)
	}

	// More at once than connections wait, and larger than a socket frame.
	sizes := make(chan int, 20)
	for range cap(sizes) {
		go func() {
			resp, err := client.Get(base + "/big")
			if err != nil {
				t.Error(err)
				sizes <- 0
				return
			}
			defer resp.Body.Close()
			n, _ := io.Copy(io.Discard, resp.Body)
			sizes <- int(n)
		}()
	}
	for range cap(sizes) {
		if n := <-sizes; n != 5<<20 {
			t.Fatalf("read %d bytes", n)
		}
	}

	dev.Close()
	resp, err = client.Get(base + "/app")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if body, _ := io.ReadAll(resp.Body); resp.StatusCode != http.StatusBadGateway || !strings.Contains(string(body), "Nothing answers on port") {
		t.Fatalf("stopped server: %d %s", resp.StatusCode, body)
	}
}

func TestPreviewCarriesSockets(t *testing.T) {
	origin := make(chan string, 1)
	open, dev := previewSetup(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/hmr" {
			return
		}
		origin <- r.Header.Get("Origin")
		// The library's own check, as dev servers do: Origin must match Host.
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer ws.CloseNow() //nolint:errcheck // test
		kind, data, err := ws.Read(r.Context())
		if err == nil {
			_ = ws.Write(r.Context(), kind, append([]byte("echo "), data...))
		}
	}))
	address, client := open("")
	resp, err := client.Get(address)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	page := "http://" + resp.Request.URL.Host
	hc := *client
	hc.Timeout = 0
	ws, _, err := websocket.Dial(t.Context(), page+"/hmr", &websocket.DialOptions{HTTPClient: &hc, HTTPHeader: http.Header{"Origin": {page}}})
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow() //nolint:errcheck // test
	if err := ws.Write(t.Context(), websocket.MessageText, []byte("hi")); err != nil {
		t.Fatal(err)
	}
	if _, data, err := ws.Read(t.Context()); err != nil || string(data) != "echo hi" {
		t.Fatalf("got %q, %v", data, err)
	}
	if got := <-origin; got != strings.Replace(dev.URL, "127.0.0.1", "localhost", 1) {
		t.Fatalf("origin = %q", got)
	}
}

func TestPreviewOfAClosedPortIsRefused(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	p := newPreviews(http.DefaultClient, "http://127.0.0.1:1", slog.New(slog.NewTextHandler(io.Discard, nil)))
	payload, _ := json.Marshal(domain.PreviewOpenRequest{ID: "prv_x", Port: port})
	if err := p.start(t.Context(), payload); err == nil || !strings.Contains(err.Error(), "nothing answers") {
		t.Fatalf("got %v", err)
	}
}
