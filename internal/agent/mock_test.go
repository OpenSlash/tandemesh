package agent

import (
	"context"
	"testing"
	"time"
)

func TestMockEmitsEvents(t *testing.T) {
	r := NewMock(time.Millisecond)
	var got []string
	res, err := r.Run(context.Background(), Spec{RunID: "run_test"}, func(ev Event) {
		got = append(got, ev.Type)
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Status != "succeeded" {
		t.Fatalf("status = %q", res.Status)
	}
	want := []string{"agent.session.started", "agent.message", "tool.call", "tool.result", "agent.message"}
	if len(got) != len(want) {
		t.Fatalf("events = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("event %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestMockResumesKnownSession(t *testing.T) {
	var got []Event
	_, err := NewMock(time.Millisecond).Run(context.Background(), Spec{RunID: "run_test", SessionID: "mock_run_test", Resume: true}, func(ev Event) {
		got = append(got, ev)
	})
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Type != "run.resumed" || got[1].Payload["sessionId"] != "mock_run_test" || got[1].Payload["resumed"] != true {
		t.Fatalf("events = %+v", got[:2])
	}
}

func TestMockHonoursCancellation(t *testing.T) {
	r := NewMock(50 * time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res, err := r.Run(ctx, Spec{}, func(Event) {})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Code != "E_CANCELLED" {
		t.Fatalf("code = %q", res.Code)
	}
}

func TestMockAsksBeforeToolsInPolicy(t *testing.T) {
	cases := []struct {
		name     string
		ask      []string
		allow    bool
		asked    bool
		toolDone string
	}{
		{name: "not in policy", ask: nil, allow: true, asked: false, toolDone: "ok"},
		{name: "allowed", ask: []string{"bash"}, allow: true, asked: true, toolDone: "ok"},
		{name: "denied", ask: []string{"bash"}, allow: false, asked: true, toolDone: "denied"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			asked := false
			spec := Spec{RunID: "run_test", AskTools: tc.ask, Approve: func(context.Context, string, string, string) (bool, error) {
				asked = true
				return tc.allow, nil
			}}
			var status any
			res, err := NewMock(time.Millisecond).Run(context.Background(), spec, func(ev Event) {
				if ev.Type == "tool.result" {
					status = ev.Payload["status"]
				}
			})
			if err != nil || res.Status != "succeeded" {
				t.Fatalf("run: %v %+v", err, res)
			}
			if asked != tc.asked || status != tc.toolDone {
				t.Fatalf("asked = %v, tool result = %v", asked, status)
			}
		})
	}
}
