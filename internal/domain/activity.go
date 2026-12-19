package domain

import "strings"

// DirectActivity is a display-only snapshot, never an instruction or approval.
// An id is local to a conversation and a revision replaces its predecessor.
type DirectActivity struct {
	ID       string         `json:"id"`
	Revision int            `json:"revision"`
	Source   string         `json:"source"`
	Kind     string         `json:"kind"`
	Title    string         `json:"title,omitempty"`
	Status   string         `json:"status,omitempty"`
	ExitCode *int           `json:"exitCode,omitempty"`
	Steps    []ActivityStep `json:"steps,omitempty"`
}

type ActivityStep struct {
	Text   string `json:"text"`
	Status string `json:"status"`
}

func (a DirectActivity) Valid() bool {
	if len(a.ID) != 26 || a.Revision < 1 || (a.Source != "native" && a.Source != "codex" && a.Source != "acp") {
		return false
	}
	if a.Kind == "plan" {
		if len(a.Steps) > 64 || a.Status != "" || a.Title != "" || a.ExitCode != nil {
			return false
		}
		for _, step := range a.Steps {
			if strings.TrimSpace(step.Text) == "" || len(step.Text) > 512 || !activityStatus(step.Status) {
				return false
			}
		}
		return true
	}
	return (a.Kind == "tool" || a.Kind == "test") && len(a.Steps) == 0 && strings.TrimSpace(a.Title) != "" && len(a.Title) <= 256 && activityStatus(a.Status)
}

func activityStatus(status string) bool {
	switch status {
	case "pending", "started", "completed", "failed", "returned", "unknown":
		return true
	}
	return false
}
