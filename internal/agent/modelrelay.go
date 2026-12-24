package agent

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// An isolated agent never holds the user's login. It sends its model requests
// to relayHost, which the sandbox passes to a socket of agentd's; agentd adds
// the login and sends them on.
const relayHost = "model.isolated.internal"

// relayed are the only calls passed on: with the same login, a command inside
// could otherwise read the account's files or change its settings.
var relayed = map[string]string{
	"/responses":         http.MethodPost,
	"/responses/compact": http.MethodPost,
	"/models":            http.MethodGet,
}

// model is where an agent's model is and how to sign in to it.
type model struct {
	base  *url.URL
	query map[string]string
	// login returns the headers that sign a request in.
	login func(context.Context) (http.Header, error)
}

// relay serves the model on a socket until stop is called.
func (m *model) relay() (socket string, stop func(), err error) {
	dir, err := os.MkdirTemp("", "tdm-") // only this user may open it
	if err != nil {
		return "", nil, err
	}
	socket = filepath.Join(dir, "model")
	ln, err := net.Listen("unix", socket)
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", nil, err
	}
	srv := &http.Server{Handler: m.handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(ln) }() // ends with an error when closed
	return socket, func() {
		_ = srv.Close()
		_ = os.RemoveAll(dir)
	}, nil
}

func (m *model) handler() http.Handler {
	proxy := &httputil.ReverseProxy{
		Rewrite: func(p *httputil.ProxyRequest) {
			p.Out.URL = m.base.JoinPath(p.In.URL.Path)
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
		if method, ok := relayed[r.URL.Path]; !ok || method != r.Method {
			http.Error(w, "isolated runs may only ask the model", http.StatusForbidden)
			return
		}
		login, err := m.login(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}
		for _, name := range []string{"Authorization", "Cookie", "Connection"} {
			r.Header.Del(name)
		}
		for name, values := range login {
			r.Header[name] = values
		}
		proxy.ServeHTTP(w, r)
	})
}

// chatgptLogin signs in with the ChatGPT account Codex is signed in to. Codex
// keeps the login: it alone renews it, or the two would undo each other's.
type chatgptLogin struct {
	mu    sync.Mutex
	renew func(context.Context) error
}

func (l *chatgptLogin) headers(ctx context.Context) (http.Header, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	auth := readCodexAuth()
	if left := time.Until(tokenExpiry(auth.Tokens.Access)); left < 5*time.Minute {
		if err := l.renew(ctx); err != nil && left <= 0 {
			return nil, fmt.Errorf("the ChatGPT sign-in of Codex ran out and could not be renewed; sign in again: %w", err)
		}
		auth = readCodexAuth()
	}
	if auth.Tokens.Access == "" {
		return nil, errors.New("Codex is no longer signed in")
	}
	out := http.Header{}
	out.Set("Authorization", "Bearer "+auth.Tokens.Access)
	if auth.Tokens.Account != "" {
		out.Set("ChatGPT-Account-ID", auth.Tokens.Account)
	}
	return out, nil
}

// codexAuth is what `codex login` saved.
type codexAuth struct {
	Mode   string `json:"auth_mode"`
	Key    string `json:"OPENAI_API_KEY"`
	Tokens struct {
		Access  string `json:"access_token"`
		Account string `json:"account_id"`
	} `json:"tokens"`
}

func readCodexAuth() (auth codexAuth) {
	// Unreadable counts as not signed in.
	raw, _ := os.ReadFile(filepath.Join(codexDir(), "auth.json"))
	_ = json.Unmarshal(raw, &auth)
	return auth
}

// tokenExpiry returns when a token runs out; one that does not say is taken
// to last.
func tokenExpiry(token string) time.Time {
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if parts := strings.Split(token, "."); len(parts) == 3 {
		raw, _ := base64.RawURLEncoding.DecodeString(parts[1])
		_ = json.Unmarshal(raw, &claims)
	}
	if claims.Exp == 0 {
		return time.Now().Add(time.Hour)
	}
	return time.Unix(claims.Exp, 0)
}

// renewCodexLogin has Codex renew its own ChatGPT sign-in.
func renewCodexLogin(command string, args ...string) func(context.Context) error {
	return func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, command, append(args, "app-server")...)
		cmd.Env, cmd.WaitDelay = Environ(), time.Second
		stdin, err := cmd.StdinPipe()
		if err != nil {
			return err
		}
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			return err
		}
		if err := cmd.Start(); err != nil {
			return err
		}
		defer func() {
			cancel()
			_ = cmd.Wait() // stopped on purpose
		}()
		if _, err := fmt.Fprintln(stdin, `{"id":1,"method":"initialize","params":{"clientInfo":{"name":"tandemesh","version":"1"}}}
{"method":"initialized"}
{"id":2,"method":"account/read","params":{"refreshToken":true}}`); err != nil {
			return err
		}
		lines := bufio.NewScanner(stdout)
		lines.Buffer(nil, 1<<20)
		for lines.Scan() {
			var reply struct {
				ID    int `json:"id"`
				Error *struct {
					Message string `json:"message"`
				} `json:"error"`
			}
			if json.Unmarshal(lines.Bytes(), &reply) != nil || reply.ID == 0 {
				continue
			}
			if reply.Error != nil {
				return errors.New(reply.Error.Message)
			}
			if reply.ID == 2 {
				return nil
			}
		}
		return errors.Join(errors.New("Codex did not answer"), lines.Err(), ctx.Err())
	}
}
