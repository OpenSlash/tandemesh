package ptyhost

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"sync"
	"time"
)

// Client talks to the host listening at Path.
type Client struct {
	Path string
	// Version is agentd's, sent in hello for the host's log.
	Version string
	// Dial replaces the socket, for a host inside this process.
	Dial func() (net.Conn, error)
}

// Hello reports the running host's protocol and version.
func (c Client) Hello() (Frame, error) {
	conn, hello, err := c.dial()
	if err != nil {
		return hello, err
	}
	_ = conn.Close()
	return hello, nil
}

func (c Client) dial() (net.Conn, Frame, error) {
	var conn net.Conn
	var err error
	if c.Dial != nil {
		conn, err = c.Dial()
	} else {
		conn, err = net.DialTimeout("unix", c.Path, 2*time.Second)
	}
	if err != nil {
		return nil, Frame{}, fmt.Errorf("%w: %v", ErrNoHost, err)
	}
	if err := writeFrame(conn, Frame{Type: "hello", Protocol: Protocol, Version: c.Version}); err != nil {
		_ = conn.Close()
		return nil, Frame{}, err
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	hello, err := readFrame(conn)
	_ = conn.SetReadDeadline(time.Time{})
	if err != nil {
		_ = conn.Close()
		return nil, Frame{}, fmt.Errorf("terminal host hello: %w", err)
	}
	if hello.Type == "error" {
		_ = conn.Close()
		return nil, hello, errors.New(hello.Error)
	}
	return conn, hello, nil
}

// call sends one request and reads its reply.
func (c Client) call(f Frame) (Frame, error) {
	conn, _, err := c.dial()
	if err != nil {
		return Frame{}, err
	}
	defer conn.Close()
	if err := writeFrame(conn, f); err != nil {
		return Frame{}, err
	}
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	reply, err := readFrame(conn)
	if err != nil {
		return Frame{}, err
	}
	if reply.Type == "error" {
		return reply, errors.New(reply.Error)
	}
	return reply, nil
}

// List returns the shells the host holds.
func (c Client) List() ([]Shell, error) {
	reply, err := c.call(Frame{Type: "list"})
	return reply.Shells, err
}

// Forget closes a shell, or drops one that has exited.
func (c Client) Forget(id string) error {
	_, err := c.call(Frame{Type: "close", ID: id})
	return err
}

// Shutdown ends every shell and the host.
func (c Client) Shutdown() error {
	_, err := c.call(Frame{Type: "shutdown"})
	return err
}

// Open starts a shell and follows its output from the start.
func (c Client) Open(id, command, cwd string, cols, rows int) (*Stream, error) {
	return c.stream(Frame{Type: "open", ID: id, Command: command, Cwd: cwd, Cols: cols, Rows: rows})
}

// Attach follows a shell's output from offset.
func (c Client) Attach(id string, offset int64) (*Stream, error) {
	return c.stream(Frame{Type: "attach", ID: id, Offset: offset})
}

func (c Client) stream(f Frame) (*Stream, error) {
	conn, _, err := c.dial()
	if err != nil {
		return nil, err
	}
	if err := writeFrame(conn, f); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return &Stream{id: f.ID, conn: conn}, nil
}

// Stream follows one shell. Recv returns its output and, last, how it
// exited; the other methods act on the shell.
type Stream struct {
	id   string
	conn net.Conn
	wmu  sync.Mutex
}

// Recv returns the next output, exited or idle frame. An error frame from
// the host is returned as an error.
func (s *Stream) Recv() (Frame, error) {
	f, err := readFrame(s.conn)
	if err != nil {
		return f, err
	}
	if f.Type == "error" {
		return f, errors.New(f.Error)
	}
	return f, nil
}

func (s *Stream) send(f Frame) error {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	f.ID = s.id
	return writeFrame(s.conn, f)
}

// Input writes to the shell.
func (s *Stream) Input(p []byte) error { return s.send(Frame{Type: "input", Data: p}) }

// Resize sets the shell's terminal size.
func (s *Stream) Resize(cols, rows int) error {
	return s.send(Frame{Type: "resize", Cols: cols, Rows: rows})
}

// Close ends the shell; its exited frame follows.
func (s *Stream) Close() error { return s.send(Frame{Type: "close"}) }

// CloseIfIdle ends the shell unless a program runs in it; an idle frame
// says which.
func (s *Stream) CloseIfIdle() error { return s.send(Frame{Type: "closeIfIdle"}) }

// Detach stops following; the shell keeps running.
func (s *Stream) Detach() error { return s.conn.Close() }

// Ensure returns a client for a host at path, starting one when none
// answers: exe run with args, detached, so it outlives the caller.
func Ensure(path, version, exe string, args ...string) (Client, error) {
	c := Client{Path: path, Version: version}
	if _, err := c.Hello(); err == nil {
		return c, nil
	} else if !errors.Is(err, ErrNoHost) {
		return c, err
	}
	cmd := exec.Command(exe, args...)
	devnull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return c, err
	}
	defer devnull.Close()
	cmd.Stdin, cmd.Stdout, cmd.Stderr = devnull, devnull, devnull
	cmd, err = startDetached(cmd)
	if err != nil {
		return c, fmt.Errorf("start terminal host: %w", err)
	}
	// Reap it if it exits while this process lives; otherwise it is the
	// system's to reap.
	go func() { _ = cmd.Wait() }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		_, err := c.Hello()
		if err == nil {
			return c, nil
		}
		if time.Now().After(deadline) {
			return c, fmt.Errorf("terminal host did not start: %w", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
