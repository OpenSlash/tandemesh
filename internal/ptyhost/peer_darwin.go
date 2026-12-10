package ptyhost

import (
	"net"
	"os"

	"golang.org/x/sys/unix"
)

// samePeer accepts only processes of the user the host runs as. The
// socket's mode already says so; this does not trust the mode alone.
func samePeer(conn net.Conn) bool {
	uc, ok := conn.(*net.UnixConn)
	if !ok {
		return false
	}
	raw, err := uc.SyscallConn()
	if err != nil {
		return false
	}
	same := false
	_ = raw.Control(func(fd uintptr) {
		cred, err := unix.GetsockoptXucred(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
		same = err == nil && int(cred.Uid) == os.Getuid()
	})
	return same
}
