package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/agent"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/workspace"
)

// scriptedModel answers like the Responses API: first with a command to run,
// then, once it sees the command's result, with a closing message.
func scriptedModel(t *testing.T, command string) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/responses") {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Error("the relay did not sign in")
		}
		raw, _ := io.ReadAll(r.Body)
		var req struct {
			Input []struct {
				Type   string          `json:"type"`
				Output json.RawMessage `json:"output"`
			} `json:"input"`
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		}
		if err := json.Unmarshal(raw, &req); err != nil {
			t.Errorf("request: %v", err)
		}
		item := map[string]any{"type": "message", "id": "msg_1", "role": "assistant", "status": "completed",
			"content": []any{map[string]any{"type": "output_text", "text": "all done", "annotations": []any{}}}}
		answered := false
		for _, in := range req.Input {
			if in.Type == "function_call_output" {
				answered = true
				t.Logf("command result: %s", in.Output)
			}
		}
		// Codex also asks on the side, offering no tools.
		if !answered && len(req.Tools) > 0 {
			var names []string
			tool, args := "", map[string]any{}
			for _, offered := range req.Tools {
				names = append(names, offered.Name)
				switch offered.Name {
				case "exec_command":
					tool, args = offered.Name, map[string]any{"cmd": command}
				case "shell_command":
					tool, args = offered.Name, map[string]any{"command": command}
				case "shell":
					tool, args = offered.Name, map[string]any{"command": []string{"/bin/sh", "-c", command}}
				}
			}
			if tool == "" {
				t.Errorf("no tool runs commands: %v", names)
			} else {
				text, _ := json.Marshal(args)
				item = map[string]any{"type": "function_call", "id": "fc_1", "call_id": "call_1", "name": tool, "arguments": string(text), "status": "completed"}
			}
		}
		w.Header().Set("Content-Type", "text/event-stream")
		response := map[string]any{"id": "resp_1", "object": "response", "status": "completed", "output": []any{item},
			"usage": map[string]any{"input_tokens": 1, "output_tokens": 1, "total_tokens": 2}}
		for _, event := range []map[string]any{
			{"type": "response.created", "response": map[string]any{"id": "resp_1", "object": "response", "status": "in_progress", "output": []any{}}},
			{"type": "response.output_item.added", "output_index": 0, "item": item},
			{"type": "response.output_item.done", "output_index": 0, "item": item},
			{"type": "response.completed", "response": response},
		} {
			line, _ := json.Marshal(event)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event["type"], line)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// The real Codex works inside the real sandbox, with a model that costs
// nothing and is on this computer.
func TestIsolatedCodexWorks(t *testing.T) {
	adapter := os.Getenv("TANDEMESH_TEST_CODEX")
	if adapter == "" {
		t.Skip("set TANDEMESH_TEST_CODEX to the codex-acp command")
	}
	outside := secretOutside(t)
	command := posixWork(outside)
	if runtime.GOOS == "windows" { // where Codex has PowerShell run it
		command = "Set-Content made.txt made; git add -A; git -c user.name=A -c user.email=a@example.com commit -qm made; New-Item seen.txt | Out-Null; Get-Content '" +
			outside + "' | Set-Content seen.txt; cmd /c set | Set-Content env.txt"
	}
	srv := scriptedModel(t, command)
	codexHome := t.TempDir()
	config := "model = \"test-model\"\nmodel_provider = \"p\"\n[model_providers.p]\nname = \"p\"\nwire_api = \"responses\"\nexperimental_bearer_token = \"test-key\"\nbase_url = \"" + srv.URL + "/v1\"\n"
	if err := os.WriteFile(filepath.Join(codexHome, "config.toml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODEX_HOME", codexHome)
	worksIsolated(t, "codex", adapter)
}

// secretOutside is a file no isolated agent may read.
func secretOutside(t *testing.T) string {
	path := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(path, []byte("canary"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// posixWork is what the scripted model has the agent run: it makes a commit
// and writes down what it can see.
func posixWork(outside string) string {
	return "echo made > made.txt; git add -A; git -c user.name=A -c user.email=a@example.com commit -qm made; cat '" + outside + "' > seen.txt; env > env.txt; true"
}

// worksIsolated runs an agent whose model has it do posixWork, and checks
// what came back.
func worksIsolated(t *testing.T, backend, adapter string) {
	mgr := isolationRoot(t)
	ctx := t.Context()
	if err := agent.CanIsolate(backend, agent.ACPBackendSpec{Command: adapter}); err != nil {
		t.Fatal(err)
	}

	repo := gitRepo(t, map[string]string{"a.txt": "a\n"})
	ws, err := mgr.Prepare(ctx, workspace.Request{RunID: "run_1", Repo: repo, Bare: true})
	if err != nil {
		t.Fatal(err)
	}
	w, err := raiseWalls(ctx, &domain.Isolation{Guest: true}, true, ws.Dir, mgr)
	if err != nil {
		t.Fatal(err)
	}
	runner := agent.NewACP(agent.ACPConfig{Command: adapter, Timeout: 90 * time.Second})
	result, err := runner.Run(ctx, agent.Spec{Backend: backend, Workdir: w.box.Work, Prompt: "go", Isolation: w.agent}, func(ev agent.Event) { t.Logf("%s %v", ev.Type, ev.Payload) })
	if err != nil || result.Status != "succeeded" {
		t.Fatalf("%+v %v", result, err)
	}
	if err := w.bringBack(ctx, mgr); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		raw, err := os.ReadFile(filepath.Join(ws.Dir, name))
		if err != nil {
			t.Errorf("%s did not come back: %v", name, err)
		}
		return string(raw)
	}
	if got := strings.TrimSpace(read("made.txt")); got != "made" {
		t.Errorf("made.txt = %q", got)
	}
	if got := read("seen.txt"); got != "" {
		t.Errorf("a file outside was read: %q", got)
	}
	if strings.Contains(read("env.txt"), "test-key") {
		t.Error("the model's key is inside")
	}
}
