package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Exit codes of wait and run --wait. CI scripts depend on them.
const (
	exitSucceeded = 0
	exitFailed    = 1
	exitCancelled = 2
	exitAttention = 3
	exitUsage     = 64
	exitPlane     = 69
	exitTimeout   = 124
)

// valueFlags may take their value as the next argument ("--timeout 30m").
var valueFlags = map[string]bool{"until": true, "timeout": true, "workspace": true, "by": true}

// parseArgs splits arguments into positionals and flags. "--k=v" and, for
// valueFlags, "--k v" set a value; a bare "--k" sets "true".
func parseArgs(args []string) ([]string, map[string]string) {
	var pos []string
	flags := map[string]string{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "--") || a == "--" {
			pos = append(pos, a)
			continue
		}
		key, val, ok := strings.Cut(strings.TrimPrefix(a, "--"), "=")
		if !ok {
			val = "true"
			if valueFlags[key] && i+1 < len(args) {
				i++
				val = args[i]
			}
		}
		flags[key] = val
	}
	return pos, flags
}

// tokenTransport adds TANDEMESH_TOKEN to every request to the plane.
type tokenTransport struct {
	token string
	next  http.RoundTripper
}

func (t tokenTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+t.token)
	return t.next.RoundTrip(r)
}

// client talks to the plane and returns errors instead of exiting, so the
// verbs below can map failures to their own exit codes.
type client struct {
	base string
	http *http.Client
}

// planeError is a non-2xx answer from the plane.
type planeError struct {
	status int
	body   string
}

func (e *planeError) Error() string {
	return fmt.Sprintf("status %d: %s", e.status, strings.TrimSpace(e.body))
}

func (c *client) do(ctx context.Context, method, path string, body, out any) error {
	var rd io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		data, _ := io.ReadAll(resp.Body)
		return &planeError{status: resp.StatusCode, body: string(data)}
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// sseFrame is one server-sent event.
type sseFrame struct {
	ID, Event, Data string
}

// readSSE calls fn for each frame until the body ends or fn returns false.
func readSSE(body io.Reader, fn func(sseFrame) bool) error {
	sc := bufio.NewScanner(body)
	// Diff events can be large.
	sc.Buffer(make([]byte, 64*1024), 8*1024*1024)
	var f sseFrame
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			if f.Data != "" || f.Event != "" {
				if !fn(f) {
					return nil
				}
			}
			f = sseFrame{}
			continue
		}
		field, val, _ := strings.Cut(line, ":")
		val = strings.TrimPrefix(val, " ")
		switch field {
		case "id":
			f.ID = val
		case "event":
			f.Event = val
		case "data":
			if f.Data != "" {
				f.Data += "\n"
			}
			f.Data += val
		}
	}
	return sc.Err()
}

// tailOpts drives tail.
type tailOpts struct {
	// idle ends the tail once no frame arrived for this long (0 = never).
	idle time.Duration
	// every calls onTick at this interval and on every (re)connect.
	every  time.Duration
	onTick func() bool
	// onFrame handles one event; returning false ends the tail.
	onFrame func(sseFrame) bool
}

var errStop = errors.New("stop")

// tail follows an SSE endpoint. It reconnects after a dropped connection or
// the plane's stream deadline, resuming after the last id it saw, so nothing
// is lost or repeated. It returns nil on "end", when a callback stops it, or
// after the idle period; ctx errors otherwise.
func (c *client) tail(ctx context.Context, path string, o tailOpts) error {
	last := ""
	backoff := 500 * time.Millisecond
	for {
		if o.onTick != nil && !o.onTick() {
			return nil
		}
		err := c.tailOnce(ctx, path, &last, o)
		if errors.Is(err, errStop) {
			return nil
		}
		var pe *planeError
		if errors.As(err, &pe) && pe.status < 500 {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err == nil {
			backoff = 500 * time.Millisecond
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(backoff):
		}
		if backoff < 5*time.Second {
			backoff *= 2
		}
	}
}

// tailOnce reads one connection. It returns errStop when the tail is done,
// nil when the connection ended and should be reopened.
func (c *client) tailOnce(ctx context.Context, path string, last *string, o tailOpts) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	u := c.base + path
	if *last != "" {
		u += "?after=" + url.QueryEscape(*last)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		data, _ := io.ReadAll(resp.Body)
		return &planeError{status: resp.StatusCode, body: string(data)}
	}

	frames := make(chan sseFrame)
	done := make(chan error, 1)
	go func() {
		done <- readSSE(resp.Body, func(f sseFrame) bool {
			select {
			case frames <- f:
				return true
			case <-ctx.Done():
				return false
			}
		})
	}()

	var tick <-chan time.Time
	if o.every > 0 && o.onTick != nil {
		t := time.NewTicker(o.every)
		defer t.Stop()
		tick = t.C
	}
	var idle <-chan time.Time
	resetIdle := func() {
		if o.idle > 0 {
			idle = time.After(o.idle)
		}
	}
	resetIdle()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-done:
			// The connection dropped or the body ended without "end".
			if err != nil && ctx.Err() == nil {
				return nil
			}
			return err
		case <-tick:
			if !o.onTick() {
				return errStop
			}
		case <-idle:
			return errStop
		case f := <-frames:
			resetIdle()
			switch f.Event {
			case "end":
				return errStop
			case "timeout":
				return nil
			}
			if f.ID != "" {
				*last = f.ID
			}
			if o.onFrame != nil && !o.onFrame(f) {
				return errStop
			}
		}
	}
}

