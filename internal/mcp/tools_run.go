package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
)

// RunTools are a task run's tools about the run itself.
func RunTools(runID string) []Tool {
	return []Tool{{
		Name: "report_outcome",
		Description: "Say what came of this task before you finish. done: you did the work and a person should review it (the default if you never call this). " +
			"skipped: there was nothing to do, such as a repeated or unrelated event or work already handled; nothing is posted on the task. " +
			"handed_back: a person should take it from here, such as work outside what you may do, a decision only they can make or missing information. " +
			"Call it again to change your answer; the last one counts.",
		Schema: schema(map[string]any{
			"outcome": enum("what came of the task", "done", "skipped", "handed_back"),
			"reason":  str("one sentence for the person, in the task's language; required unless done"),
		}, "outcome"),
		Run: func(ctx context.Context, c Caller, args json.RawMessage) (any, error) {
			a, err := decode[struct {
				Outcome string `json:"outcome"`
				Reason  string `json:"reason"`
			}](args)
			if err != nil {
				return nil, err
			}
			if err := required("outcome", a.Outcome); err != nil {
				return nil, err
			}
			if a.Outcome != "done" && a.Reason == "" {
				return nil, errors.New("reason is required unless the outcome is done")
			}
			v, err := call(ctx, c, http.MethodPost, "/api/v1/runs/"+url.PathEscape(runID)+"/outcome", nil, map[string]any{"outcome": a.Outcome, "reason": a.Reason})
			return pick(v, "outcome", "reason"), err
		},
	}}
}
