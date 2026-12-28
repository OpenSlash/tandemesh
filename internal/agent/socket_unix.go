//go:build !windows

package agent

import (
	"context"
	"net"
	"os"
	"path/filepath"
)

// listenPrivately opens a socket only this user can reach. gone removes it.
func listenPrivately() (ln net.Listener, address string, gone func(), err error) {
	dir, err := os.MkdirTemp("", "tdm-") // only this user may open it
	if err != nil {
		return nil, "", nil, err
	}
	gone = func() { _ = os.RemoveAll(dir) }
	address = filepath.Join(dir, "model")
	if ln, err = net.Listen("unix", address); err != nil {
		gone()
		return nil, "", nil, err
	}
	return ln, address, gone, nil
}

// dialPrivately connects to such a socket.
func dialPrivately(ctx context.Context, address string) (net.Conn, error) {
	return (&net.Dialer{}).DialContext(ctx, "unix", address)
}
