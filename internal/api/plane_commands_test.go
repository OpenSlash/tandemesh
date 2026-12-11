package api

import (
	"net/http"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/assistant"
)

// An assistant run reads untrusted content, so it may not save commands
// that run on the plane; it may still edit what does not add one.
func TestAssistantCannotSavePlaneCommands(t *testing.T) {
	ts, _ := newAssistantPlane(t)
	token, err := assistant.Issue([]byte("plane-session-key"), assistant.Claims{User: "me"}, time.Now(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	auto := map[string]any{"name": "a", "agentId": "claude", "schedule": "0 9 * * *", "precheck": "true"}
	if status, _ := call(t, http.MethodPost, ts.URL+"/api/v1/automations", token, auto); status != http.StatusForbidden {
		t.Fatalf("assistant precheck = %d, want 403", status)
	}
	delete(auto, "precheck")
	status, a := call(t, http.MethodPost, ts.URL+"/api/v1/automations", token, auto)
	if status != http.StatusCreated {
		t.Fatalf("assistant automation without precheck = %d %v", status, a)
	}
	if status, _ := call(t, http.MethodPut, ts.URL+"/api/v1/automations/"+a["id"].(string), token, map[string]any{"precheck": "id"}); status != http.StatusForbidden {
		t.Fatalf("assistant adds precheck = %d, want 403", status)
	}
}
