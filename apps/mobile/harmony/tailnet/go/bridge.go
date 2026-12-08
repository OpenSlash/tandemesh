// Command bridge builds libtandemesh_tailnet.so, the embedded Tailscale node
// of the HarmonyOS app, with the OpenHarmony Go toolchain
// (scripts/build-ohos-tailnet.sh). It exposes pkg/mobiletailnet over a C ABI
// for the app's native module. Strings returned to C are freed with
// TandemeshTailnetFree.
package main

/*
#include <stdlib.h>
*/
import "C"

import (
	"unsafe"

	"github.com/OpenSlash/tandemesh/apps/mobile/harmony/tailnet/go/internal/mobiletailnet"
	"tailscale.com/net/netns"
)

func main() {}

// An app process cannot set SO_MARK and may not read /proc/net/route, so
// netns would bind every socket to "lo" and nothing would leave the phone.
// The node runs on netstack without a TUN device, so there is no routing loop
// to guard against, and plain sockets also follow a VPN or proxy the user runs.
func init() { netns.SetEnabled(false) }

func cstr(s string) *C.char { return C.CString(s) }

func errstr(err error) *C.char {
	if err == nil {
		return cstr("")
	}
	return cstr(err.Error())
}

// TandemeshTailnetStart returns "" or the error.
//
//export TandemeshTailnetStart
func TandemeshTailnetStart(dir, hostname, controlURL, authKey *C.char) *C.char {
	return errstr(mobiletailnet.Start(C.GoString(dir), C.GoString(hostname), C.GoString(controlURL), C.GoString(authKey)))
}

// TandemeshTailnetStatus returns the node's state as JSON.
//
//export TandemeshTailnetStatus
func TandemeshTailnetStatus() *C.char { return cstr(mobiletailnet.Status()) }

// TandemeshTailnetForward returns the loopback port for target, or -1 with
// the error in *err.
//
//export TandemeshTailnetForward
func TandemeshTailnetForward(target *C.char, err **C.char) C.int {
	port, e := mobiletailnet.Forward(C.GoString(target))
	if e != nil {
		*err = errstr(e)
		return -1
	}
	return C.int(port)
}

// TandemeshTailnetNetworkChanged takes the network the system now routes
// through: its interface and its addresses as comma-separated prefixes, both
// empty when offline. The node then looks at the network again.
//
//export TandemeshTailnetNetworkChanged
func TandemeshTailnetNetworkChanged(iface, addrs *C.char) *C.char {
	setSystemNetwork(C.GoString(iface), C.GoString(addrs))
	return errstr(mobiletailnet.NetworkChanged())
}

//export TandemeshTailnetStop
func TandemeshTailnetStop() { mobiletailnet.Stop() }

//export TandemeshTailnetFree
func TandemeshTailnetFree(s *C.char) { C.free(unsafe.Pointer(s)) }
