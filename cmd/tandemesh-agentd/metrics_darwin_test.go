//go:build darwin

package main

import "testing"

func TestIostatBusy(t *testing.T) {
	tests := []struct {
		name, out string
		busy      float64
		ok        bool
	}{
		{"last sample", "      cpu    load average\n us sy id   1m   5m   15m\n 25 19 56  6.41 8.26 9.51\n 27 21 52  6.41 8.26 9.51\n", 48, true},
		{"only the average since boot", "      cpu    load average\n us sy id   1m   5m   15m\n 25 19 56  6.41 8.26 9.51\n", 0, false},
		{"empty", "", 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			busy, ok := iostatBusy(tt.out)
			if busy != tt.busy || ok != tt.ok {
				t.Fatalf("got %v %v", busy, ok)
			}
		})
	}
}
