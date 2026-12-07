package main

import (
	"net"
	"net/netip"
	"strings"
	"sync/atomic"

	"tailscale.com/net/netmon"
)

// The app sandbox denies the netlink queries behind net.Interfaces. The node
// then uses the network the system reported last, as Tailscale's Android app
// does with the interfaces Java gives it, or, before the first report, the
// addresses the kernel would send from.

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
	if sys := routedNetwork(); sys != nil {
		return []netmon.Interface{*sys}, nil
	}
	return nil, err
}

// routedNetwork asks the kernel which source addresses it would use to reach
// the internet. Connecting a UDP socket sends nothing and needs no netlink.
func routedNetwork() *netmon.Interface {
	var addrs []net.Addr
	for _, probe := range []struct{ network, addr string }{
		{"udp4", "192.0.2.1:9"},     // TEST-NET-1; only routed, never reached
		{"udp6", "[2001:db8::1]:9"}, // documentation prefix, likewise
	} {
		c, err := net.Dial(probe.network, probe.addr)
		if err != nil {
			continue // no route for this family
		}
		ip := c.LocalAddr().(*net.UDPAddr).IP
		_ = c.Close() // a connected UDP socket holds nothing worth reporting
		bits := 8 * len(ip)
		if ip4 := ip.To4(); ip4 != nil {
			ip, bits = ip4, 32
		}
		addrs = append(addrs, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
	}
	if len(addrs) == 0 {
		return nil
	}
	return &netmon.Interface{
		Interface: &net.Interface{Name: "routed", MTU: 1500, Flags: net.FlagUp | net.FlagRunning},
		AltAddrs:  addrs,
	}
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
