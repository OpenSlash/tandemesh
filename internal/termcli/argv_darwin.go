package termcli

import (
	"encoding/binary"
	"strings"

	"golang.org/x/sys/unix"
)

// argv: the kernel gives the number of arguments, the program's path padded
// with zeros, then the arguments and the environment.
func argv(pid int) []string {
	raw, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil || len(raw) < 4 {
		return nil
	}
	n := int(binary.NativeEndian.Uint32(raw))
	_, rest, ok := strings.Cut(string(raw[4:]), "\x00")
	args := strings.Split(strings.TrimLeft(rest, "\x00"), "\x00")
	if !ok || n < 1 || len(args) < n {
		return nil
	}
	return args[:n]
}
