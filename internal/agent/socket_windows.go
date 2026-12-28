package agent

import (
	"context"
	"crypto/rand"
	"net"
	"os/user"

	"github.com/tailscale/go-winio"
)

// listenPrivately opens a pipe only this user can reach, so not the account
// isolated agents run as. gone removes it.
func listenPrivately() (ln net.Listener, address string, gone func(), err error) {
	me, err := user.Current()
	if err != nil {
		return nil, "", nil, err
	}
	address = `\\.\pipe\tandemesh-` + rand.Text()
	ln, err = winio.ListenPipe(address, &winio.PipeConfig{SecurityDescriptor: "D:P(A;;GA;;;" + me.Uid + ")"})
	return ln, address, func() {}, err
}

// dialPrivately connects to such a pipe.
func dialPrivately(ctx context.Context, address string) (net.Conn, error) {
	return winio.DialPipeContext(ctx, address)
}
