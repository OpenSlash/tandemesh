package agent

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// promptText is the text of a prompt request.
func promptText(msg map[string]any) string {
	params, _ := msg["params"].(map[string]any)
	blocks, _ := params["prompt"].([]any)
	if len(blocks) == 0 {
		return ""
	}
	block, _ := blocks[0].(map[string]any)
	text, _ := block["text"].(string)
	return text
}

func TestMessageToAWorkingAgent(t *testing.T) {
	for _, tc := range []struct {
		name, steer, v2 string
		reported        string
		told            bool
	}{
		{"by the extension", "extension", "", domain.EventRunMessageDelivered, true},
		{"as another prompt", "prompt", "1", domain.EventRunMessageDelivered, true},
		{"not supported", "none", "", domain.EventRunMessageMissed, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			runner := NewACP(ACPConfig{
				Command: os.Args[0],
				Args:    []string{"-test.run=TestACPHelperProcess"},
				Env:     []string{"GO_WANT_ACP_HELPER=1", "GO_WANT_ACP_STEER=" + tc.steer, "GO_WANT_ACP_V2=" + tc.v2},
				Timeout: 20 * time.Second,
			})
			messages := make(chan Message, 1)
			messages <- Message{ID: "msg_1", Text: "use the other file"}
			told, reported := false, map[string]any{}
			res, err := runner.Run(context.Background(), Spec{RunID: "run_told", Prompt: "hello", Workdir: t.TempDir(), Messages: messages}, func(ev Event) {
				told = told || ev.Payload["text"] == "told=use the other file"
				if ev.Type == domain.EventRunMessageDelivered || ev.Type == domain.EventRunMessageMissed {
					reported[ev.Type] = ev.Payload["id"]
				}
			})
			if err != nil || res.Status != "succeeded" {
				t.Fatalf("result = %+v, %v", res, err)
			}
			if told != tc.told || len(reported) != 1 || reported[tc.reported] != "msg_1" {
				t.Fatalf("told = %v, reported = %v", told, reported)
			}
		})
	}
}

// A message nobody sends must not hold up the end of a run.
func TestNoMessages(t *testing.T) {
	runner := NewACP(ACPConfig{
		Command: os.Args[0],
		Args:    []string{"-test.run=TestACPHelperProcess"},
		Env:     []string{"GO_WANT_ACP_HELPER=1", "GO_WANT_ACP_V2=1"},
		Timeout: 10 * time.Second,
	})
	start := time.Now()
	res, err := runner.Run(context.Background(), Spec{RunID: "run_alone", Prompt: "hello", Workdir: t.TempDir()}, func(Event) {})
	if err != nil || res.Status != "succeeded" || time.Since(start) > 4*time.Second {
		t.Fatalf("result = %+v, %v after %s", res, err, time.Since(start))
	}
}
