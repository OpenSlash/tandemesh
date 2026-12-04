package main

import (
	"testing"

	"github.com/OpenSlash/agent-bridge/protocol"
)

func TestRelayKeepsFramesUntilAttached(t *testing.T) {
	r := &relay{backlog: []protocol.Message{{Type: "keepalive"}}}
	r.send(protocol.Message{Type: "text"})
	if len(r.backlog) != 2 {
		t.Fatalf("backlog = %d, want 2", len(r.backlog))
	}
	r.detach(nil)
	if r.tunnel != nil || len(r.backlog) != 2 {
		t.Fatal("detach without a tunnel changed the relay")
	}
}
