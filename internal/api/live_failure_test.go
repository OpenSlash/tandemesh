package api

import (
	"net/http"
	"strings"
	"testing"
)

func TestLiveStartupFailureClassifiesActiveWriter(t *testing.T) {
	status, code, message := liveStartupFailure("codex", "thread 01abc already has an active writer")
	if status != http.StatusLocked || code != "E_LOCKED" {
		t.Fatalf("status/code = %d/%s", status, code)
	}
	if !strings.Contains(message, "another Codex client") {
		t.Fatalf("message = %q", message)
	}
}

func TestLiveStartupFailureFallsBackToOutput(t *testing.T) {
	status, code, message := liveStartupFailure("codex", "Missing environment variable: DEEPSEEK_API_KEY")
	if status != http.StatusBadGateway || code != "E_LIVE" {
		t.Fatalf("status/code = %d/%s", status, code)
	}
	if !strings.Contains(message, "DEEPSEEK_API_KEY") {
		t.Fatalf("message = %q", message)
	}
}
