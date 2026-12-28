package agent

import (
	"context"
	"encoding/json"
	"strings"
	"sync"

	"github.com/OpenSlash/tandemesh/internal/brand"
)

// Codex does not stand still while a command waits for its approval: it does
// something else, takes the silence for a fault, and finds another way. So
// the hook answers at once that a person was asked, and Codex is told of the
// decision once there is one, in a turn of its own if it is done by then.

// codexAsks are the approvals one run waits for.
type codexAsks struct {
	runCtx context.Context
	spec   Spec

	mu      sync.Mutex
	waiting map[string]bool
	granted map[string]bool // approved, and not run yet
	decided []string        // what Codex has yet to be told
	news    chan struct{}   // something was decided
}

func newCodexAsks(runCtx context.Context, spec Spec) *codexAsks {
	return &codexAsks{runCtx: runCtx, spec: spec, waiting: map[string]bool{}, granted: map[string]bool{}, news: make(chan struct{}, 1)}
}

// call applies the run's approval policy to one of Codex's tool calls. An
// approval is good for one call.
func (a *codexAsks) call(_ context.Context, tool string, input json.RawMessage) (allow bool, reason string) {
	name, command, names := describeCodexCall(tool, input)
	if !ShouldAsk(names+" "+command, a.spec.AskTools) && !(tool == "Bash" && shellStandsFor(a.spec.AskTools)) {
		return true, ""
	}
	key := name + "\x00" + command
	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case a.granted[key]:
		delete(a.granted, key)
		return true, ""
	case a.waiting[key]:
		return false, "The user has not decided on this yet, and it did not run. " + whileWaiting
	}
	a.waiting[key] = true
	go a.ask(key, name, command)
	return false, "This needs the user's approval. They were just asked in " + brand.Name + ", and it did not run. " + whileWaiting
}

const whileWaiting = "This is not a fault: do not try it again, and do not do the same in another way. " +
	"Go on with what does not depend on it. If nothing is left, end your turn; you will get a message with the decision, however long it takes."

func (a *codexAsks) ask(key, name, command string) {
	allow, err := a.spec.Approve(a.runCtx, name, command, RiskFor(command))
	if a.runCtx.Err() != nil {
		return
	}
	what := name + ":\n" + command
	switch {
	case err != nil:
		what = "The user could not be asked about this, so it is not approved (" + err.Error() + "). Do not do the same in another way.\n" + what
	case allow:
		what = "The user approved this. If you still need it, run it now exactly as it stands here; the approval is good for one call.\n" + what
	default:
		what = "The user did not approve this. Do not do the same in another way.\n" + what
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.waiting, key)
	if allow && err == nil {
		a.granted[key] = true
	}
	a.decided = append(a.decided, what)
	select {
	case a.news <- struct{}{}:
	default: // the news of an earlier one covers it
	}
}

// take returns what Codex has yet to be told, and whether approvals are still
// open.
func (a *codexAsks) take() (news string, open bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	news = strings.Join(a.decided, "\n\n")
	a.decided = nil
	return news, len(a.waiting) > 0
}

// putBack keeps news that did not reach Codex for its next turn.
func (a *codexAsks) putBack(news string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.decided = append([]string{news}, a.decided...)
}

// next waits for what Codex has to hear after its turn: a decision, or a
// message from the user. It is empty once nothing is open.
func (a *codexAsks) next(ctx context.Context, messages <-chan Message) (news string, from *Message) {
	for {
		news, open := a.take()
		if news != "" || !open {
			return news, nil
		}
		select {
		case <-ctx.Done():
			return "", nil
		case <-a.news:
		case m := <-messages:
			return m.Text, &m
		}
	}
}