type cliAttention struct {
	Reason string    `json:"reason"`
	Since  time.Time `json:"since"`
	Ref    string    `json:"ref"`
}

type cliRun struct {
	ID           string        `json:"id"`
	Status       string        `json:"status"`
	TaskID       string        `json:"taskId"`
	SessionID    string        `json:"sessionId"`
	ErrorMessage string        `json:"errorMessage"`
	Attention    *cliAttention `json:"attention"`
}

// exitFor maps a run to the exit code of wait. It returns false while the
// run is still going and wait should keep blocking.
func exitFor(r cliRun, untilAttention bool) (int, bool) {
	switch r.Status {
	case "succeeded":
		return exitSucceeded, true
	case "failed":
		return exitFailed, true
	case "cancelled":
		return exitCancelled, true
	}
	if untilAttention && r.Attention != nil {
		return exitAttention, true
	}
	return 0, false
}

// waitRun blocks until the run finishes, needs attention (when asked) or the
// timeout passes, and returns the exit code. The event stream only paces the
// status checks; the run's status is what decides.
func waitRun(ctx context.Context, c *client, id, until string, timeout time.Duration, out io.Writer) int {
	if until != "done" && until != "attention" {
		fmt.Fprintf(os.Stderr, "error: --until must be done or attention, got %q\n", until)
		return exitUsage
	}
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	code, done := 0, false
	var fatal error
	check := func() bool {
		var r cliRun
		if err := c.do(ctx, http.MethodGet, "/api/v1/runs/"+id, nil, &r); err != nil {
			var pe *planeError
			if errors.As(err, &pe) && pe.status < 500 {
				fatal = err
				return false
			}
			// A plane that is restarting is retried until the timeout.
			return true
		}
		code, done = exitFor(r, until == "attention")
		if done {
			report(out, r, code)
		}
		return !done
	}
	err := c.tail(ctx, "/api/v1/runs/"+id+"/events", tailOpts{
		every:  5 * time.Second,
		onTick: check,
		onFrame: func(f sseFrame) bool {
			var ev struct {
				Type string `json:"type"`
			}
			_ = json.Unmarshal([]byte(f.Data), &ev)
			// Check promptly when something status-like happened.
			for _, p := range []string{"run.", "approval.", "question.", "agent.question"} {
				if strings.HasPrefix(ev.Type, p) {
					return check()
				}
			}
			return true
		},
	})
	switch {
	case fatal != nil:
		fmt.Fprintln(os.Stderr, "error:", fatal)
		return exitPlane
	case done:
		return code
	case errors.Is(err, context.DeadlineExceeded):
		fmt.Fprintf(out, "%s\ttimeout\n", id)
		return exitTimeout
	case err != nil:
		fmt.Fprintln(os.Stderr, "error:", err)
		return exitPlane
	}
	// The stream ended ("end") between checks: one last look decides.
	if !check() && done {
		return code
	}
	if fatal != nil {
		fmt.Fprintln(os.Stderr, "error:", fatal)
	}
	return exitPlane
}

func report(out io.Writer, r cliRun, code int) {
	switch {
	case code == exitAttention:
		fmt.Fprintf(out, "%s\tneeds %s\t%s\n", r.ID, r.Attention.Reason, r.Attention.Ref)
	case r.ErrorMessage != "":
		fmt.Fprintf(out, "%s\t%s\t%s\n", r.ID, r.Status, r.ErrorMessage)
	default:
		fmt.Fprintf(out, "%s\t%s\n", r.ID, r.Status)
	}
}

func parseTimeout(flags map[string]string) (time.Duration, error) {
	v := flags["timeout"]
	if v == "" {
		return 0, nil
	}
	return time.ParseDuration(v)
}

