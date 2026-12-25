package agent

import (
	"os"
	"strings"
	"testing"
	"time"
)

// offeredModels is how the test agent lists its models.
func offeredModels() map[string]any {
	switch os.Getenv("GO_WANT_ACP_MODELS") {
	case "config":
		return map[string]any{"configOptions": []any{
			map[string]any{"id": "fast", "category": "speed", "type": "boolean", "currentValue": false},
			map[string]any{"id": "model", "category": "model", "type": "select", "currentValue": "small",
				"options": []any{map[string]any{"name": "All", "options": []any{map[string]any{"value": "small"}, map[string]any{"value": "large"}}}}},
		}}
	case "list":
		return map[string]any{"models": map[string]any{"currentModelId": "small",
			"availableModels": []any{map[string]any{"modelId": "small"}, map[string]any{"modelId": "large"}}}}
	}
	return map[string]any{}
}

func TestRunUsesItsModel(t *testing.T) {
	for name, tc := range map[string]struct{ offer, session, model, want, fails string }{
		"a config option":    {offer: "config", model: "large", want: "model=large"},
		"a models list":      {offer: "list", model: "large", want: "model=large"},
		"a resumed session":  {offer: "config", session: "sess_test", model: "large", want: "model=large"},
		"the agent's own":    {offer: "config", want: "model=small"},
		"resumed, unlisted":  {offer: "none", session: "sess_test", model: "large", want: "model=small"},
		"one it lacks":       {offer: "config", model: "gone", fails: "does not offer this model: gone; it offers small, large"},
		"no models to offer": {offer: "none", model: "large", fails: "does not let Tandemesh choose its model"},
	} {
		t.Run(name, func(t *testing.T) {
			said := ""
			runner := NewACP(ACPConfig{
				Command: os.Args[0],
				Args:    []string{"-test.run=TestACPHelperProcess"},
				Env:     []string{"GO_WANT_ACP_HELPER=1", "GO_WANT_ACP_LOAD=1", "GO_WANT_ACP_MODELS=" + tc.offer},
				Timeout: 10 * time.Second,
			})
			res, err := runner.Run(t.Context(), Spec{RunID: "run_model", SessionID: tc.session, Model: tc.model, Prompt: "hi", Workdir: t.TempDir()}, func(ev Event) {
				if text, _ := ev.Payload["text"].(string); ev.Type == "agent.message" {
					said += text + "\n"
				}
			})
			if err != nil {
				t.Fatal(err)
			}
			if tc.fails != "" {
				if res.Status != "failed" || res.Code != "E_AGENT_MODEL" || !strings.Contains(res.Message, tc.fails) {
					t.Fatalf("run = %+v", res)
				}
				return
			}
			if res.Status != "succeeded" || !strings.Contains(said, tc.want+"\n") {
				t.Fatalf("run = %+v, said %q", res, said)
			}
		})
	}
}

func TestChatChangesModelInPlace(t *testing.T) {
	t.Cleanup(CloseWarm)
	runner := NewACP(ACPConfig{
		Command: os.Args[0],
		Args:    []string{"-test.run=TestACPHelperProcess"},
		Env:     []string{"GO_WANT_ACP_HELPER=1", "GO_WANT_ACP_PID=1", "GO_WANT_ACP_MODELS=config"},
		Timeout: 10 * time.Second,
	})
	dir, session, pid := t.TempDir(), "", ""
	for i, tc := range []struct{ model, want string }{{"", "small"}, {"large", "large"}, {"large", "large"}, {"", "small"}} {
		said := ""
		res, err := runner.Run(t.Context(), Spec{RunID: "run", ChatID: "chat", SessionID: session, Model: tc.model, Prompt: "hi", Workdir: dir}, func(ev Event) {
			if ev.Type == "agent.session.started" {
				session, _ = ev.Payload["sessionId"].(string)
			}
			if text, _ := ev.Payload["text"].(string); ev.Type == "agent.message" {
				said += text + "\n"
			}
		})
		if err != nil || res.Status != "succeeded" || !strings.Contains(said, "model="+tc.want+"\n") {
			t.Fatalf("turn %d: %+v, %v, said %q", i, res, err, said)
		}
		_, after, _ := strings.Cut(said, "pid=")
		now, _, _ := strings.Cut(after, "\n")
		if pid != "" && now != pid {
			t.Fatalf("turn %d started another process", i)
		}
		pid = now
	}
}

func TestProbeReportsModels(t *testing.T) {
	for _, offer := range []string{"config", "list", "none"} {
		res, err := ProbeACP(t.Context(), ACPBackendSpec{
			Command: os.Args[0],
			Args:    []string{"-test.run=TestACPHelperProcess"},
			Env:     []string{"GO_WANT_ACP_HELPER=1", "GO_WANT_ACP_MODELS=" + offer},
		}, 10*time.Second)
		want := 2
		if offer == "none" {
			want = 0
		}
		if err != nil || len(res.Models) != want || (res.DefaultModel == "small") != (want > 0) {
			t.Errorf("%s: %+v, %v", offer, res, err)
		}
	}
	// An agent that opens no session, as before signing in, is not broken.
	res, err := ProbeACP(t.Context(), ACPBackendSpec{
		Command: os.Args[0],
		Args:    []string{"-test.run=TestACPHelperProcess"},
		Env:     []string{"GO_WANT_ACP_HELPER=1", "GO_WANT_ACP_BROKEN=1"},
	}, 10*time.Second)
	if err != nil || res.LoadSession == nil || len(res.Models) != 0 {
		t.Errorf("no session: %+v, %v", res, err)
	}
}
