package ptyhost

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"runtime"
	"sync"
	"time"

	"github.com/OpenSlash/tandemesh/internal/pty"
)

// Defaults from ADR 0008: each shell keeps 1 MiB of output, the host 16 MiB
// in all, and an unused host exits after ten minutes.
const (
	DefaultPerShell = 1 << 20
	DefaultTotal    = 16 << 20
	DefaultIdleExit = 10 * time.Minute
)

// Server holds shells for agentd.
type Server struct {
	Version  string
	PerShell int
	Total    int
	IdleExit time.Duration
	// Start starts a shell; tests replace it.
	Start func(command, cwd string, cols, rows uint16) (pty.Session, error)
	Log   *slog.Logger

	mu         sync.Mutex
	shells     map[string]*shell
	attached   int
	lastActive time.Time
	ln         net.Listener
	pumps      sync.WaitGroup
	done       chan struct{}
	stopOnce   sync.Once
	// stopping is set before the listener closes, and done closes after it.
	stopping bool
}

type shell struct {
	id         string
	sess       pty.Session
	buf        ring
	lastOutput time.Time
	exited     bool
	code       int
	closing    bool
	subs       map[*subscriber]struct{}
}

// subscriber is one agentd connection following a shell's output.
type subscriber struct {
	frames chan Frame
	gone   chan struct{}
	once   sync.Once
}

func (s *subscriber) drop() { s.once.Do(func() { close(s.gone) }) }

// Listen opens the host's socket at path. A socket left by a host that is
// gone is replaced; one a live host answers on is not.
func Listen(path string) (net.Listener, error) {
	if _, err := os.Stat(path); err == nil {
		if conn, err := net.DialTimeout("unix", path, time.Second); err == nil {
			_ = conn.Close()
			return nil, fmt.Errorf("a terminal host already listens on %s", path)
		}
		if err := os.Remove(path); err != nil {
			return nil, fmt.Errorf("remove stale socket: %w", err)
		}
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(path, 0o600); err != nil {
			_ = ln.Close()
			return nil, fmt.Errorf("restrict socket: %w", err)
		}
	}
	return ln, nil
}

// Serve accepts agentd connections until Shutdown or the host has been
// unused for IdleExit. It closes ln when it returns.
func (s *Server) Serve(ln net.Listener) error {
	s.init()
	s.mu.Lock()
	s.ln = ln
	stopping := s.stopping
	s.mu.Unlock()
	if stopping {
		_ = ln.Close()
		return nil
	}
	go s.watchIdle()
	for {
		conn, err := ln.Accept()
		if err != nil {
			s.mu.Lock()
			stopping := s.stopping
			s.mu.Unlock()
			if !stopping {
				return err
			}
			s.drain(2 * time.Second)
			return nil
		}
		if !samePeer(conn) {
			s.Log.Warn("refused a terminal host connection from another user")
			_ = conn.Close()
			continue
		}
		go s.serveConn(conn)
	}
}

// drain waits, up to d, for shells told to end to exit, so agentd hears
// their exit codes before the host process goes.
func (s *Server) drain(d time.Duration) {
	ended := make(chan struct{})
	go func() {
		s.pumps.Wait()
		close(ended)
	}()
	select {
	case <-ended:
	case <-time.After(d):
	}
	// The exits are queued to followers; give their writers a moment.
	time.Sleep(100 * time.Millisecond)
}

// Pipe connects to the host from inside its own process. It is the
// fallback where no host process can be started: shells then end with the
// process, as they did before the host existed.
func (s *Server) Pipe() (net.Conn, error) {
	s.init()
	select {
	case <-s.done:
		return nil, ErrNoHost
	default:
	}
	client, server := net.Pipe()
	go s.serveConn(server)
	return client, nil
}

// Done is closed when the host stops.
func (s *Server) Done() <-chan struct{} {
	s.init()
	return s.done
}

func (s *Server) init() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.done != nil {
		return
	}
	s.done = make(chan struct{})
	s.shells = map[string]*shell{}
	s.lastActive = time.Now()
	if s.PerShell <= 0 {
		s.PerShell = DefaultPerShell
	}
	if s.Total <= 0 {
		s.Total = DefaultTotal
	}
	if s.IdleExit <= 0 {
		s.IdleExit = DefaultIdleExit
	}
	if s.Start == nil {
		s.Start = pty.Start
	}
	if s.Log == nil {
		s.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
}

// stop ends every shell and the host.
func (s *Server) stop() {
	s.stopOnce.Do(func() {
		s.mu.Lock()
		s.stopping = true
		for _, sh := range s.shells {
			sh.closing = true
			_ = sh.sess.Close()
		}
		ln := s.ln
		s.mu.Unlock()
		// Closed before done: a caller told the host stopped must find
		// nothing listening.
		if ln != nil {
			_ = ln.Close()
		}
		close(s.done)
	})
}

