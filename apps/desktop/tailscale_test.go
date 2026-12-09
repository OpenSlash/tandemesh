package main

import (
	"context"
	"errors"
	"strings"
	"testing"
)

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

func TestTailnetTarget(t *testing.T) {
	cases := []struct{ in, want string }{
		{"http://100.64.0.1", "100.64.0.1:80"},
		{"http://100.64.0.1:56059/", "100.64.0.1:56059"},
		{"http://studio.tail1234.ts.net:8080", "studio.tail1234.ts.net:8080"},
	}
	for _, tc := range cases {
		if got, err := tailnetTarget(tc.in); err != nil || got != tc.want {
			t.Errorf("%s: %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
	for _, bad := range []string{"https://studio.tail1234.ts.net", "http://100.64.0.1/plane", "100.64.0.1"} {
		if _, err := tailnetTarget(bad); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}

func TestTailnetHostnameMatchesAgentd(t *testing.T) {
	for in, want := range map[string]string{"Team-MacBook-Air": "tandemesh-team-macbook-air", "studio.local": "tandemesh-studio", "---": "tandemesh"} {
		if got := tailnetHostname(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// A remote plane over the tailnet is not tried until the node is signed in,
// so the user sees what to do instead of a connection error.
func TestProbeWaitsForTailnetSignIn(t *testing.T) {
	cfg := planeConfig{Mode: "remote", URL: "http://100.64.0.1:56059", RemoteTailscale: tailscaleSetting{Enabled: true}}
	if _, _, err := probePlane(context.Background(), cfg); !errors.Is(err, errTailnetNotReady) {
		t.Fatalf("probe: %v, want errTailnetNotReady", err)
	}
}

// Turning the node on from the onboarding form must not save a choice, or
// the next launch would skip onboarding.
func TestRemoteTailscaleBeforeChoiceSavesNothing(t *testing.T) {
	dir := t.TempDir()
	p := newPlaneRuntime(dir, planeSecrets{}, "")
	if err := p.setRemoteTailscale(tailscaleSetting{ControlURL: "https://headscale.example.com"}); err != nil {
		t.Fatal(err)
	}
	if _, configured := loadPlaneConfig(dir); configured {
		t.Fatal("onboarding would be skipped")
	}
	if got := p.status().RemoteTailscale.ControlURL; got != "https://headscale.example.com" {
		t.Fatalf("control URL %q not kept", got)
	}
	if err := p.setRemoteTailscale(tailscaleSetting{ControlURL: "headscale"}); err == nil {
		t.Fatal("bad control URL accepted")
	}
}

func TestValidHostname(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		ok       bool
	}{
		{"", "", true},
		{" Team-Air ", "team-air", true},
		{"a", "a", true},
		{"-air", "", false},
		{"air-", "", false},
		{"air.local", "", false},
		{"air laptop", "", false},
		{strings.Repeat("a", 64), "", false},
	} {
		got, err := validHostname(tc.in)
		if (err == nil) != tc.ok || (tc.ok && got != tc.want) {
			t.Errorf("validHostname(%q) = %q, %v", tc.in, got, err)
		}
	}
}
