package ptyhost

import (
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/pty"
)

// fakeShell is a shell whose output the test writes.
type fakeShell struct {
	out    *io.PipeReader
	w      *io.PipeWriter
	mu     sync.Mutex
	input  []byte
	busy   bool
	code   int
	closed chan struct{}
	once   sync.Once
}

func newFake() *fakeShell {
	r, w := io.Pipe()
	return &fakeShell{out: r, w: w, closed: make(chan struct{})}
}

func (f *fakeShell) Read(p []byte) (int, error) { return f.out.Read(p) }
func (f *fakeShell) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.input = append(f.input, p...)
	return len(p), nil
}
func (f *fakeShell) Resize(cols, rows uint16) error { return nil }
func (f *fakeShell) Pid() int                       { return 1 }
func (f *fakeShell) Busy() (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.busy, nil
}
func (f *fakeShell) Wait() (int, error) {
	<-f.closed
	return f.code, nil
}
func (f *fakeShell) Close() error { f.exit(129); return nil }
func (f *fakeShell) exit(code int) {
	f.once.Do(func() {
		f.code = code
		_ = f.w.Close()
		close(f.closed)
	})
}
func (f *fakeShell) emit(t *testing.T, s string) {
	t.Helper()
	if _, err := f.w.Write([]byte(s)); err != nil {
		t.Fatal(err)
	}
}

// socketPath is short: a Unix socket path has a limit near 100 bytes, and
// macOS temporary directories are long.
func socketPath(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if len(dir) > 80 {
		var err error
		if dir, err = os.MkdirTemp("/tmp", "pth"); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(dir) })
	}
	return filepath.Join(dir, "h.sock")
}

// startServer runs a host whose shells are fakes the test gets by id.
func startServer(t *testing.T, srv *Server) (Client, func(string) *fakeShell) {
	t.Helper()
	var mu sync.Mutex
	fakes := map[string]*fakeShell{}
	srv.Start = func(command, cwd string, cols, rows uint16) (pty.Session, error) {
		f := newFake()
		mu.Lock()
		fakes[command] = f
		mu.Unlock()
		return f, nil
	}
	path := socketPath(t)
	ln, err := Listen(path)
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(srv.stop)
	return Client{Path: path, Version: "test"}, func(command string) *fakeShell {
		mu.Lock()
		defer mu.Unlock()
		return fakes[command]
	}
}

func recv(t *testing.T, s *Stream) Frame {
	t.Helper()
	type result struct {
		f   Frame
		err error
	}
	ch := make(chan result, 1)
	go func() {
		f, err := s.Recv()
		ch <- result{f, err}
	}()
	select {
	case r := <-ch:
		if r.err != nil {
			t.Fatalf("recv: %v", r.err)
		}
		return r.f
	case <-time.After(5 * time.Second):
		t.Fatal("no frame from the host")
	}
	return Frame{}
}

