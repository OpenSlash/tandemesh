package linear

import (
	"testing"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func TestPickState(t *testing.T) {
	states := []integration.State{
		{ID: "s1", Name: "Backlog", Group: "backlog"},
		{ID: "s2", Name: "Todo", Group: "unstarted"},
		{ID: "s3", Name: "In Review", Group: "started"},
		{ID: "s4", Name: "Done", Group: "completed"},
		{ID: "s5", Name: "Canceled", Group: "canceled"},
	}
	for to, want := range map[string]string{
		"s3": "s3", "in review": "s3", "done": "s4", "closed": "s4",
		"in_progress": "s3", "todo": "s2", "cancelled": "s5", "backlog": "s1", "nope": "",
	} {
		if got := pickState(states, to); got != want {
			t.Errorf("pickState(%q) = %q, want %q", to, got, want)
		}
	}
}
