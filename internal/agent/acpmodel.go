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
)

// useModel moves an open session to the model chosen for the run. opened is
// the agent's answer to opening it, which lists the models it offers: as a
// config option, or in the older models list. A model it does not offer is an
// error, as going on with another one would go unnoticed.
func useModel(ctx context.Context, client *acp.Client, sessionID, model string, opened json.RawMessage) error {
	var offer struct {
		ConfigOptions []json.RawMessage `json:"configOptions"`
		Models        struct {
			Current   string `json:"currentModelId"`
			Available []struct {
				ID string `json:"modelId"`
			} `json:"availableModels"`
		} `json:"models"`
	}
	// Only what can be read counts; the rest is "does not offer".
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
		if opt.Current == model {
			return nil
		}
		offered := optionValues(opt.Options)
		if !slices.Contains(offered, model) {
			return notOffered(model, offered)
		}
		_, err := client.Call(ctx, "session/set_config_option", map[string]any{"sessionId": sessionID, "configId": opt.ID, "type": "id", "value": model}, 30*time.Second)
		return err
	}
	if offer.Models.Current == model {
		return nil
	}
	offered := make([]string, 0, len(offer.Models.Available))
	for _, m := range offer.Models.Available {
		offered = append(offered, m.ID)
	}
	if !slices.Contains(offered, model) {
		return notOffered(model, offered)
	}
	_, err := client.Call(ctx, "session/set_model", map[string]any{"sessionId": sessionID, "modelId": model}, 30*time.Second)
	return err
}

var errNoModels = errors.New("this agent does not let Tandemesh choose its model; set the agent back to its default model")

func notOffered(model string, offered []string) error {
	if len(offered) == 0 {
		return errNoModels
	}
	return fmt.Errorf("the agent does not offer the model %q; it offers %s", model, strings.Join(offered, ", "))
}

// optionValues lists a select option's values, flat or grouped.
func optionValues(raw json.RawMessage) []string {
	var items []struct {
		Value   string          `json:"value"`
		Options json.RawMessage `json:"options"`
	}
	if json.Unmarshal(raw, &items) != nil {
		return nil
	}
	var out []string
	for _, it := range items {
		if it.Value != "" {
			out = append(out, it.Value)
		}
		out = append(out, optionValues(it.Options)...)
	}
	return out
}
