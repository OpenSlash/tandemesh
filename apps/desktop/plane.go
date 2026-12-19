package main

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

type localPlane struct {
	cmd    *exec.Cmd
	exited <-chan struct{}
	URL    string
	Port   int
}

// The plane logs synchronously before returning HTTP responses. A stalled
// Finder/dev console must not stop draining the child pipe. Share one bounded
// queue across restarts so even a permanently stuck console costs one writer.
var desktopConsole = sync.OnceValue(func() chan<- []byte {
	return consoleQueue(os.Stdout)
})

func consoleQueue(dst io.Writer) chan<- []byte {
	queue := make(chan []byte, 32)
	go func() {
		for chunk := range queue {
			// A Finder launch may have no console. The captured startup tail is
			// independent of this best-effort mirror.
			_, _ = dst.Write(chunk)
		}
	}()
	return queue
}

// lastOutput passes the plane's output on and keeps the end of it, which
// says why a plane that did not come up gave up.
type lastOutput struct {
	mu      sync.Mutex
	tail    []byte
	console chan<- []byte
	skipped bool
}

func (o *lastOutput) Write(b []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.tail = append(o.tail, b...)
	if extra := len(o.tail) - 4096; extra > 0 {
		o.tail = append([]byte(nil), o.tail[extra:]...)
	}
	// os/exec reuses its copy buffer as soon as Write returns.
	if len(o.console) < cap(o.console) {
		chunk := bytes.Clone(b)
		if o.skipped {
			chunk = append([]byte("\n[desktop: console output skipped]\n"), chunk...)
		}
		select {
		case o.console <- chunk:
			o.skipped = false
			return len(b), nil
		default:
		}
	}
	o.skipped = true
	return len(b), nil
}

// line is the last line written.
func (o *lastOutput) line() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	text := strings.TrimSpace(string(o.tail))
	return text[strings.LastIndexByte(text, '\n')+1:]
}

func findPlaneBinary() string {
	if value := os.Getenv("TANDEMESH_PLANE_BIN"); value != "" {
		return value
	}
	name := "tandemesh-plane"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	candidates := []string{
		filepath.Join(filepath.Dir(os.Args[0]), name),
		filepath.Join("..", "..", "bin", name),
	}
	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return ""
}

func freePort() (int, error) {
	listener, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		return 0, err
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port, nil
}

// stablePort returns the port recorded in dataDir/name, or records preferred (or a
// free port when preferred is taken) for the next launch.
func stablePort(dataDir, name string, preferred int) (int, error) {
	path := filepath.Join(dataDir, name)
	if raw, err := os.ReadFile(path); err == nil {
		if port, err := strconv.Atoi(strings.TrimSpace(string(raw))); err == nil && port > 0 && portAvailable(port) {
			return port, nil
		}
	}
	port := preferred
	if !portAvailable(port) {
		var err error
		port, err = freePort()
		if err != nil {
			return 0, err
		}
	}
	if err := os.WriteFile(path, []byte(fmt.Sprint(port)), 0o600); err != nil {
		return 0, err
	}
	return port, nil
}

func portAvailable(port int) bool {
	listener, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", port))
	if err != nil {
		return false
	}
	_ = listener.Close()
	return true
}

func startLocalPlane(secrets planeSecrets, ts tailscaleSetting) (*localPlane, error) {
	binary := findPlaneBinary()
	if binary == "" {
		return nil, fmt.Errorf("tandemesh-plane binary not found; set TANDEMESH_PLANE_BIN")
	}
	dataDir := dataDirPath()
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	// The phone stores the plane URL, so a random port would break every paired
	// session after the app restarts.
	port, err := stablePort(dataDir, "plane.port", 56059)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(binary)
	cmd.Env = append(childEnv,
		"TANDEMESH_PROFILE=local",
		"TANDEMESH_AUTH=none",
		"TANDEMESH_USER=me",
		"TANDEMESH_LISTEN="+listenAddr(ts.Enabled)+":"+fmt.Sprint(port),
		"TANDEMESH_DB_PATH="+filepath.Join(dataDir, "tandemesh.db"),
		"TANDEMESH_LOCAL_TOKEN="+secrets.Local,
		"TANDEMESH_JOIN_TOKEN="+secrets.Join,
		"TANDEMESH_MASTER_KEY="+secrets.Master,
	)
	if ts.Enabled {
		cmd.Env = append(cmd.Env,
			"TANDEMESH_TAILSCALE=on",
			"TANDEMESH_TAILSCALE_DIR="+filepath.Join(dataDir, "tailscale"),
			"TANDEMESH_TAILSCALE_CONTROL_URL="+ts.ControlURL,
		)
		if ts.Hostname != "" {
			cmd.Env = append(cmd.Env, "TANDEMESH_TAILSCALE_HOSTNAME="+ts.Hostname)
		}
		if ts.Funnel {
			cmd.Env = append(cmd.Env, "TANDEMESH_TAILSCALE_FUNNEL=on")
		}
	}
	output := &lastOutput{console: desktopConsole()}
	cmd.Stdout, cmd.Stderr = output, output
	// What the plane started may hold its output open after it ends.
	cmd.WaitDelay = 2 * time.Second
	hideConsole(cmd)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	if err := attachToJob(cmd); err != nil {
		fmt.Fprintf(os.Stderr, "attach plane job: %v\n", err)
	}
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait() // a non-zero exit is expected after Kill
		close(exited)
	}()
	url := fmt.Sprintf("http://127.0.0.1:%d", port)
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.Get(url + "/readyz")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode < 500 {
				return &localPlane{cmd: cmd, exited: exited, URL: url, Port: port}, nil
			}
		}
		select {
		case <-exited:
			return nil, fmt.Errorf("tandemesh-plane exited during startup: %s", output.line())
		case <-time.After(100 * time.Millisecond):
		}
	}
	_ = cmd.Process.Kill()
	<-exited
	return nil, fmt.Errorf("tandemesh-plane did not become ready: %s", output.line())
}

func (p *localPlane) Stop() {
	if p == nil || p.cmd == nil || p.cmd.Process == nil {
		return
	}
	_ = p.cmd.Process.Kill()
	<-p.exited
}

// listenAddr picks the plane's interface. Mobile pairing needs the plane to
// be reachable from the phone: on the LAN by default, or over the embedded
// tailnet node, in which case nothing needs the LAN and the plane stays on
// loopback. TANDEMESH_LAN=0 or 1 overrides both.
func listenAddr(tailscale bool) string {
	switch os.Getenv("TANDEMESH_LAN") {
	case "0":
		return "127.0.0.1"
	case "1":
		return "0.0.0.0"
	}
	if tailscale {
		return "127.0.0.1"
	}
	return "0.0.0.0"
}
