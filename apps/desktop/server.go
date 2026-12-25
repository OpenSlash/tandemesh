package main

import (
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"os"
	"path"
	"strings"
)

type desktopServer struct {
	listener net.Listener
	server   *http.Server
}

// startDesktopServer serves the built web UI and proxies API traffic to the
// local plane. It keeps the browser-facing origin same-origin, so the existing
// relative /api, /auth and /ws URLs keep working. /desktop/ goes to the
// shell itself (updates). Until boot has the plane ready, it serves the
// startup page; a nil boot is ready.
func startDesktopServer(addr string, rt *planeRuntime, boot *startup, webFS fs.FS, desktop http.Handler) (*desktopServer, string, error) {
	// The target is read per request, so moving the plane needs no restart.
	proxy := &httputil.ReverseProxy{Director: func(req *http.Request) {
		target, host, auth, remote := rt.current()
		if target == nil {
			return
		}
		req.URL.Scheme = target.Scheme
		req.URL.Host = target.Host
		req.URL.Path = strings.TrimRight(target.Path, "/") + req.URL.Path
		if remote {
			// A remote plane usually sits behind a TLS proxy routing on Host.
			req.Host = host
		}
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
	}}
	files := http.FileServer(http.FS(webFS))
	var handler http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/desktop/"):
			desktop.ServeHTTP(w, r)
			return
		case strings.HasPrefix(r.URL.Path, "/api/"), r.URL.Path == "/auth/me", strings.HasPrefix(r.URL.Path, "/ws"):
			rt.awaitTailnet(r.Context())
			proxy.ServeHTTP(w, r)
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name != "" {
			if info, err := fs.Stat(webFS, name); err == nil && !info.IsDir() {
				files.ServeHTTP(w, r)
				return
			}
		}
		index, err := fs.ReadFile(webFS, "index.html")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(index)
	})
	if boot != nil {
		handler = boot.until(handler)
	}
	handler = ownPagesOnly(handler)

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, "", err
	}
	server := &http.Server{Handler: handler}
	go func() {
		if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
			log.Printf("desktop web server: %v", err)
		}
	}()
	return &desktopServer{listener: listener, server: server}, "http://" + listener.Addr().String(), nil
}

// ownPagesOnly refuses requests other pages make. The proxy signs in whatever
// reaches it, and any page open on this computer can reach a loopback port:
// a browser lets it open sockets and send simple POSTs to another origin.
func ownPagesOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		// Another name means a page had its own name point here.
		ip := net.ParseIP(host)
		local := host == "localhost" || (ip != nil && ip.IsLoopback())
		if origin := r.Header.Get("Origin"); !local || (origin != "" && origin != "http://"+r.Host) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// desktopAddr keeps the console on one port across launches: the UI keeps its theme,
// language and session in localStorage, which is per origin, so a new port each
// launch would start it from defaults every time.
func desktopAddr(dataDir string) (string, error) {
	if port := os.Getenv("TANDEMESH_DESKTOP_PORT"); port != "" {
		return "127.0.0.1:" + port, nil
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return "", fmt.Errorf("create data dir: %w", err)
	}
	port, err := stablePort(dataDir, "desktop.port", 56058)
	if err != nil {
		return "", fmt.Errorf("stable desktop port: %w", err)
	}
	return fmt.Sprintf("127.0.0.1:%d", port), nil
}