func waitCommand(c *client, args []string) int {
	pos, flags := parseArgs(args)
	if len(pos) != 1 {
		fmt.Fprintln(os.Stderr, "usage: tandemesh wait <run> [--until done|attention] [--timeout 30m]")
		return exitUsage
	}
	timeout, err := parseTimeout(flags)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error: --timeout:", err)
		return exitUsage
	}
	return waitRun(context.Background(), c, pos[0], envDefault(flags["until"], "done"), timeout, os.Stdout)
}

// eventsCommand prints a run's events or a session's messages.
func eventsCommand(c *client, args []string) int {
	pos, flags := parseArgs(args)
	if len(pos) != 1 {
		fmt.Fprintln(os.Stderr, "usage: tandemesh events <run|session> [--follow] [--json]")
		return exitUsage
	}
	id := pos[0]
	path := "/api/v1/runs/" + id + "/events"
	session := strings.HasPrefix(id, "ses_")
	if session {
		path = "/api/v1/sessions/" + id + "/events"
	}
	pr := &framePrinter{session: session}
	defer pr.flush()
	o := tailOpts{onFrame: func(f sseFrame) bool {
		if flags["json"] == "true" {
			fmt.Println(f.Data)
		} else {
			pr.print(f.Data)
		}
		return true
	}}
	if flags["follow"] != "true" {
		// The plane sends what it has within a tick or two; a quiet second
		// after that means the backlog is done.
		o.idle = 1500 * time.Millisecond
	}
	if err := c.tail(context.Background(), path, o); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	return 0
}

// framePrinter renders events for a reader. Session messages stream as
// chunks; consecutive chunks of one reply are joined into one paragraph.
type framePrinter struct {
	session bool
	open    string // run and role of the reply being printed
}

func (p *framePrinter) flush() {
	if p.open != "" {
		fmt.Println()
		p.open = ""
	}
}

func (p *framePrinter) print(data string) {
	if p.session {
		var m struct {
			RunID, Role, Kind, Text string
			TS                      int64
		}
		if json.Unmarshal([]byte(data), &m) != nil {
			p.flush()
			fmt.Println(data)
			return
		}
		key := m.RunID + "/" + m.Role
		if strings.HasSuffix(m.Kind, ".chunk") {
			if p.open != key {
				p.flush()
				fmt.Printf("%s  %-9s ", time.UnixMilli(m.TS).Format("15:04:05"), m.Role)
				p.open = key
			}
			fmt.Print(m.Text)
			return
		}
		p.flush()
		fmt.Printf("%s  %-9s %s\n", time.UnixMilli(m.TS).Format("15:04:05"), m.Role, oneLine(m.Text, 200))
		return
	}
	var ev struct {
		Seq     int            `json:"seq"`
		TS      time.Time      `json:"ts"`
		Type    string         `json:"type"`
		Payload map[string]any `json:"payload"`
	}
	if json.Unmarshal([]byte(data), &ev) != nil {
		fmt.Println(data)
		return
	}
	fmt.Printf("%5d  %s  %-24s %s\n", ev.Seq, ev.TS.Local().Format("15:04:05"), ev.Type, payloadSummary(ev.Payload))
}

// payloadSummary shows the payload field a reader most likely wants.
func payloadSummary(p map[string]any) string {
	for _, k := range []string{"text", "message", "status", "tool", "command", "error"} {
		if v, ok := p[k].(string); ok && v != "" {
			return oneLine(v, 120)
		}
	}
	return ""
}

func oneLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

func answerCommand(c *client, args []string) int {
	pos, _ := parseArgs(args)
	if len(pos) != 2 {
		fmt.Fprintln(os.Stderr, `usage: tandemesh answer <question> "text"`)
		return exitUsage
	}
	if err := c.do(context.Background(), http.MethodPost, "/api/v1/questions/"+pos[0]+"/answer", map[string]string{"answer": pos[1]}, nil); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	fmt.Println("answered")
	return 0
}

func decideCommand(c *client, decision string, args []string) int {
	pos, flags := parseArgs(args)
	if len(pos) != 1 {
		fmt.Fprintf(os.Stderr, "usage: tandemesh %s <approval> [--by=name]\n", map[string]string{"approved": "approve", "denied": "deny"}[decision])
		return exitUsage
	}
	body := map[string]string{"decision": decision, "by": envDefault(flags["by"], "cli")}
	if err := c.do(context.Background(), http.MethodPost, "/api/v1/approvals/"+pos[0]+"/decision", body, nil); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	fmt.Println(decision)
	return 0
}

