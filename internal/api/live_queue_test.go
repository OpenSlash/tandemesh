package api

import "testing"

func TestLiveQueueDispatchesOneAtATime(t *testing.T) {
	hub := newLiveHub()
	if position := hub.enqueue("host", []byte(`{"type":"input","payload":{"data":"one"}}`)); position != 1 {
		t.Fatalf("position = %d", position)
	}
	hub.enqueue("host", []byte(`{"type":"input","payload":{"data":"two"}}`))

	first, ok := hub.takeQueued("host")
	if !ok || first == "" {
		t.Fatal("expected first queued frame")
	}
	if _, ok := hub.takeQueued("host"); ok {
		t.Fatal("must not dispatch a second frame while one is in flight")
	}

	hub.idle("host")
	second, ok := hub.takeQueued("host")
	if !ok || second == first {
		t.Fatalf("second = %q, ok = %v", second, ok)
	}
}

func TestLiveQueueWaitsForTurn(t *testing.T) {
	hub := newLiveHub()
	hub.enqueue("host", []byte(`{"type":"input"}`))
	hub.setTurn("host", "turn-1")
	if _, ok := hub.takeQueued("host"); ok {
		t.Fatal("must not dispatch while a turn is running")
	}
}

// A session waiting on a permission says so until the request is answered;
// a turn under way reads as working.
func TestLiveActivity(t *testing.T) {
	hub := newLiveHub()
	hub.hosts["host"] = &liveHost{id: "host"}
	if got := hub.activity("host"); got != "" {
		t.Fatalf("idle activity = %q", got)
	}
	hub.setTurn("host", "turn-1")
	if got := hub.activity("host"); got != "working" {
		t.Fatalf("activity in a turn = %q", got)
	}
	hub.ask("host", "req-1")
	if got := hub.activity("host"); got != "waiting" {
		t.Fatalf("activity on a permission = %q", got)
	}
	hub.answer("host", "req-1")
	if got := hub.activity("host"); got != "working" {
		t.Fatalf("activity once answered = %q", got)
	}
	hub.ask("host", "req-2")
	hub.answer("host", "")
	hub.setTurn("host", "")
	if got := hub.activity("host"); got != "" {
		t.Fatalf("activity after the turn = %q", got)
	}
	if got := hub.activity("other"); got != "" {
		t.Fatalf("activity of an unknown host = %q", got)
	}
}
