package api

import "testing"

// A polled event whose claim another delivery took over stays for the next
// poll, like one waiting on a busy group: should the other delivery fail,
// passing it would leave the revision with no run.
func TestPollRetriesBusyGroupsAndLostClaims(t *testing.T) {
	for reason, want := range map[string]bool{
		"GROUP_BUSY": true, "CLAIM_LOST": true,
		"DEBOUNCED": false, "SKIP_TRIGGER": false, "NO_AGENT": false,
	} {
		if got := pollRetries(reason); got != want {
			t.Errorf("pollRetries(%q) = %v, want %v", reason, got, want)
		}
	}
}