func sendCommand(c *client, args []string) int {
	pos, _ := parseArgs(args)
	if len(pos) != 2 {
		fmt.Fprintln(os.Stderr, `usage: tandemesh send <session> "text"`)
		return exitUsage
	}
	var r cliRun
	if err := c.do(context.Background(), http.MethodPost, "/api/v1/sessions/"+pos[0]+"/runs", map[string]string{"prompt": pos[1]}, &r); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	fmt.Printf("%s\t%s\n", r.ID, r.Status)
	return 0
}

func attentionCommand(c *client, args []string) int {
	_, flags := parseArgs(args)
	q := url.Values{"workspace": {envDefault(flags["workspace"], "all")}}
	if flags["mine"] == "true" {
		q.Set("mine", "1")
	}
	var out struct {
		Items []struct {
			cliAttention
			RunID        string `json:"runId"`
			SessionID    string `json:"sessionId"`
			AutomationID string `json:"automationId"`
			Title        string `json:"title"`
			Count        int    `json:"count"`
		} `json:"items"`
	}
	if err := c.do(context.Background(), http.MethodGet, "/api/v1/attention?"+q.Encode(), nil, &out); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	if flags["json"] == "true" {
		raw, _ := json.Marshal(out.Items)
		fmt.Println(string(raw))
		return 0
	}
	if len(out.Items) == 0 {
		fmt.Println("nothing needs you")
		return 0
	}
	fmt.Printf("%-9s %-8s %-30s %-30s %s\n", "REASON", "SINCE", "REF", "RUN", "TITLE")
	for _, it := range out.Items {
		title := oneLine(it.Title, 60)
		if it.Count > 1 {
			title += fmt.Sprintf(" (×%d)", it.Count)
		}
		fmt.Printf("%-9s %-8s %-30s %-30s %s\n", it.Reason, ago(it.Since), it.Ref, it.RunID, title)
	}
	return 0
}

func ago(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return strconv.Itoa(int(d.Minutes())) + "m"
	case d < 48*time.Hour:
		return strconv.Itoa(int(d.Hours())) + "h"
	}
	return strconv.Itoa(int(d.Hours()/24)) + "d"
}

var diffFile = regexp.MustCompile(`(?m)^diff --git a/(.+) b/`)

// captureCommand prints what a run produced: its last message, the files it
// changed and any pull request of its task.
func captureCommand(c *client, args []string) int {
	pos, flags := parseArgs(args)
	if len(pos) != 1 {
		fmt.Fprintln(os.Stderr, "usage: tandemesh capture <run> [--json]")
		return exitUsage
	}
	ctx, id := context.Background(), pos[0]
	var r cliRun
	if err := c.do(ctx, http.MethodGet, "/api/v1/runs/"+id, nil, &r); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	var transcript struct {
		Items []struct{ Kind, Text string } `json:"items"`
	}
	var diff struct {
		Diff string `json:"diff"`
	}
	// Both are best effort: a run that never started has neither.
	_ = c.do(ctx, http.MethodGet, "/api/v1/runs/"+id+"/transcript?limit=500", nil, &transcript)
	_ = c.do(ctx, http.MethodGet, "/api/v1/runs/"+id+"/diff", nil, &diff)
	result := struct {
		Run          string   `json:"run"`
		Status       string   `json:"status"`
		Message      string   `json:"message"`
		Files        []string `json:"files"`
		PullRequests []string `json:"pullRequests"`
	}{Run: r.ID, Status: r.Status, Files: []string{}, PullRequests: []string{}}
	for i := len(transcript.Items) - 1; i >= 0; i-- {
		if transcript.Items[i].Kind == "message" {
			result.Message = strings.TrimSpace(transcript.Items[i].Text)
			break
		}
	}
	for _, m := range diffFile.FindAllStringSubmatch(diff.Diff, -1) {
		result.Files = append(result.Files, m[1])
	}
	if r.TaskID != "" {
		var prs struct {
			Items []struct{ URL string } `json:"items"`
		}
		_ = c.do(ctx, http.MethodGet, "/api/v1/tasks/"+r.TaskID+"/pull-requests", nil, &prs)
		for _, p := range prs.Items {
			result.PullRequests = append(result.PullRequests, p.URL)
		}
	}
	if flags["json"] == "true" {
		raw, _ := json.Marshal(result)
		fmt.Println(string(raw))
		return 0
	}
	fmt.Printf("%s\t%s\n", result.Run, result.Status)
	for _, p := range result.PullRequests {
		fmt.Println("pr:", p)
	}
	for _, f := range result.Files {
		fmt.Println("changed:", f)
	}
	if result.Message != "" {
		fmt.Printf("\n%s\n", result.Message)
	}
	return 0
}
