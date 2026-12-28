package api

import (
	"testing"
	"time"
)

func TestApprovalLastsAsLongAsTheMachineWaits(t *testing.T) {
	for ttl, want := range map[string]time.Duration{
		"24h0m0s": 24 * time.Hour,
		"15m":     15 * time.Minute,
		"":        15 * time.Minute, // an older agentd over the WebSocket
		"soon":    15 * time.Minute,
		"-1h":     15 * time.Minute,
	} {
		if got := approvalTTLOf(ttl); got != want {
			t.Errorf("approvalTTLOf(%q) = %s, want %s", ttl, got, want)
		}
	}
}