func (s *Server) watchIdle() {
	tick := time.NewTicker(min(s.IdleExit/4, 30*time.Second))
	defer tick.Stop()
	for {
		select {
		case <-s.done:
			return
		case now := <-tick.C:
			if s.idleFor(now) >= s.IdleExit {
				s.Log.Info("terminal host unused; exiting")
				s.stop()
				return
			}
		}
	}
}

// idleFor is how long the host has had no running shell and no agentd.
func (s *Server) idleFor(now time.Time) time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.attached > 0 || s.runningLocked() > 0 {
		s.lastActive = now
		return 0
	}
	return now.Sub(s.lastActive)
}

func (s *Server) runningLocked() int {
	n := 0
	for _, sh := range s.shells {
		if !sh.exited {
			n++
		}
	}
	return n
}

func (s *Server) serveConn(conn net.Conn) {
	defer conn.Close()
	s.mu.Lock()
	s.attached++
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.attached--
		s.lastActive = time.Now()
		s.mu.Unlock()
	}()

	hello, err := readFrame(conn)
	if err != nil || hello.Type != "hello" {
		return
	}
	if hello.Protocol != Protocol {
		_ = writeFrame(conn, Frame{Type: "error", Protocol: Protocol, Version: s.Version,
			Error: fmt.Sprintf("terminal host speaks protocol %d, not %d", Protocol, hello.Protocol)})
		return
	}
	if err := writeFrame(conn, Frame{Type: "hello", Protocol: Protocol, Version: s.Version}); err != nil {
		return
	}

	var wmu sync.Mutex
	send := func(f Frame) error {
		wmu.Lock()
		defer wmu.Unlock()
		return writeFrame(conn, f)
	}
	var sub *subscriber
	var following *shell
	defer func() {
		if sub != nil {
			s.unsubscribe(following, sub)
		}
	}()
	for {
		f, err := readFrame(conn)
		if err != nil {
			return
		}
		switch f.Type {
		case "list":
			if send(Frame{Type: "shells", Shells: s.list()}) != nil {
				return
			}
		case "open", "attach":
			if sub != nil {
				_ = send(Frame{Type: "error", ID: f.ID, Error: "this connection already follows a shell"})
				continue
			}
			var sh *shell
			if f.Type == "open" {
				sh, err = s.open(f)
				f.Offset = 0
			} else {
				sh, err = s.get(f.ID)
			}
			if err != nil {
				_ = send(Frame{Type: "error", ID: f.ID, Error: err.Error()})
				continue
			}
			following = sh
			sub = s.subscribe(sh, f.Offset)
			go func(sub *subscriber) {
				for {
					select {
					case <-sub.gone:
						// A follower too slow for the output is cut off: it
						// attaches again from its offset and loses nothing.
						_ = conn.Close()
						return
					case fr := <-sub.frames:
						if send(fr) != nil {
							_ = conn.Close()
							return
						}
					}
				}
			}(sub)
		case "input":
			if sh := s.target(following, f.ID); sh != nil {
				if _, err := sh.sess.Write(f.Data); err != nil {
					s.Log.Debug("terminal input", "shell", sh.id, "err", err)
				}
			}
		case "resize":
			if sh := s.target(following, f.ID); sh != nil && f.Cols > 0 && f.Rows > 0 {
				_ = sh.sess.Resize(uint16(f.Cols), uint16(f.Rows))
			}
		case "close":
			s.close(s.target(following, f.ID))
			if following == nil && send(Frame{Type: "closed", ID: f.ID}) != nil {
				return
			}
		case "closeIfIdle":
			sh := s.target(following, f.ID)
			closed := false
			if sh != nil {
				busy, err := sh.sess.Busy()
				if err != nil {
					s.Log.Debug("terminal busy check", "shell", sh.id, "err", err)
				}
				if err == nil && !busy {
					s.close(sh)
					closed = true
				}
			}
			if send(Frame{Type: "idle", ID: f.ID, Closed: closed}) != nil {
				return
			}
		case "shutdown":
			_ = send(Frame{Type: "closed"})
			s.stop()
			return
		}
	}
}

// target is the shell a frame is about: the one this connection follows,
// or the one it names.
func (s *Server) target(following *shell, id string) *shell {
	if following != nil && (id == "" || id == following.id) {
		return following
	}
	sh, _ := s.get(id)
	return sh
}

func (s *Server) get(id string) (*shell, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sh, ok := s.shells[id]
	if !ok {
		return nil, fmt.Errorf("no shell %q", id)
	}
	return sh, nil
}

