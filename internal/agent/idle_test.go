package agent

import (
	"testing"
	"time"
)

func TestIdleWatch(t *testing.T) {
	w := newIdleWatch(time.Minute)
	start := w.last
	if w.idle(start.Add(59 * time.Second)) {
		t.Fatal("idle before the limit")
	}
	if !w.idle(start.Add(time.Minute)) {
		t.Fatal("not idle at the limit")
	}

	w.event(Event{Type: "tool.call", Payload: map[string]any{"toolCallId": "t1"}})
	if w.idle(time.Now().Add(time.Hour)) {
		t.Fatal("idle while a tool runs")
	}
	w.event(Event{Type: "tool.result", Payload: map[string]any{"toolCallId": "t1", "status": "in_progress"}})
	if w.idle(time.Now().Add(time.Hour)) {
		t.Fatal("idle while a tool reports progress")
	}
	w.event(Event{Type: "tool.result", Payload: map[string]any{"toolCallId": "t1", "status": "completed"}})
	if !w.idle(time.Now().Add(time.Hour)) {
		t.Fatal("not idle after the tool finished")
	}

	release := w.hold()
	if w.idle(time.Now().Add(time.Hour)) {
		t.Fatal("idle while waiting on a person")
	}
	release()
	if w.idle(time.Now().Add(30 * time.Second)) {
		t.Fatal("the answer did not count as activity")
	}
}
