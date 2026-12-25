// Package pty starts an interactive shell attached to a pseudo terminal.
package pty

import (
	"io"
)

// Session is an interactive shell process.
type Session interface {
	io.Reader
	io.Writer
	Resize(cols, rows uint16) error
	Close() error
	// Wait ends the session once the shell has exited, dropping output not
	// read yet: read until an error first.
	Wait() (int, error)
	Pid() int
	// Busy tells whether a program other than the shell itself is running
	// in the terminal: a dev server, a build, an editor.
	Busy() (bool, error)
}
