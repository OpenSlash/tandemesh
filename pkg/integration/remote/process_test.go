package remote

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// buildExample compiles the example plugin, which uses only the public
// packages; the build needs no network once modules are cached.
func buildExample(t *testing.T) string {
	t.Helper()
	if testing.Short() {
		t.Skip("builds a plugin binary")
	}
	name := "webhook"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	bin := filepath.Join(t.TempDir(), name)
	cmd := exec.Command("go", "build", "-o", bin, "../../../examples/webhook-plugin")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build example plugin: %v\n%s", err, out)
	}
	return bin
}

func TestPluginProcessRestartsAndStops(t *testing.T) {
	bin := buildExample(t)
	received := make(chan string, 10)
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Text string `json:"text"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		received <- body.Text
	}))
	defer hook.Close()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	it, p, err := start(ctx, bin, log)
	if err != nil {
		t.Fatal(err)
	}
	if it.Manifest.ID != "webhook" || it.Chat == nil || it.Approver == nil {
		t.Fatalf("manifest %+v", it.Manifest)
	}
	cred := integration.Credential{Fields: map[string]string{"webhookUrl": hook.URL}}
	send := func() error {
		_, err := it.Chat.Send(t.Context(), cred, integration.ChatMessage{Text: "hello"})
		return err
	}
	if err := send(); err != nil {
		t.Fatal(err)
	}
	if got := <-received; got != "hello" {
		t.Fatalf("received %q", got)
	}

	// A plugin that dies is started again and the same integration works.
	first := p.current().Process.Pid
	_ = p.current().Process.Kill()
	deadline := time.Now().Add(15 * time.Second)
	for send() != nil {
		if time.Now().After(deadline) {
			t.Fatal("the plugin did not come back after it exited")
		}
		time.Sleep(200 * time.Millisecond)
	}
	if p.current().Process.Pid == first {
		t.Fatal("the same process answered after it was killed")
	}

	// Ending the context stops the plugin and removes its socket directory.
	cancel()
	deadline = time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(p.dir); os.IsNotExist(err) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the plugin was not stopped")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func TestLoadDirSkipsWhatIsNotAPlugin(t *testing.T) {
	bin := buildExample(t)
	dir := t.TempDir()
	raw, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, filepath.Base(bin)), raw, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "README.txt"), []byte("not a plugin"), 0o644)
	if runtime.GOOS != "windows" {
		// An executable that is not a plugin fails its handshake.
		_ = os.WriteFile(filepath.Join(dir, "broken"), []byte("#!/bin/sh\nexit 1\n"), 0o755)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	reg := integration.NewRegistry()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if n := LoadDir(ctx, dir, reg, log); n != 1 {
		t.Fatalf("loaded %d plugins, want 1", n)
	}
	if _, ok := reg.Get("webhook"); !ok {
		t.Fatal("the webhook plugin is not registered")
	}
	if n := LoadDir(ctx, filepath.Join(dir, "missing"), reg, log); n != 0 {
		t.Fatalf("a missing directory loaded %d plugins", n)
	}
}
