//go:build !windows

package pty

import (
	"errors"
	"os"
	"strings"
	"sync"
	"syscall"

	gopty "github.com/aymanbagabas/go-pty"
	"golang.org/x/sys/unix"
)

type unixSession struct {
	p      gopty.Pty
	cmd    *gopty.Cmd
	once   sync.Once
	ptyEnd sync.Once
}

// closePty closes the pseudo terminal once: Wait and Close both do, from
// different goroutines, and the pty's own Close is not safe for that.
func (s *unixSession) closePty() { s.ptyEnd.Do(func() { _ = s.p.Close() }) }

// Start launches command inside a kernel pseudo terminal, so shells run
// interactively: they print a prompt, echo input and handle job control,
// and full-screen programs work.
func Start(command, cwd string, cols, rows uint16) (Session, error) {
	fields := strings.Fields(command)
	if len(fields) == 0 {
		return nil, errors.New("pty: empty command")
	}
	p, err := gopty.New()
	if err != nil {
		return nil, err
	}
	if cols > 0 && rows > 0 {
		_ = p.Resize(int(cols), int(rows))
	}
	cmd := p.Command(fields[0], fields[1:]...)
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(), "TERM=xterm-256color")
	if err := cmd.Start(); err != nil {
		_ = p.Close()
		return nil, err
	}
	// The shell has its own copy of its side. While this one is open, Linux
	// never says that the output has ended, however long the shell is gone.
	if side, ok := p.(gopty.UnixPty); ok {
		_ = side.Slave().Close() // Close closes it again, which is harmless
	}
	return &unixSession{p: p, cmd: cmd}, nil
}

func (s *unixSession) Read(p []byte) (int, error)  { return s.p.Read(p) }
func (s *unixSession) Write(p []byte) (int, error) { return s.p.Write(p) }
func (s *unixSession) Pid() int                    { return s.cmd.Process.Pid }

// Busy compares the terminal's foreground process group with the shell's:
// a shell waiting at its prompt holds the foreground itself.
func (s *unixSession) Busy() (bool, error) {
	pgrp, err := unix.IoctlGetInt(int(s.p.Fd()), unix.TIOCGPGRP)
	if err != nil {
		return false, err
	}
	return pgrp != s.cmd.Process.Pid, nil
}

func (s *unixSession) Resize(cols, rows uint16) error {
	return s.p.Resize(int(cols), int(rows))
}

func (s *unixSession) Wait() (int, error) {
	err := s.cmd.Wait()
	s.closePty()
	if state := s.cmd.ProcessState; state != nil {
		if status, ok := state.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			return 128 + int(status.Signal()), nil
		}
		return state.ExitCode(), nil
	}
	return 1, err
}

// Close hangs up the shell, as closing a terminal window does.
func (s *unixSession) Close() error {
	s.once.Do(func() {
		if s.cmd.Process != nil {
			_ = s.cmd.Process.Signal(syscall.SIGHUP)
		}
		s.closePty()
	})
	return nil
}
