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
