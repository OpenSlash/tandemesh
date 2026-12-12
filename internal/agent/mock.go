package agent

import (
	"context"
	"strings"
	"time"
)

// Mock is a deterministic runner used for local development, demos and CI.
// It never calls a real agent CLI and never touches the network.
type Mock struct {
	StepDelay time.Duration
}

// NewMock creates a mock runner. A zero delay defaults to 500 ms per step.
func NewMock(delay time.Duration) *Mock {
	if delay <= 0 {
		delay = 500 * time.Millisecond
	}
	return &Mock{StepDelay: delay}
}

// Name implements Runner.
func (m *Mock) Name() string { return "mock" }

// Run implements Runner.
func (m *Mock) Run(ctx context.Context, spec Spec, emit Emitter) (Result, error) {
	// The mock keeps sessions like an ACP agent that declares loadSession:
	// a known session id loads, so resume can be tested end to end.
	if spec.Resume && spec.SessionID != "" {
		emit(Event{Type: "run.resumed", Payload: map[string]any{"sessionId": spec.SessionID}})
	}
	sessionID := spec.SessionID
	if sessionID == "" {
		sessionID = "mock_" + spec.RunID
	}
	emit(Event{Type: "agent.session.started", Payload: map[string]any{"sessionId": sessionID, "resumed": spec.SessionID != ""}})
	if strings.Contains(spec.Prompt, "[[ask]]") && spec.Ask != nil {
		emit(Event{Type: "agent.message", Payload: map[string]any{"text": "mock agent needs input"}})
		answer, err := spec.Ask(ctx, "Which branch should I use?", []string{"main", "release"})
		if err != nil {
			return Result{Status: "failed", Code: "E_QUESTION", Message: err.Error()}, nil
		}
		emit(Event{Type: "agent.message", Payload: map[string]any{"text": "mock answer: " + answer}})
	}
	// Like an ACP agent, the mock announces its tool call, then asks before
	// running it when the agent's approval policy names the tool, so demos
	// show an approval with its context in the transcript.
	step := func(ev Event) bool {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(m.StepDelay):
			emit(ev)
			return true
		}
	}
	cancelled := func() Result { return Result{Status: "failed", Code: "E_CANCELLED", Message: ctx.Err().Error()} }
	if !step(Event{Type: "agent.message", Payload: map[string]any{"text": "I'll run the test suite first.", "runId": spec.RunID}}) ||
		!step(Event{Type: "tool.call", Payload: map[string]any{"name": "bash", "args": "go test ./..."}}) {
		return cancelled(), nil
	}
	result := Event{Type: "tool.result", Payload: map[string]any{"status": "ok", "durationMs": 120}}
	done := "All tests pass. The change is ready for review."
	if spec.Approve != nil && ShouldAsk("bash", spec.AskTools) {
		ok, err := spec.Approve(ctx, "bash", "go test ./...", RiskFor("bash"))
		if err != nil || !ok {
			result = Event{Type: "tool.result", Payload: map[string]any{"status": "denied"}}
			done = "Skipped the tests, as asked. Nothing else changed."
		}
	}
	if !step(result) || !step(Event{Type: "agent.message", Payload: map[string]any{"text": done}}) {
		return cancelled(), nil
	}
	return Result{Status: "succeeded"}, nil
}
