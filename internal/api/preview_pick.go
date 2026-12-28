package api

import (
	"bytes"
	_ "embed"
	"html"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
)

// previewPickScript lets a person point at an element of a previewed page.
//
//go:embed preview_pick.js
var previewPickScript []byte

const previewPickPath = "/__tandemesh/pick.js"

// previewHostKey carries the host a browser reaches a preview at.
type previewHostKey struct{}

func servePreviewPick(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(previewPickScript) // the reader may be gone
}

// addPickScript puts the script behind a page. A part of a page that a script
// asked for is left alone, as are answers that are not whole or not readable.
func addPickScript(resp *http.Response) {
	h := resp.Header
	if resp.Request.Method != http.MethodGet || resp.StatusCode == http.StatusPartialContent || resp.StatusCode == http.StatusNotModified ||
		h.Get("Content-Encoding") != "" || !strings.HasPrefix(strings.ToLower(h.Get("Content-Type")), "text/html") {
		return
	}
	var policies []string
	for _, line := range h.Values("Content-Security-Policy") {
		policies = append(policies, strings.Split(line, ",")...)
	}
	nonce := ""
	for _, policy := range policies {
		if m := cspNonce.FindStringSubmatch(scriptPolicy(policy)); m != nil {
			nonce = m[1]
			break
		}
	}
	if nonce == "" {
		nonce = randomSecret()
	}
	h.Del("Content-Security-Policy")
	for _, policy := range policies {
		h.Add("Content-Security-Policy", allowPickScript(policy, nonce))
	}
	h.Del("Content-Length")
	resp.ContentLength = -1
	src := previewPickPath
	if host, _ := resp.Request.Context().Value(previewHostKey{}).(string); host != "" {
		src = "//" + host + src // the page's <base> may name another site
	}
	resp.Body = &pageWithScript{ReadCloser: resp.Body, script: `<script nonce="` + html.EscapeString(nonce) + `" src="` + html.EscapeString(src) + `"></script>`}
}

var cspNonce = regexp.MustCompile(`(?i)'nonce-([^']+)'`)

// scriptPolicy is the directive of a policy that decides about script files.
func scriptPolicy(policy string) string {
	for _, name := range []string{"script-src-elem", "script-src", "default-src"} {
		for _, directive := range strings.Split(policy, ";") {
			if fields := strings.Fields(directive); len(fields) > 0 && strings.EqualFold(fields[0], name) {
				return strings.Join(fields, " ")
			}
		}
	}
	return ""
}

// allowPickScript widens a page's policy by the script alone where it can.
func allowPickScript(policy, nonce string) string {
	directive := scriptPolicy(policy)
	if directive == "" {
		return policy
	}
	fields := strings.Fields(directive)
	name, sources := strings.ToLower(fields[0]), fields[1:]
	has := func(want string) bool {
		return slices.ContainsFunc(sources, func(source string) bool { return strings.HasPrefix(strings.ToLower(source), want) })
	}
	strict := has("'nonce-") || has("'sha") || has("'strict-dynamic'")
	add := "'nonce-" + nonce + "'"
	switch {
	case slices.Contains(sources, add), has("'self'") && !has("'strict-dynamic'"):
		return policy
	case has("'unsafe-inline'") && !strict:
		// A nonce would turn off the page's own inline scripts, which may do
		// anything already.
		add = "'self'"
	}
	sources = slices.DeleteFunc(slices.Clone(sources), func(source string) bool { return strings.EqualFold(source, "'none'") })
	if name == "default-src" {
		// Only scripts: images and the rest keep the default.
		return strings.TrimRight(strings.TrimSpace(policy), "; ") + "; script-src " + strings.Join(append(sources, add), " ")
	}
	parts := strings.Split(policy, ";")
	for i, part := range parts {
		if own := strings.Fields(part); len(own) > 0 && strings.EqualFold(own[0], name) {
			parts[i] = " " + name + " " + strings.Join(append(sources, add), " ")
			break // a browser reads only the first one
		}
	}
	return strings.TrimSpace(strings.Join(parts, ";"))
}

// pageWithScript passes a page on as it comes and ends it with the script.
type pageWithScript struct {
	io.ReadCloser
	script string
	start  []byte
	tail   io.Reader
}

func (p *pageWithScript) Read(b []byte) (int, error) {
	if p.tail != nil {
		return p.tail.Read(b)
	}
	n, err := p.ReadCloser.Read(b)
	if room := 1024 - len(p.start); room > 0 {
		p.start = append(p.start, b[:min(n, room)]...)
	}
	if err != io.EOF {
		return n, err
	}
	p.tail = strings.NewReader("")
	if wholePage(p.start) {
		p.tail = strings.NewReader(p.script)
	}
	return n, nil
}

func wholePage(start []byte) bool {
	start = bytes.ToLower(start)
	return bytes.Contains(start, []byte("<!doctype html")) || bytes.Contains(start, []byte("<html"))
}
