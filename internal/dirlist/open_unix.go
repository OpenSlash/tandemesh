//go:build unix

package dirlist

import "syscall"

// openFlags keeps opening a named pipe from waiting for a writer.
const openFlags = syscall.O_NONBLOCK
