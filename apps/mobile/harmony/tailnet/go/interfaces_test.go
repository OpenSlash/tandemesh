package main

import "testing"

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
