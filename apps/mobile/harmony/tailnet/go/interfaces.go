package main

import (
	"net"
	"net/netip"
	"strings"
	"sync/atomic"

	"tailscale.com/net/netmon"
)

// The app sandbox may deny the netlink queries behind net.Interfaces. The
// node then falls back to the network the system reported last, as
// Tailscale's Android app does with the interfaces Java gives it.

var systemNetwork atomic.Pointer[netmon.Interface]

func init() { netmon.RegisterInterfaceGetter(interfaces) }

func interfaces() ([]netmon.Interface, error) {
	ifs, err := net.Interfaces()
	if err == nil {
		out := make([]netmon.Interface, len(ifs))
		for i := range ifs {
			out[i].Interface = &ifs[i]
		}
		return out, nil
	}
	if sys := systemNetwork.Load(); sys != nil {
		return []netmon.Interface{*sys}, nil
	}
	return nil, err
}

// setSystemNetwork records the interface and prefixes ("10.0.0.2/24,...")
// the system reported; an empty name means offline.
func setSystemNetwork(name, prefixes string) {
	if name == "" {
		systemNetwork.Store(nil)
		return
	}
	var addrs []net.Addr
	for _, s := range strings.Split(prefixes, ",") {
		p, err := netip.ParsePrefix(strings.TrimSpace(s))
		if err != nil {
			continue // the system lists what it has; skip what it garbles
		}
		addrs = append(addrs, &net.IPNet{IP: p.Addr().AsSlice(), Mask: net.CIDRMask(p.Bits(), p.Addr().BitLen())})
	}
	systemNetwork.Store(&netmon.Interface{
		Interface: &net.Interface{Name: name, MTU: 1500, Flags: net.FlagUp | net.FlagRunning},
		AltAddrs:  addrs,
	})
}
