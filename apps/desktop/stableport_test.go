package main

import (
	"net"
	"testing"
)

func TestStablePortReusesRecordedPort(t *testing.T) {
	dir := t.TempDir()
	first, err := stablePort(dir, "desktop.port", 0)
	if err != nil {
		t.Fatal(err)
	}
	second, err := stablePort(dir, "desktop.port", 0)
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatalf("port changed between launches: %d then %d", first, second)
	}
}

func TestStablePortMovesOffTakenPort(t *testing.T) {
	taken, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	busy := taken.Addr().(*net.TCPAddr).Port
	port, err := stablePort(t.TempDir(), "desktop.port", busy)
	if err != nil {
		t.Fatal(err)
	}
	if port == busy {
		t.Fatalf("got the taken port %d", port)
	}
}
