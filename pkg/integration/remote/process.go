package remote

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// LoadDir starts every plugin executable in dir and registers the
// integrations they serve. A plugin that fails to start, or whose ID is
// taken, is logged and skipped so one bad plugin does not stop the plane.
// A missing dir means no plugins.
func LoadDir(ctx context.Context, dir string, reg *integration.Registry, log *slog.Logger) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Warn("plugins", "dir", dir, "err", err)
		}
		return 0
	}
	loaded := 0
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		if !executable(e, path) {
			continue
		}
		it, err := Start(ctx, path, log)
		if err != nil {
			log.Warn("plugin did not start", "path", path, "err", err)
			continue
		}
		if err := reg.Register(it); err != nil {
			log.Warn("plugin not registered", "path", path, "err", err)
			continue
		}
		log.Info("plugin loaded", "id", it.Manifest.ID, "path", path)
		loaded++
	}
	return loaded
}

func executable(e os.DirEntry, path string) bool {
	if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
		return false
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Ext(path), ".exe")
	}
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}

// Start runs the plugin executable at path, connects to it and keeps it
// running until ctx ends: a plugin that exits is started again with
// backoff, and calls fail while it is down. Its manifest is read once.
func Start(ctx context.Context, path string, log *slog.Logger) (*integration.Integration, error) {
	it, _, err := start(ctx, path, log)
	return it, err
}

func start(ctx context.Context, path string, log *slog.Logger) (*integration.Integration, *process, error) {
	// A short directory: unix socket paths are limited to about 100 bytes.
	dir, err := os.MkdirTemp("", "tmp-plugin")
	if err != nil {
		return nil, nil, err
	}
	p := &process{path: path, sock: filepath.Join(dir, "p.sock"), dir: dir, log: log.With("plugin", filepath.Base(path))}
	if err := p.spawn(); err != nil {
		_ = os.RemoveAll(dir)
		return nil, nil, err
	}
	dialCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	it, conn, err := Dial(dialCtx, "unix:"+p.sock)
	if err != nil {
		p.stop()
		_ = os.RemoveAll(dir)
		return nil, nil, err
	}
	p.log = p.log.With("id", it.Manifest.ID)
	go p.supervise(ctx, conn)
	return it, p, nil
}

type process struct {
	path, sock, dir string
	log             *slog.Logger
	mu              sync.Mutex // guards cmd, which a restart replaces
	cmd             *exec.Cmd
	stdin           io.WriteCloser
	exited          chan error
	started         time.Time
}

func (p *process) spawn() error {
	cmd := exec.Command(p.path)
	cmd.Env = append(os.Environ(), AddrEnv+"=unix:"+p.sock)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start plugin: %w", err)
	}
	p.mu.Lock()
	p.cmd = cmd
	p.mu.Unlock()
	p.stdin, p.started = stdin, time.Now()
	p.exited = make(chan error, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			p.log.Info("plugin output", "line", scanner.Text())
		}
		p.exited <- cmd.Wait()
	}()
	return nil
}

// stop closes stdin, which tells the plugin to exit, and kills it if it
// has not after a few seconds.
func (p *process) stop() {
	_ = p.stdin.Close()
	select {
	case <-p.exited:
	case <-time.After(5 * time.Second):
		_ = p.current().Process.Kill()
		<-p.exited
	}
}

func (p *process) current() *exec.Cmd {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.cmd
}

func (p *process) supervise(ctx context.Context, conn *grpc.ClientConn) {
	defer func() {
		_ = conn.Close()
		_ = os.RemoveAll(p.dir)
	}()
	backoff := time.Second
	for {
		select {
		case <-ctx.Done():
			p.stop()
			return
		case err := <-p.exited:
			p.log.Warn("plugin exited; restarting", "err", err, "in", backoff)
			if time.Since(p.started) > time.Minute {
				backoff = time.Second
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			backoff = min(backoff*2, 30*time.Second)
			// The connection redials the same socket once the plugin
			// listens again.
			if err := p.spawn(); err != nil {
				p.log.Warn("plugin restart failed", "err", err)
				p.exited = make(chan error, 1)
				p.exited <- err
			}
		}
	}
}
