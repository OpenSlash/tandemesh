package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// heldAsks asks someone who answers once told to.
func heldAsks(t *testing.T) (asks *codexAsks, call func(string) (bool, string), decide chan bool) {
	decide = make(chan bool)
	asks = newCodexAsks(t.Context(), Spec{AskTools: []string{"npm"}, Approve: func(ctx context.Context, _, _, _ string) (bool, error) {
		select {
		case yes := <-decide:
			return yes, nil
		case <-ctx.Done():
			return false, ctx.Err()
		}
	}})
	return asks, func(command string) (bool, string) {
		input, _ := json.Marshal(map[string]string{"command": command})
		return asks.call(t.Context(), "Bash", input)
	}, decide
}

func TestCodexIsToldAtOnceThatItHasToWait(t *testing.T) {
	_, call, _ := heldAsks(t)
	if allow, reason := call("npm test"); allow || !strings.Contains(reason, "just asked") {
		t.Errorf("first call: allowed %v, %q", allow, reason)
	}
	if allow, reason := call("npm test"); allow || !strings.Contains(reason, "not decided") {
		t.Errorf("same call again: allowed %v, %q", allow, reason)
	}
	if allow, _ := call("ls"); !allow {
		t.Error("another command was held up")
	}
}

func TestAnApprovalIsGoodForOneCall(t *testing.T) {
	asks, call, decide := heldAsks(t)
	call("npm test")
	decide <- true
	news, _ := asks.next(t.Context(), nil)
	if !strings.Contains(news, "The user approved this.") || !strings.Contains(news, "npm test") {
		t.Errorf("news = %q", news)
	}
	if allow, _ := call("npm publish"); allow {
		t.Error("the approval let another command through")
	}
	if allow, _ := call("npm test"); !allow {
		t.Error("the approved command did not run")
	}
	if allow, _ := call("npm test"); allow {
		t.Error("the approved command ran twice")
	}
}

func TestADenialReachesCodex(t *testing.T) {
	asks, call, decide := heldAsks(t)
	call("npm test")
	decide <- false
	if news, _ := asks.next(t.Context(), nil); !strings.Contains(news, "did not approve") {
		t.Errorf("news = %q", news)
	}
	if allow, _ := call("npm test"); allow {
		t.Error("the denied command ran")
	}
}

func TestAMessageWakesCodexWhileItWaits(t *testing.T) {
	asks, call, _ := heldAsks(t)
	messages := make(chan Message, 1)
	messages <- Message{ID: "msg_1", Text: "leave the tests"}
	if news, _ := asks.next(t.Context(), messages); news != "" {
		t.Errorf("with nothing open it took %q", news)
	}
	call("npm test")
	if news, from := asks.next(t.Context(), messages); news != "leave the tests" || from == nil || from.ID != "msg_1" {
		t.Errorf("news = %q from %v", news, from)
	}
}