// waitEnd waits until the host has buffered a shell's output up to end.
func waitEnd(t *testing.T, c Client, id string, end int64) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		shells, err := c.List()
		if err != nil {
			t.Fatal(err)
		}
		for _, sh := range shells {
			if sh.ID == id && sh.End >= end {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("shell %s never reached offset %d", id, end)
}

// agentd stops mid-output; the output written meanwhile reaches it once,
// with no gap and no repeat, when it attaches again.
func TestReattachResumesAtTheOffset(t *testing.T) {
	c, fake := startServer(t, &Server{})
	s, err := c.Open("t1", "sh-1", "", 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	waitFake(t, fake, "sh-1").emit(t, "aaa")
	if f := recv(t, s); f.Type != "output" || string(f.Data) != "aaa" || f.Offset != 0 {
		t.Fatalf("first output = %+v", f)
	}
	_ = s.Detach()
	fake("sh-1").emit(t, "bbb")
	waitEnd(t, c, "t1", 6)

	again, err := c.Attach("t1", 3)
	if err != nil {
		t.Fatal(err)
	}
	if f := recv(t, again); string(f.Data) != "bbb" || f.Offset != 3 || f.Truncated {
		t.Fatalf("replay = %+v", f)
	}
	fake("sh-1").emit(t, "ccc")
	if f := recv(t, again); string(f.Data) != "ccc" || f.Offset != 6 {
		t.Fatalf("live output after replay = %+v", f)
	}
	if err := again.Input([]byte("ls\n")); err != nil {
		t.Fatal(err)
	}
	waitInput(t, fake("sh-1"), "ls\n")
}

func waitFake(t *testing.T, fake func(string) *fakeShell, command string) *fakeShell {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if f := fake(command); f != nil {
			return f
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("shell %s never started", command)
	return nil
}

func waitInput(t *testing.T, f *fakeShell, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		f.mu.Lock()
		got := string(f.input)
		f.mu.Unlock()
		if got == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("shell input never became %q", want)
}

// A gap longer than the buffer comes back marked truncated.
func TestALongGapIsMarkedTruncated(t *testing.T) {
	c, fake := startServer(t, &Server{PerShell: 4})
	s, err := c.Open("t1", "sh-1", "", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Detach()
	waitFake(t, fake, "sh-1").emit(t, "0123456789")
	waitEnd(t, c, "t1", 10)
	again, err := c.Attach("t1", 0)
	if err != nil {
		t.Fatal(err)
	}
	if f := recv(t, again); !f.Truncated || f.Offset != 6 || string(f.Data) != "6789" {
		t.Fatalf("replay = %+v", f)
	}
}

// Past the host's cap, the shell that has been quiet longest gives up its
// buffer first.
func TestTheQuietestShellIsTrimmedFirst(t *testing.T) {
	c, fake := startServer(t, &Server{PerShell: 8, Total: 8})
	for _, id := range []string{"a", "b"} {
		s, err := c.Open(id, "sh-"+id, "", 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		_ = s.Detach()
		waitFake(t, fake, "sh-"+id).emit(t, "xxxxxx")
		waitEnd(t, c, id, 6)
	}
	a, _ := c.Attach("a", 0)
	if f := recv(t, a); !f.Truncated || f.Offset != 4 || string(f.Data) != "xx" {
		t.Fatalf("quiet shell = %+v", f)
	}
	b, _ := c.Attach("b", 0)
	if f := recv(t, b); f.Truncated || string(f.Data) != "xxxxxx" {
		t.Fatalf("recent shell = %+v", f)
	}
}

// A shell that exits while agentd is away is reported when it comes back,
// and kept until agentd forgets it.
func TestExitWhileDetachedIsReported(t *testing.T) {
	c, fake := startServer(t, &Server{})
	s, err := c.Open("t1", "sh-1", "", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Detach()
	waitFake(t, fake, "sh-1").exit(3)
	waitExited(t, c, "t1")
	again, err := c.Attach("t1", 0)
	if err != nil {
		t.Fatal(err)
	}
	if f := recv(t, again); f.Type != "exited" || f.Code == nil || *f.Code != 3 {
		t.Fatalf("exit = %+v", f)
	}
	if err := c.Forget("t1"); err != nil {
		t.Fatal(err)
	}
	if shells, _ := c.List(); len(shells) != 0 {
		t.Fatalf("shells after forget = %+v", shells)
	}
}

func waitExited(t *testing.T, c Client, id string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		shells, _ := c.List()
		for _, sh := range shells {
			if sh.ID == id && sh.Exited {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("shell %s never exited", id)
}

// Closing only when idle keeps a shell that runs a program.
func TestCloseIfIdleKeepsABusyShell(t *testing.T) {
	c, fake := startServer(t, &Server{})
	s, err := c.Open("t1", "sh-1", "", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	f := waitFake(t, fake, "sh-1")
	f.mu.Lock()
	f.busy = true
	f.mu.Unlock()
	if err := s.CloseIfIdle(); err != nil {
		t.Fatal(err)
	}
	if fr := recv(t, s); fr.Type != "idle" || fr.Closed {
		t.Fatalf("busy shell = %+v", fr)
	}
	f.mu.Lock()
	f.busy = false
	f.mu.Unlock()
	if err := s.CloseIfIdle(); err != nil {
		t.Fatal(err)
	}
	if fr := recv(t, s); fr.Type != "idle" || !fr.Closed {
		t.Fatalf("idle shell = %+v", fr)
	}
	if fr := recv(t, s); fr.Type != "exited" {
		t.Fatalf("after closing = %+v", fr)
	}
	if shells, _ := c.List(); len(shells) != 0 {
		t.Fatalf("a closed shell stayed: %+v", shells)
	}
}

func TestAnotherProtocolIsRefused(t *testing.T) {
	c, _ := startServer(t, &Server{})
	conn, err := net.Dial("unix", c.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := writeFrame(conn, Frame{Type: "hello", Protocol: Protocol + 1}); err != nil {
		t.Fatal(err)
	}
	if f, err := readFrame(conn); err != nil || f.Type != "error" || f.Protocol != Protocol {
		t.Fatalf("reply = %+v, %v", f, err)
	}
}

func TestAnUnusedHostExits(t *testing.T) {
	srv := &Server{IdleExit: 100 * time.Millisecond}
	startServer(t, srv)
	select {
	case <-srv.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the host kept running with nothing to do")
	}
}

func TestShutdownEndsShells(t *testing.T) {
	srv := &Server{}
	c, fake := startServer(t, srv)
	s, err := c.Open("t1", "sh-1", "", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	waitFake(t, fake, "sh-1")
	if err := c.Shutdown(); err != nil {
		t.Fatal(err)
	}
	if f := recv(t, s); f.Type != "exited" {
		t.Fatalf("after shutdown = %+v", f)
	}
	select {
	case <-srv.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the host kept running after shutdown")
	}
	if _, err := c.Hello(); !errors.Is(err, ErrNoHost) {
		t.Fatalf("hello after shutdown: %v", err)
	}
}

// slowListener takes a while to close, as one may on a busy machine.
type slowListener struct{ net.Listener }

func (l slowListener) Close() error {
	time.Sleep(50 * time.Millisecond)
	return l.Listener.Close()
}

func TestNothingListensOnceDone(t *testing.T) {
	path := socketPath(t)
	ln, err := Listen(path)
	if err != nil {
		t.Fatal(err)
	}
	srv := &Server{}
	c := Client{Path: path, Version: "test"}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(slowListener{ln}) }()
	if _, err := c.Hello(); err != nil {
		t.Fatal(err)
	}
	go srv.stop()
	<-srv.Done()
	if _, err := c.Hello(); !errors.Is(err, ErrNoHost) {
		t.Fatalf("hello once done: %v", err)
	}
	if err := <-served; err != nil {
		t.Fatalf("serve = %v", err)
	}
}

// A host inside the process serves the same protocol over a pipe.
func TestAHostInsideTheProcess(t *testing.T) {
	srv := &Server{}
	_, fake := startServer(t, srv)
	c := Client{Dial: srv.Pipe}
	s, err := c.Open("t1", "sh-1", "", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	waitFake(t, fake, "sh-1").emit(t, "hi")
	if f := recv(t, s); string(f.Data) != "hi" {
		t.Fatalf("output = %+v", f)
	}
}
