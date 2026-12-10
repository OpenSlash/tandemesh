//go:build !darwin && !linux

package ptyhost

import "net"

// samePeer relies on the socket file's access rights: on Windows it lives
// in the user's profile, which other users cannot open.
func samePeer(net.Conn) bool { return true }
