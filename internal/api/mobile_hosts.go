package api

import (
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
)

// mobileHost is one address a phone can use to reach this plane. The desktop
// webview normally talks to 127.0.0.1, which is meaningless to another device,
// so pairing advertises every usable interface instead.
type mobileHost struct {
	URL  string `json:"url"`
	Host string `json:"host"`
	Kind string `json:"kind"`
	Name string `json:"name"`
	Port string `json:"port"`
	// Builtin marks the plane's own tailnet node: a machine without the
	// Tailscale app reaches it only with agentd's node.
	Builtin bool `json:"builtin,omitempty"`
}

func (s *Server) mobileHosts(r *http.Request) []mobileHost {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	// The desktop webview talks to the same-origin desktop proxy, whose port is
	// not reachable from a phone. Advertise the actual plane listener instead.
	port := requestPort(s.cfg.Listen)
	if port == "" {
		port = requestPort(r.Host)
	}
	if port == "" {
		port = "8080"
	}

	var hosts []mobileHost
	seen := map[string]bool{}
	add := func(host, kind, name string) {
		host = strings.TrimSpace(host)
		if isLoopbackHost(host) {
			return
		}
		url := scheme + "://" + net.JoinHostPort(host, port)
		if seen[url] {
			return
		}
		seen[url] = true
		hosts = append(hosts, mobileHost{URL: url, Host: host, Kind: kind, Name: name, Port: port})
	}

	// A configured public base URL wins over interface guessing. Keep its own
	// scheme and port so HTTPS relay/Tailscale endpoints work unchanged.
	if base := s.cfg.ExternalURL(); base != "" {
		if parsed, err := url.Parse(base); err == nil && parsed.Host != "" && !isLoopbackHost(parsed.Hostname()) {
			host := parsed.Hostname()
			kind := "custom"
			if isTailscaleIP(net.ParseIP(host)) {
				kind = "tailscale"
			}
			seen[base] = true
			hosts = append(hosts, mobileHost{
				URL:  base,
				Host: host,
				Kind: kind,
				Name: "Configured base URL",
				Port: parsed.Port(),
			})
		}
	}

	// The embedded tailnet node serves on its own port and scheme, so its
	// URLs are taken whole rather than built from the listen port.
	for _, base := range s.tailnetStatus(r).URLs {
		if seen[base] {
			continue
		}
		seen[base] = true
		parsed, err := url.Parse(base)
		if err != nil {
			continue
		}
		hosts = append(hosts, mobileHost{URL: base, Host: parsed.Hostname(), Kind: "tailscale", Name: "Tailscale (built in)", Port: parsed.Port(), Builtin: true})
	}

	// A plane listening on loopback only answers this computer; its LAN
	// addresses would only cost the phone a timeout each.
	if s.cfg.Loopback() {
		return sortHosts(hosts)
	}

	add(requestHostOnly(r.Host), "request", "This connection")

	ifaces, _ := net.Interfaces()
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		if isVirtualInterface(iface.Name) {
			continue
		}
		kind := "lan"
		name := iface.Name
		if isTailscaleInterface(iface.Name) {
			kind = "tailscale"
			name = "Tailscale"
		}
		addrs, _ := iface.Addrs()
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok || ipNet.IP.IsLoopback() || ipNet.IP.To4() == nil || ipNet.IP.IsLinkLocalUnicast() {
				continue
			}
			ip := ipNet.IP.String()
			add(ip, kind, name)
		}
	}

	return sortHosts(hosts)
}

func sortHosts(hosts []mobileHost) []mobileHost {
	rank := map[string]int{"lan": 0, "request": 1, "tailscale": 2, "custom": 3}
	sort.SliceStable(hosts, func(i, j int) bool {
		if rank[hosts[i].Kind] != rank[hosts[j].Kind] {
			return rank[hosts[i].Kind] < rank[hosts[j].Kind]
		}
		return hosts[i].URL < hosts[j].URL
	})
	return hosts
}

func (s *Server) safeMobileHosts(r *http.Request) (hosts []mobileHost) {
	defer func() {
		if recover() != nil {
			hosts = nil
		}
	}()
	hosts = s.mobileHosts(r)
	if len(hosts) > 8 {
		hosts = hosts[:8]
	}
	return hosts
}

func isLoopbackHost(host string) bool {
	host = strings.TrimSpace(strings.Trim(host, "[]"))
	if host == "" || strings.EqualFold(host, "localhost") || host == "0.0.0.0" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && (ip.IsLoopback() || ip.IsUnspecified())
}

func requestHostOnly(hostport string) string {
	hostport = strings.TrimSpace(hostport)
	if hostport == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(hostport); err == nil {
		return host
	}
	return strings.Trim(hostport, "[]")
}

func requestPort(hostport string) string {
	hostport = strings.TrimSpace(hostport)
	if hostport == "" {
		return ""
	}
	if _, port, err := net.SplitHostPort(hostport); err == nil {
		return port
	}
	return ""
}

func isVirtualInterface(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	for _, token := range []string{"vethernet", "wsl", "hyper-v", "docker", "vmware", "virtualbox", "vbox", "loopback"} {
		if strings.Contains(lower, token) {
			return true
		}
	}
	return false
}

func isTailscaleInterface(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	return lower == "tailscale" || strings.HasPrefix(lower, "tailscale ") || strings.HasPrefix(lower, "tailscale0")
}

func isTailscaleIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	_, cgnat, _ := net.ParseCIDR("100.64.0.0/10")
	return cgnat != nil && cgnat.Contains(ip)
}
