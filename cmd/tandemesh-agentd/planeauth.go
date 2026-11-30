package main

import (
	"net/http"
	"net/url"
	"sync/atomic"
	"time"
)

// planeAuthTransport attaches plane credentials to requests bound for the
// plane: the local token of a desktop-managed plane, and the machine token
// issued at registration. Other hosts never see either.
type planeAuthTransport struct {
	host         string
	token        string
	machineToken atomic.Value // string
	base         http.RoundTripper
}

func (t *planeAuthTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Host != t.host {
		return t.base.RoundTrip(req)
	}
	machine, _ := t.machineToken.Load().(string)
	needLocal := t.token != "" && req.Header.Get("Authorization") == ""
	needMachine := machine != "" && req.Header.Get("X-Tandemesh-Machine-Token") == ""
	if needLocal || needMachine {
		req = req.Clone(req.Context())
		if needLocal {
			req.Header.Set("Authorization", "Bearer "+t.token)
		}
		if needMachine {
			req.Header.Set("X-Tandemesh-Machine-Token", machine)
		}
	}
	return t.base.RoundTrip(req)
}

// setMachineToken makes every later plane request carry the machine token.
func setMachineToken(c *http.Client, token string) {
	if t, ok := c.Transport.(*planeAuthTransport); ok {
		t.machineToken.Store(token)
	}
}

func newPlaneClient(plane, token string, timeout time.Duration) *http.Client {
	host := ""
	if u, err := url.Parse(plane); err == nil {
		host = u.Host
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: &planeAuthTransport{host: host, token: token, base: http.DefaultTransport},
	}
}
