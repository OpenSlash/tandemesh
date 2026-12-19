package live

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/OpenSlash/agent-bridge/protocol"
)

var errSettingNotConfirmed = errors.New("ACP setting not confirmed")

// Older bridge releases expose only SetModel. They never advertise acp_settings.
type acpSettings interface {
	SetACPSetting(kind, id, value string) error
}

type acpChoice struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Value string `json:"value"`
}

// Keep the extension independent of native permission/sandbox controls. One
// selection per frame prevents the caller from assuming partial success.
func (b *Bridge) sessionConfig(raw json.RawMessage) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return fmt.Errorf("parse session config: %w", err)
	}
	if choice, ok := fields["acp_setting"]; ok {
		err := b.applyACPChoice(choice, len(fields))
		if err != nil {
			// Tunnel errors otherwise go only to agentd's log. Never forward an
			// adapter error containing raw settings or store it as a chat message.
			b.reply(protocol.Message{Type: "acp-setting-error", Payload: protocol.ErrorPayload{Code: "E_ACP_SETTING", Message: errSettingNotConfirmed.Error()}})
			return errSettingNotConfirmed
		}
		return nil
	}
	var cfg protocol.SessionConfigPayload
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return fmt.Errorf("parse session config: %w", err)
	}
	return b.applyConfig(cfg)
}

func (b *Bridge) applyACPChoice(raw json.RawMessage, fields int) error {
	var choice acpChoice
	if err := json.Unmarshal(raw, &choice); err != nil {
		return fmt.Errorf("read ACP selection: %w", err)
	}
	if fields != 1 || choice.ID == "" || choice.Value == "" {
		return fmt.Errorf("expected a single ACP selection")
	}
	switch choice.Kind {
	case "mode", "select", "boolean":
	default:
		return fmt.Errorf("unsupported ACP setting kind")
	}
	session, ok := b.currentSession().(acpSettings)
	if !ok {
		return fmt.Errorf("this session cannot switch ACP settings")
	}
	if err := session.SetACPSetting(choice.Kind, choice.ID, choice.Value); err != nil {
		return fmt.Errorf("apply ACP selection: %w", err)
	}
	return nil
}
