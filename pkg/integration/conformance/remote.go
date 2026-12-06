package conformance

import (
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/OpenSlash/tandemesh/pkg/integration"
	"github.com/OpenSlash/tandemesh/pkg/integration/remote"
)

// OutOfProcess serves it over the plugin protocol on a unix socket and
// returns the integration the plane would see, so a plugin's suite can run
// once in-tree and once across the wire.
func OutOfProcess(t *testing.T, it *integration.Integration) *integration.Integration {
	t.Helper()
	// t.TempDir can exceed the unix socket path limit on macOS.
	dir, err := os.MkdirTemp("", "tp")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sock := filepath.Join(dir, "p.sock")
	lis, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	srv, err := remote.NewServer(it)
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	proxy, conn, err := remote.Dial(t.Context(), "unix:"+sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return proxy
}
