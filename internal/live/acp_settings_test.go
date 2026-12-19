package live

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/OpenSlash/agent-bridge/protocol"
)

type configurableACP struct {
	fakeACP
	applied acpChoice
}

func (f *configurableACP) SetACPSetting(kind, id, value string) error {
	if value == "rejected" {
		return fmt.Errorf("private detail")
	}
	f.applied = acpChoice{kind, id, value}
	return nil
}

func selection() protocol.Message {
	return protocol.Message{Type: protocol.TypeSessionConfig, Payload: map[string]any{"acp_setting": acpChoice{"select", "style", "plan"}}}
}

func TestACPSelectionRouting(t *testing.T) {
	b := New(Config{}, nil)
	f := &configurableACP{}
	b.session = f
	if err := b.HandleMessage(selection()); err != nil || f.applied != (acpChoice{"select", "style", "plan"}) {
		t.Fatalf("choice=%+v err=%v", f.applied, err)
	}
	var failures int
	b.SetExternalSink(func(m protocol.Message) {
		if m.Type != "acp-setting-error" || strings.Contains(fmt.Sprint(m.Payload), "private detail") {
			t.Fatal(m)
		}
		failures++
	})
	for _, payload := range []map[string]any{
		{"acp_setting": f.applied, "permission_mode": "plan"}, {"acp_setting": nil},
		{"acp_setting": acpChoice{"text", "style", "other"}}, {"acp_setting": acpChoice{"select", "style", "rejected"}},
	} {
		if err := b.HandleMessage(protocol.Message{Type: protocol.TypeSessionConfig, Payload: payload}); err != errSettingNotConfirmed {
			t.Fatalf("expected generic failure, got %v", err)
		}
	}
	b.session = &fakeACP{}
	if err := b.HandleMessage(selection()); err == nil || failures != 5 || len(b.History()) != 0 {
		t.Fatalf("legacy=%v failures=%d", err, failures)
	}
}

// The same test runs against the pinned module and an upgraded agent-bridge.
func TestACPSelectionPipe(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TD_ACP_SELECTION_HELPER", "1")
	b := New(Config{Transport: "acp", Command: exe, Args: []string{"-test.run=^TestACPSelectionHelper$"}, WorkingDir: t.TempDir()}, nil)
	if err := b.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := b.Stop(); err != nil {
			t.Error(err)
		}
	})
	current := func() string {
		var value string
		for _, m := range b.History() {
			if m.Type != protocol.TypeKeepalive {
				continue
			}
			data, err := json.Marshal(m.Payload)
			if err != nil {
				t.Fatal(err)
			}
			var p struct {
				Settings []struct{ Current string } `json:"acp_settings"`
			}
			if err := json.Unmarshal(data, &p); err != nil {
				t.Fatal(err)
			}
			if len(p.Settings) > 0 {
				value = p.Settings[0].Current
			}
		}
		return value
	}
	before := current()
	err = b.HandleMessage(selection())
	if _, ok := b.currentSession().(acpSettings); ok {
		if err != nil || before != "ask" || current() != "plan" {
			t.Fatalf("before=%s after=%s err=%v", before, current(), err)
		}
	} else if before != "" || err == nil {
		t.Fatalf("old bridge advertised settings or accepted request: %q %v", before, err)
	}
}

func TestACPSelectionHelper(t *testing.T) {
	if os.Getenv("TD_ACP_SELECTION_HELPER") != "1" {
		return
	}
	sc := bufio.NewScanner(os.Stdin)
	for sc.Scan() {
		var req struct {
			ID     json.RawMessage
			Method string
			Params struct{ ConfigID, Value, SessionID string }
		}
		if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
			t.Fatal(err)
		}
		result := `{"protocolVersion":1}`
		if req.Method == "session/new" || req.Method == "session/set_config_option" {
			current := "ask"
			if req.Method == "session/set_config_option" && req.Params.ConfigID == "style" && req.Params.SessionID == "s" && req.Params.Value == "plan" {
				current = "plan"
			}
			result = fmt.Sprintf(`{"sessionId":"s","configOptions":[{"id":"style","category":"mode","type":"select","currentValue":%q,"options":[{"value":"ask"},{"value":"plan"}]}]}`, current)
		}
		if _, err := fmt.Printf("{\"jsonrpc\":\"2.0\",\"id\":%s,\"result\":%s}\n", req.ID, result); err != nil {
			t.Fatal(err)
		}
	}
	os.Exit(0)
}
