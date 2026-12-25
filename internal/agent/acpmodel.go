package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/OpenSlash/agent-bridge/acp"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// sessionModels is what an agent offers in one session, and what it uses.
type sessionModels struct {
	// option is the config option that sets it; empty for agents with the
	// older models list.
	option  string
	offered []domain.RuntimeModel
	// first is the one in use when the session was opened.
	first, current string
}

// modelsOf reads an agent's answer to opening a session. Only what can be
// read counts; an agent need not offer a choice.
func modelsOf(opened json.RawMessage) sessionModels {
	var offer struct {
		ConfigOptions []json.RawMessage `json:"configOptions"`
		Models        struct {
			Current   string `json:"currentModelId"`
			Available []struct {
				ID   string `json:"modelId"`
				Name string `json:"name"`
			} `json:"availableModels"`
		} `json:"models"`
	}
	_ = json.Unmarshal(opened, &offer)
	for _, raw := range offer.ConfigOptions {
		var opt struct {
			ID       string          `json:"id"`
			ConfigID string          `json:"configId"` // older adapters
			Category string          `json:"category"`
			Current  string          `json:"currentValue"`
			Options  json.RawMessage `json:"options"`
		}
		// Options of other kinds may hold other types.
		if json.Unmarshal(raw, &opt) != nil || opt.Category != "model" {
			continue
		}
		if opt.ID == "" {
			opt.ID = opt.ConfigID
		}
		return sessionModels{option: opt.ID, offered: optionModels(opt.Options), first: opt.Current, current: opt.Current}
	}
	out := sessionModels{first: offer.Models.Current, current: offer.Models.Current}
	for _, m := range offer.Models.Available {
		out.offered = append(out.offered, domain.RuntimeModel{ID: m.ID, Name: m.Name})
	}
	return out
}

// optionModels lists a select option's values, flat or grouped.
func optionModels(raw json.RawMessage) []domain.RuntimeModel {
	var items []struct {
		Value   string          `json:"value"`
		Name    string          `json:"name"`
		Options json.RawMessage `json:"options"`
	}
	if json.Unmarshal(raw, &items) != nil {
		return nil
	}
	var out []domain.RuntimeModel
	for _, it := range items {
		if it.Value != "" {
			out = append(out, domain.RuntimeModel{ID: it.Value, Name: it.Name})
		}
		out = append(out, optionModels(it.Options)...)
	}
	return out
}

var (
	errNoModels        = errors.New("this agent does not let Tandemesh choose its model; set the agent back to its default model")
	errModelNotOffered = errors.New("the agent does not offer this model")
)

// use moves the session to model, or back to the one it was opened with. A
// model the agent does not offer is an error, as going on with another one
// would go unnoticed.
func (m *sessionModels) use(ctx context.Context, client *acp.Client, sessionID, model string) error {
	if model == "" {
		model = m.first
	}
	if model == m.current {
		return nil
	}
	if len(m.offered) == 0 {
		return errNoModels
	}
	if !slices.ContainsFunc(m.offered, func(o domain.RuntimeModel) bool { return o.ID == model }) {
		ids := make([]string, len(m.offered))
		for i, o := range m.offered {
			ids[i] = o.ID
		}
		return fmt.Errorf("%w: %s; it offers %s", errModelNotOffered, model, strings.Join(ids, ", "))
	}
	method, params := "session/set_model", map[string]any{"sessionId": sessionID, "modelId": model}
	if m.option != "" {
		method, params = "session/set_config_option", map[string]any{"sessionId": sessionID, "configId": m.option, "type": "id", "value": model}
	}
	if _, err := client.Call(ctx, method, params, 30*time.Second); err != nil {
		return fmt.Errorf("switch to the model %s: %w", model, err)
	}
	m.current = model
	return nil
}