func (s *Server) list() []Shell {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Shell, 0, len(s.shells))
	for _, sh := range s.shells {
		one := Shell{ID: sh.id, Exited: sh.exited, Code: sh.code, End: sh.buf.end()}
		if !sh.exited {
			one.Pid = sh.sess.Pid()
			if busy, err := sh.sess.Busy(); err == nil {
				one.Busy = &busy
			}
		}
		out = append(out, one)
	}
	return out
}

func (s *Server) open(f Frame) (*shell, error) {
	if f.ID == "" {
		return nil, errors.New("a shell needs an id")
	}
	s.mu.Lock()
	if _, ok := s.shells[f.ID]; ok {
		s.mu.Unlock()
		return nil, fmt.Errorf("shell %q is already open", f.ID)
	}
	s.mu.Unlock()
	sess, err := s.Start(f.Command, f.Cwd, uint16(f.Cols), uint16(f.Rows))
	if err != nil {
		return nil, err
	}
	sh := &shell{id: f.ID, sess: sess, lastOutput: time.Now(), subs: map[*subscriber]struct{}{}}
	s.mu.Lock()
	s.shells[f.ID] = sh
	s.mu.Unlock()
	s.Log.Info("shell started", "shell", f.ID, "command", f.Command, "cwd", f.Cwd)
	s.pumps.Add(1)
	go func() {
		defer s.pumps.Done()
		s.pump(sh)
	}()
	return sh, nil
}

// pump moves a shell's output into its buffer and to its followers, then
// records how it ended.
func (s *Server) pump(sh *shell) {
	buf := make([]byte, 32*1024)
	for {
		n, err := sh.sess.Read(buf)
		if n > 0 {
			s.output(sh, buf[:n])
		}
		if err != nil {
			break
		}
	}
	code, err := sh.sess.Wait()
	if err != nil {
		s.Log.Debug("shell wait", "shell", sh.id, "err", err)
	}
	s.mu.Lock()
	sh.exited, sh.code = true, code
	s.lastActive = time.Now()
	c := code
	for sub := range sh.subs {
		s.deliverLocked(sub, Frame{Type: "exited", ID: sh.id, Code: &c, Offset: sh.buf.end()})
	}
	if sh.closing {
		delete(s.shells, sh.id)
	}
	s.mu.Unlock()
	s.Log.Info("shell exited", "shell", sh.id, "code", code)
}

func (s *Server) output(sh *shell, p []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	offset := sh.buf.end()
	sh.buf.write(p, s.PerShell)
	sh.lastOutput = time.Now()
	s.capLocked()
	data := append([]byte(nil), p...)
	for sub := range sh.subs {
		s.deliverLocked(sub, Frame{Type: "output", ID: sh.id, Offset: offset, Data: data})
	}
}

// capLocked keeps the host within Total by trimming the buffer of the
// shell that has been quiet longest.
func (s *Server) capLocked() {
	total := 0
	for _, sh := range s.shells {
		total += len(sh.buf.data)
	}
	for total > s.Total {
		var quiet *shell
		for _, sh := range s.shells {
			if len(sh.buf.data) > 0 && (quiet == nil || sh.lastOutput.Before(quiet.lastOutput)) {
				quiet = sh
			}
		}
		if quiet == nil {
			return
		}
		total -= quiet.buf.trim(total - s.Total)
	}
}

func (s *Server) deliverLocked(sub *subscriber, f Frame) {
	select {
	case sub.frames <- f:
	default:
		sub.drop()
	}
}

// subscribe replays a shell's output from offset and follows it.
func (s *Server) subscribe(sh *shell, offset int64) *subscriber {
	sub := &subscriber{frames: make(chan Frame, 1024), gone: make(chan struct{})}
	s.mu.Lock()
	defer s.mu.Unlock()
	data, from, truncated := sh.buf.since(offset)
	if len(data) > 0 || truncated {
		s.deliverLocked(sub, Frame{Type: "output", ID: sh.id, Offset: from, Data: data, Truncated: truncated})
	}
	if sh.exited {
		c := sh.code
		s.deliverLocked(sub, Frame{Type: "exited", ID: sh.id, Code: &c, Offset: sh.buf.end()})
	}
	sh.subs[sub] = struct{}{}
	return sub
}

func (s *Server) unsubscribe(sh *shell, sub *subscriber) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sh != nil {
		delete(sh.subs, sub)
	}
	sub.drop()
}

// close ends a shell, or forgets one that has exited.
func (s *Server) close(sh *shell) {
	if sh == nil {
		return
	}
	s.mu.Lock()
	sh.closing = true
	if sh.exited {
		delete(s.shells, sh.id)
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()
	_ = sh.sess.Close()
}
