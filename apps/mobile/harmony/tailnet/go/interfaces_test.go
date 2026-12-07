package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSetSystemNetwork(t *testing.T) {
	setSystemNetwork("wlan0", "192.168.1.20/24, fe80::1/64,bogus")
	sys := systemNetwork.Load()
	if sys == nil || sys.Name != "wlan0" {
		t.Fatalf("system network = %+v", sys)
	}
	addrs, err := sys.Addrs()
	if err != nil || len(addrs) != 2 || addrs[0].String() != "192.168.1.20/24" || addrs[1].String() != "fe80::1/64" {
		t.Fatalf("addrs = %v, %v", addrs, err)
	}
	setSystemNetwork("", "")
	if systemNetwork.Load() != nil {
		t.Fatal("offline should clear the system network")
	}
}

func TestSandboxEnv(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("TMPDIR", "/already/set")
	if err := sandboxEnv(dir); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("XDG_CACHE_HOME"); got != filepath.Join(dir, "cache") {
		t.Errorf("XDG_CACHE_HOME = %q", got)
	}
	if got := os.Getenv("TMPDIR"); got != "/already/set" {
		t.Errorf("TMPDIR = %q, want it kept", got)
	}
}
