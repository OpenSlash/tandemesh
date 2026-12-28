package agent

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/OpenSlash/agent-bridge/acp"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// Message is something a person tells an agent while it works.
type Message struct {
	ID   string
	Text string
}

// steerMethod is the ACP extension codex-acp and claude-agent-acp share for
// adding a message to the turn that runs.
const steerMethod = "_session/steering"

const (
	// steerTimeout is no limit of its own: an agent may take a message only
	// at its next step, and the run ends first.
	steerTimeout = 24 * time.Hour
	// steerRetry is how long a message waits when the agent says no turn
	// runs although ours does: it has only just been sent.
	steerRetry = time.Second
	// steerGrace is how long the end of a turn waits for a message on its way.
	steerGrace = 5 * time.Second
	// steerRestart is how soon after a turn an agent says that a message it
	// took too late started another one.
	steerRestart = 500 * time.Millisecond
)

var errSteerUnsupported = errors.New("the agent takes no messages while it works")

// steering adds a person's messages to the turn that runs.
type steering struct {
	conn     *acpConn
	emit     Emitter
	messages <-chan Message
	asks     *codexAsks // nil unless the agent asks through the hook

	ended chan struct{} // the turn is over
	done  chan struct{} // no message is on its way any more
	stop  context.CancelFunc
	once  sync.Once

	// native: messages go as further prompts, which v2 allows mid-turn.
	native bool
	state  atomic.Value // the session's last reported state, a string
}

func newSteering(conn *acpConn, messages <-chan Message, asks *codexAsks, emit Emitter) *steering {
	return &steering{conn: conn, messages: messages, asks: asks, emit: emit, ended: make(chan struct{}), done: make(chan struct{})}
}

// observe follows the session's state.
func (s *steering) observe(u acp.Update) {
	if u.Type == acp.UpdateState {
		s.state.Store(u.State)
	}
}

func (s *steering) start(ctx context.Context) {
	ctx, s.stop = context.WithCancel(ctx)
	var decided <-chan struct{}
	if s.asks != nil {
		decided = s.asks.news
	}
	go func() {
		defer close(s.done)
		for {
			select {
			case <-s.ended:
				return
			case <-ctx.Done():
				return
			case m := <-s.messages:
				s.deliver(ctx, m)
			case <-decided:
				if news, _ := s.asks.take(); news != "" {
					if taken, _ := s.send(ctx, news); !taken {
						s.asks.putBack(news) // the next turn starts with it
					}
				}
			}
		}
	}()
}

// deliver reports a message the agent took, or one it cannot take. One that
// came too late for the turn is not reported; the plane still has it.
func (s *steering) deliver(ctx context.Context, m Message) {
	switch taken, err := s.send(ctx, m.Text); {
	case taken:
		s.emit(Event{Type: domain.EventRunMessageDelivered, Payload: map[string]any{"id": m.ID}})
	case err != nil && ctx.Err() == nil:
		reason := domain.MessageFailed
		if errors.Is(err, errSteerUnsupported) {
			reason = domain.MessageUnsupported
		}
		s.emit(Event{Type: domain.EventRunMessageMissed, Payload: map[string]any{"id": m.ID, "reason": reason}})
	}
}

func (s *steering) send(ctx context.Context, text string) (bool, error) {
	params := map[string]any{"sessionId": s.conn.sessionID, "prompt": acp.PromptBlocks(text)}
	for !s.native {
		raw, err := s.conn.client.Call(ctx, steerMethod, map[string]any{
			"sessionId": params["sessionId"], "prompt": params["prompt"],
			// Otherwise a message that comes too late starts a turn nobody follows.
			"_meta": map[string]any{"steering": map[string]any{"idleBehavior": "promptRequired"}},
		}, steerTimeout)
		var refused *acp.Error
		if errors.As(err, &refused) && refused.Code == acp.MethodNotFound {
			if s.conn.negotiated != 2 {
				return false, errSteerUnsupported
			}
			s.native = true
			break
		}
		if err != nil {
			return false, err
		}
		var answer struct {
			Outcome string `json:"outcome"`
		}
		_ = json.Unmarshal(raw, &answer)
		switch answer.Outcome {
		case "injected":
			return true, nil
		case "promptRequired":
		default:
			return false, errors.New("the agent did not take the message")
		}
		select {
		case <-s.ended:
			return false, nil
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(steerRetry):
		}
	}
	select {
	case <-s.ended:
		return false, nil
	default:
	}
	_, err := s.conn.client.Call(ctx, "session/prompt", params, steerTimeout)
	return err == nil, err
}

// finish ends the messages with the turn. An agent that took one at the very
// end works on it in another turn, which finish waits for unless the turn
// failed.
func (s *steering) finish(ctx context.Context, failed bool) {
	s.once.Do(func() { close(s.ended) })
	select {
	case <-s.done:
	case <-time.After(steerGrace):
	}
	s.stop()
	<-s.done
	if !s.native || failed {
		return
	}
	restarted := time.Now().Add(steerRestart)
	for s.state.Load() != "idle" || time.Now().Before(restarted) {
		select {
		case <-ctx.Done():
			return
		case <-s.conn.client.Done():
			return
		case <-time.After(50 * time.Millisecond):
		}
	}
}
