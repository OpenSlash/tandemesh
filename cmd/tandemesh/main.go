// Command tandemesh is the thin CLI over the Tandemesh control-plane HTTP API.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/skills"
)

const version = "0.1.0-dev"

type run struct {
	ID        string `json:"id"`
	Status    string `json:"status"`
	AgentID   string `json:"agentId"`
	MachineID string `json:"machineId"`
	Repo      string `json:"repo"`
	Work      struct {
		URL string `json:"url"`
	} `json:"work"`
	CreatedAt time.Time `json:"createdAt"`
}

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		usage()
		return
	}
	server := env("TANDEMESH_PLANE_URL", "http://127.0.0.1:8080")
	if strings.HasPrefix(args[0], "-server=") {
		server = strings.TrimPrefix(args[0], "-server=")
		args = args[1:]
	}
	if token := os.Getenv("TANDEMESH_TOKEN"); token != "" {
		http.DefaultTransport = tokenTransport{token: token, next: http.DefaultTransport}
	}
	c := &client{base: strings.TrimRight(server, "/"), http: http.DefaultClient}

	switch args[0] {
	case "version":
		fmt.Println("tandemesh", version)
	case "runs":
		listRuns(server)
	case "machines":
		listMachines(server)
	case "run":
		os.Exit(createRun(c, args[1:]))
	case "wait":
		os.Exit(waitCommand(c, args[1:]))
	case "events":
		os.Exit(eventsCommand(c, args[1:]))
	case "send":
		os.Exit(sendCommand(c, args[1:]))
	case "answer":
		os.Exit(answerCommand(c, args[1:]))
	case "approve":
		os.Exit(decideCommand(c, "approved", args[1:]))
	case "deny":
		os.Exit(decideCommand(c, "denied", args[1:]))
	case "attention":
		os.Exit(attentionCommand(c, args[1:]))
	case "capture":
		os.Exit(captureCommand(c, args[1:]))
	case "skills":
		skillsCommand(server, args[1:])
	case "session":
		sessionCommand(server, args[1:])
	case "worktree":
		worktreeCommand(server, args[1:])
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", args[0])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Print(`tandemesh - Agent execution plane CLI

Usage:
  tandemesh version
  tandemesh runs [--status=queued]
  tandemesh machines
  tandemesh run --repo=acme/api --prompt="fix the flaky test" [--agent=claude] [--work-url=...] [--wait [--until=attention] [--timeout=30m]]
  tandemesh wait <run> [--until done|attention] [--timeout 30m]
  tandemesh events <run|session> [--follow] [--json]
  tandemesh send <session> "text"
  tandemesh answer <question> "text"
  tandemesh approve <approval> | deny <approval> [--by=name]
  tandemesh attention [--mine] [--workspace=all] [--json]
  tandemesh capture <run> [--json]
  tandemesh skills list [--workspace=ws_default]
  tandemesh skills get --name=<name> | --id=<id>
  tandemesh skills install --file=<path> | --url=<url> [--name=]
  tandemesh skills export --dir=./skills
  tandemesh session list [--workspace=ws_default]
  tandemesh session new --title="Refactor" [--agent=claude] [--mode=chat] [--task=<id>]
  tandemesh session send --session=<id> --prompt="..."
  tandemesh session close --session=<id>
  tandemesh worktree current --run=<runId> [--json]
  tandemesh worktree set --run=<runId> --comment="..." [--workspace-status=in-progress]

Environment:
  TANDEMESH_PLANE_URL   control plane URL (default http://127.0.0.1:8080)
  TANDEMESH_TOKEN       local or paired-device token, sent as a bearer token

Exit codes of wait and run --wait:
  0 succeeded  1 failed  2 cancelled  3 needs attention  124 timeout
  64 usage error  69 the plane refused the request
`)
}

func listRuns(server string) {
	var out struct {
		Items []run `json:"items"`
	}
	getJSON(server+"/api/v1/runs", &out)
	if len(out.Items) == 0 {
		fmt.Println("no runs")
		return
	}
	fmt.Printf("%-28s %-10s %-8s %-10s %s\n", "ID", "STATUS", "AGENT", "MACHINE", "WORK")
	for _, r := range out.Items {
		fmt.Printf("%-28s %-10s %-8s %-10s %s\n", r.ID, r.Status, r.AgentID, r.MachineID, r.Work.URL)
	}
}

func listMachines(server string) {
	var out struct {
		Items []struct {
			ID          string    `json:"id"`
			Name        string    `json:"name"`
			Status      string    `json:"status"`
			Concurrency int       `json:"concurrency"`
			LastSeen    time.Time `json:"lastSeen"`
		} `json:"items"`
	}
	getJSON(server+"/api/v1/machines", &out)
	if len(out.Items) == 0 {
		fmt.Println("no machines")
		return
	}
	fmt.Printf("%-28s %-20s %-8s %-6s %s\n", "ID", "NAME", "STATUS", "SLOTS", "LAST SEEN")
	for _, m := range out.Items {
		fmt.Printf("%-28s %-20s %-8s %-6d %s\n", m.ID, m.Name, m.Status, m.Concurrency, m.LastSeen.Format(time.RFC3339))
	}
}

func createRun(c *client, args []string) int {
	req := map[string]any{
		"work":    map[string]any{"provider": "manual", "instance": "local", "type": "task", "id": fmt.Sprintf("%d", time.Now().UnixNano())},
		"agentId": "claude",
	}
	_, flags := parseArgs(args)
	for key, val := range flags {
		switch key {
		case "repo":
			req["repo"] = val
		case "prompt":
			req["prompt"] = val
		case "agent":
			req["agentId"] = val
		case "base":
			req["base"] = val
		case "work-url":
			req["work"].(map[string]any)["url"] = val
		case "work-id":
			req["work"].(map[string]any)["id"] = val
		}
	}
	timeout, err := parseTimeout(flags)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error: --timeout:", err)
		return exitUsage
	}
	var created json.RawMessage
	if err := c.do(context.Background(), http.MethodPost, "/api/v1/runs", req, &created); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	if flags["wait"] != "true" {
		fmt.Println(string(created))
		return 0
	}
	var r cliRun
	if err := json.Unmarshal(created, &r); err != nil || r.ID == "" {
		fmt.Fprintln(os.Stderr, "error: no run id in response")
		return exitPlane
	}
	fmt.Fprintln(os.Stderr, "started", r.ID)
	return waitRun(context.Background(), c, r.ID, envDefault(flags["until"], "done"), timeout, os.Stdout)
}

func getJSON(url string, v any) {
	resp, err := http.Get(url)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		fmt.Fprintf(os.Stderr, "status %d: %s\n", resp.StatusCode, body)
		os.Exit(1)
	}
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		fmt.Fprintln(os.Stderr, "decode:", err)
		os.Exit(1)
	}
}

type cliWorktree struct {
	ID                string `json:"id"`
	RunID             string `json:"runId"`
	TaskID            string `json:"taskId"`
	Branch            string `json:"branch"`
	Path              string `json:"path"`
	Status            string `json:"status"`
	CheckpointComment string `json:"checkpointComment"`
	WorkspaceStatus   string `json:"workspaceStatus"`
}

func worktreeCommand(server string, args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: tandemesh worktree current|set --run=<runId>")
		os.Exit(2)
	}
	runID := ""
	comment := ""
	workspaceStatus := ""
	asJSON := false
	for _, a := range args[1:] {
		if a == "--json" {
			asJSON = true
			continue
		}
		key, val, ok := strings.Cut(strings.TrimPrefix(a, "--"), "=")
		if !ok {
			continue
		}
		switch key {
		case "run":
			runID = val
		case "comment":
			comment = val
		case "workspace-status":
			workspaceStatus = val
		}
	}
	if runID == "" {
		fmt.Fprintln(os.Stderr, "error: --run is required")
		os.Exit(2)
	}
	switch args[0] {
	case "current":
		var wt cliWorktree
		getJSON(server+"/api/v1/runs/"+runID+"/worktree", &wt)
		if asJSON {
			raw, _ := json.Marshal(wt)
			fmt.Println(string(raw))
			return
		}
		fmt.Printf("%s\n  branch: %s\n  path:   %s\n  status: %s\n  note:   %s\n", wt.ID, wt.Branch, wt.Path, wt.Status, wt.CheckpointComment)
	case "set":
		raw, _ := json.Marshal(map[string]string{"comment": comment, "workspaceStatus": workspaceStatus})
		resp, err := http.Post(server+"/api/v1/runs/"+runID+"/worktree/checkpoint", "application/json", bytes.NewReader(raw))
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode >= 300 {
			fmt.Fprintf(os.Stderr, "status %d: %s\n", resp.StatusCode, body)
			os.Exit(1)
		}
		fmt.Println(string(body))
	default:
		fmt.Fprintf(os.Stderr, "unknown worktree command %q\n", args[0])
		os.Exit(2)
	}
}

type cliSkill struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Version     string `json:"version"`
	Source      string `json:"source"`
	Enabled     bool   `json:"enabled"`
}

func skillsCommand(server string, args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: tandemesh skills list|get|install|export")
		os.Exit(2)
	}
	opts := map[string]string{}
	for _, a := range args[1:] {
		key, val, ok := strings.Cut(strings.TrimPrefix(a, "--"), "=")
		if ok {
			opts[key] = val
		}
	}
	ws := envDefault(opts["workspace"], "ws_default")
	switch args[0] {
	case "list":
		var out struct {
			Items []cliSkill `json:"items"`
		}
		getJSON(server+"/api/v1/skills?workspace="+ws, &out)
		if len(out.Items) == 0 {
			fmt.Println("no skills")
			return
		}
		fmt.Printf("%-30s %-10s %-8s %-8s %s\n", "ID", "VERSION", "SOURCE", "ENABLED", "NAME")
		for _, sk := range out.Items {
			fmt.Printf("%-30s %-10s %-8s %-8v %s\n", sk.ID, sk.Version, sk.Source, sk.Enabled, sk.Name)
		}
	case "get":
		id := opts["id"]
		if id == "" {
			var out struct {
				Items []cliSkill `json:"items"`
			}
			getJSON(server+"/api/v1/skills?workspace="+ws, &out)
			for _, sk := range out.Items {
				if strings.EqualFold(sk.Name, opts["name"]) {
					id = sk.ID
					break
				}
			}
		}
		if id == "" {
			fmt.Fprintln(os.Stderr, "error: skill not found; use --id or --name")
			os.Exit(1)
		}
		resp, err := http.Get(server + "/api/v1/skills/" + id + "/raw")
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			data, _ := io.ReadAll(resp.Body)
			fmt.Fprintf(os.Stderr, "status %d: %s\n", resp.StatusCode, data)
			os.Exit(1)
		}
		body, _ := io.ReadAll(resp.Body)
		fmt.Print(string(body))
	case "install":
		body := map[string]any{
			"workspaceId": ws,
			"name":        opts["name"],
			"version":     opts["version"],
			"sourceUrl":   opts["url"],
		}
		if path := opts["file"]; path != "" {
			data, err := os.ReadFile(path)
			if err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
				os.Exit(1)
			}
			body["body"] = string(data)
			body["source"] = "file"
		}
		var skill cliSkill
		postJSONCLI(server+"/api/v1/skills/install", body, &skill)
		fmt.Printf("installed %s (%s)\n", skill.Name, skill.ID)
	case "export":
		dir := opts["dir"]
		if dir == "" {
			fmt.Fprintln(os.Stderr, "error: --dir is required")
			os.Exit(2)
		}
		var out struct {
			Items []struct {
				Name     string             `json:"name"`
				Markdown string             `json:"markdown"`
				Files    []domain.SkillFile `json:"files"`
			} `json:"items"`
		}
		getJSON(server+"/api/v1/skills/export?workspace="+ws, &out)
		for _, sk := range out.Items {
			target := filepath.Join(dir, sk.Name)
			if err := os.MkdirAll(target, 0o755); err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
				os.Exit(1)
			}
			if err := os.WriteFile(filepath.Join(target, "SKILL.md"), []byte(sk.Markdown), 0o644); err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
				os.Exit(1)
			}
			if err := skills.WriteFiles(target, sk.Files); err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
				os.Exit(1)
			}
		}
		fmt.Printf("exported %d skills to %s\n", len(out.Items), dir)
	default:
		fmt.Fprintf(os.Stderr, "unknown skills command %q\n", args[0])
		os.Exit(2)
	}
}

type cliSession struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	AgentID   string `json:"agentId"`
	Mode      string `json:"mode"`
	Status    string `json:"status"`
	TaskID    string `json:"taskId"`
	UpdatedAt string `json:"updatedAt"`
}

func sessionCommand(server string, args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: tandemesh session list|new|send|close")
		os.Exit(2)
	}
	opts := map[string]string{}
	for _, a := range args[1:] {
		key, val, ok := strings.Cut(strings.TrimPrefix(a, "--"), "=")
		if ok {
			opts[key] = val
		}
	}
	switch args[0] {
	case "list":
		ws := opts["workspace"]
		if ws == "" {
			ws = "ws_default"
		}
		var out struct {
			Sessions []cliSession `json:"sessions"`
		}
		getJSON(server+"/api/v1/sessions?workspaceId="+ws, &out)
		if len(out.Sessions) == 0 {
			fmt.Println("no sessions")
			return
		}
		fmt.Printf("%-28s %-10s %-8s %-8s %s\n", "ID", "STATUS", "MODE", "AGENT", "TITLE")
		for _, s := range out.Sessions {
			fmt.Printf("%-28s %-10s %-8s %-8s %s\n", s.ID, s.Status, s.Mode, s.AgentID, s.Title)
		}
	case "new":
		body := map[string]any{
			"workspaceId": envDefault(opts["workspace"], "ws_default"),
			"title":       opts["title"],
			"agentId":     envDefault(opts["agent"], "claude"),
			"mode":        envDefault(opts["mode"], "chat"),
		}
		if opts["task"] != "" {
			body["taskId"] = opts["task"]
		}
		var sess cliSession
		postJSONCLI(server+"/api/v1/sessions", body, &sess)
		fmt.Printf("%s\t%s\t%s\n", sess.ID, sess.Mode, sess.Title)
	case "send":
		if opts["session"] == "" || opts["prompt"] == "" {
			fmt.Fprintln(os.Stderr, "error: --session and --prompt are required")
			os.Exit(2)
		}
		var run struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		}
		postJSONCLI(server+"/api/v1/sessions/"+opts["session"]+"/runs", map[string]any{"prompt": opts["prompt"]}, &run)
		fmt.Printf("%s\t%s\n", run.ID, run.Status)
	case "close":
		if opts["session"] == "" {
			fmt.Fprintln(os.Stderr, "error: --session is required")
			os.Exit(2)
		}
		req, _ := http.NewRequest(http.MethodPost, server+"/api/v1/sessions/"+opts["session"]+"/close", nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			body, _ := io.ReadAll(resp.Body)
			fmt.Fprintf(os.Stderr, "status %d: %s\n", resp.StatusCode, body)
			os.Exit(1)
		}
		fmt.Println("closed")
	default:
		fmt.Fprintf(os.Stderr, "unknown session command %q\n", args[0])
		os.Exit(2)
	}
}

func envDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func postJSONCLI(url string, body any, out any) {
	raw, _ := json.Marshal(body)
	resp, err := http.Post(url, "application/json", bytes.NewReader(raw))
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		data, _ := io.ReadAll(resp.Body)
		fmt.Fprintf(os.Stderr, "status %d: %s\n", resp.StatusCode, data)
		os.Exit(1)
	}
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			fmt.Fprintln(os.Stderr, "decode:", err)
			os.Exit(1)
		}
	}
}
func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
