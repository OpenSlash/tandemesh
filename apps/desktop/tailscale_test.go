package main

import "testing"

// With the embedded tailnet node on, phones reach the plane over the tailnet,
// so it stays off the LAN unless TANDEMESH_LAN says otherwise.
func TestListenAddr(t *testing.T) {
	cases := []struct {
		lan       string
		tailscale bool
		want      string
	}{
		{"", false, "0.0.0.0"},
		{"", true, "127.0.0.1"},
		{"0", false, "127.0.0.1"},
		{"1", true, "0.0.0.0"},
	}
	for _, tc := range cases {
		t.Setenv("TANDEMESH_LAN", tc.lan)
		if got := listenAddr(tc.tailscale); got != tc.want {
			t.Errorf("LAN=%q tailscale=%v: %s, want %s", tc.lan, tc.tailscale, got, tc.want)
		}
	}
}

func TestSetTailscaleRejectsBadControlURL(t *testing.T) {
	p := newPlaneRuntime(t.TempDir(), planeSecrets{}, "")
	for _, bad := range []string{"headscale.example.com", "ftp://h.example", "https://"} {
		if err := p.setTailscale(tailscaleSetting{Enabled: true, ControlURL: bad}); err == nil {
			t.Errorf("control URL %q accepted", bad)
		}
	}
}
