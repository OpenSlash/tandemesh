package agent

import (
	"encoding/json"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

// An isolated agent never holds the user's login. It sends its model requests
// to relayHost, which the sandbox passes to a socket of agentd's; agentd adds
// the login and sends them on.
const relayHost = "model.isolated.internal"

var codexCalls = map[string]string{
	"/responses":         http.MethodPost,
	"/responses/compact": http.MethodPost,
	"/models":            http.MethodGet,
}

// model is where an agent's model is and how to sign in to it.
type model struct {
	base  *url.URL
	query map[string]string
	// calls are the only ones passed on: with the same login, a command inside
	// could otherwise read the account's files or change its settings.
	calls map[string]string
	// login is the headers that sign a request in.
	login http.Header
}

// relay serves the model on a socket until stop is called.
func (m *model) relay() (socket string, stop func(), err error) {
	ln, socket, gone, err := listenPrivately()
	if err != nil {
		return "", nil, err
	}
	srv := &http.Server{Handler: m.handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(ln) }() // ends with an error when closed
	return socket, func() {
		_ = srv.Close()
		gone()
	}, nil
}

func (m *model) handler() http.Handler {
	proxy := &httputil.ReverseProxy{
		Rewrite: func(p *httputil.ProxyRequest) {
			base := *m.base
			if base.Path == "" {
				base.Path = "/" // or JoinPath leaves the slash out
			}
			p.Out.URL = base.JoinPath(p.In.URL.Path)
			query := p.In.URL.Query()
			for name, value := range m.query {
				query.Set(name, value)
			}
			p.Out.URL.RawQuery = query.Encode()
			p.Out.Host = ""
		},
		ModifyResponse: func(r *http.Response) error {
			r.Header.Del("Set-Cookie")
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			http.Error(w, "cannot reach the model: "+err.Error(), http.StatusBadGateway)
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if method, ok := m.calls[r.URL.Path]; !ok || method != r.Method {
			http.Error(w, "isolated runs may only ask the model", http.StatusForbidden)
			return
		}
		for _, name := range []string{"Authorization", "X-Api-Key", "Cookie", "Connection"} {
			r.Header.Del(name)
		}
		for name, values := range m.login {
			r.Header[name] = values
		}
		proxy.ServeHTTP(w, r)
	})
}

// codexAuth is what `codex login` saved.
type codexAuth struct {
	Mode   string `json:"auth_mode"`
	Key    string `json:"OPENAI_API_KEY"`
	Tokens struct {
		Access string `json:"access_token"`
	} `json:"tokens"`
}

func readCodexAuth() (auth codexAuth) {
	// Unreadable counts as not signed in.
	raw, _ := os.ReadFile(filepath.Join(codexDir(), "auth.json"))
	_ = json.Unmarshal(raw, &auth)
	return auth
}
