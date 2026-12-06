// Package remote runs integration plugins out of process.
//
// A plugin is an executable that calls Serve with its *integration.Integration.
// The plane starts it with TANDEMESH_PLUGIN_ADDR naming a unix socket, keeps
// its stdin open while it should run, and talks gRPC with a JSON codec over
// the socket, so neither side needs generated code:
//
//   - Call (unary) carries every slot method by name, with credentials passed
//     per call; the plugin keeps no store and no vault.
//   - Listen (bidirectional stream) runs a chat Listener in the plugin: the
//     plugin sends card presses, the plane answers with the text that
//     replaces the card.
//
// The first Call is "initialize", which returns the protocol version, the
// manifest and the slots the plugin fills. Protocol v1 covers what each
// profile requires plus comment reading, per-connection webhook secrets and
// webhook removal; platform-specific extras (assignees, fields, imports,
// attachments, commits, pull requests) stay in-tree for now.
package remote

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// Protocol is the wire protocol version; the plane refuses any other.
const Protocol = 1

// AddrEnv names the socket a plugin listens on, as unix:<path>.
const AddrEnv = "TANDEMESH_PLUGIN_ADDR"

const serviceName = "tandemesh.integration.v1.Plugin"

// Slots a plugin can fill.
const (
	slotWebhook        = "webhook"
	slotWebhookSecret  = "webhook.secret"
	slotRegistrar      = "registrar"
	slotUnregistrar    = "registrar.unregister"
	slotWork           = "work"
	slotChat           = "chat"
	slotApprover       = "approver"
	slotListener       = "listener"
	slotDocs           = "docs"
	slotProbe          = "probe"
	slotReader         = "reader"
	slotCommentReader  = "reader.comments"
	slotStates         = "states"
	methodInitialize   = "initialize"
	methodCanListen    = "listener.canListen"
	methodVerify       = "webhook.verify"
	methodVerifySecret = "webhook.verifyWithSecret"
	methodParse        = "webhook.parse"
	methodNormalize    = "webhook.normalize"
	methodRegister     = "registrar.register"
	methodUnregister   = "registrar.unregister"
	methodComment      = "work.comment"
	methodTransition   = "work.transition"
	methodAttach       = "work.attach"
	methodSend         = "chat.send"
	methodUpdate       = "chat.update"
	methodApproval     = "approver.requestApproval"
	methodSearch       = "docs.search"
	methodFetch        = "docs.fetch"
	methodProbe        = "probe.probe"
	methodListAssigned = "reader.listAssigned"
	methodWorkspaces   = "reader.listWorkspaces"
	methodProjects     = "reader.listProjects"
	methodAccount      = "reader.currentAccount"
	methodComments     = "reader.listComments"
	methodStates       = "states.listStates"
)

type initResult struct {
	Protocol int                  `json:"protocol"`
	Manifest integration.Manifest `json:"manifest"`
	Slots    []string             `json:"slots"`
}

// params carries the arguments of every method; each uses a few fields.
type params struct {
	Cred     *integration.Credential   `json:"cred,omitempty"`
	Work     *domain.WorkRef           `json:"work,omitempty"`
	Text     string                    `json:"text,omitempty"`
	Kind     string                    `json:"kind,omitempty"`
	URL      string                    `json:"url,omitempty"`
	Instance string                    `json:"instance,omitempty"`
	Secret   string                    `json:"secret,omitempty"`
	Ref      string                    `json:"ref,omitempty"`
	Limit    int                       `json:"limit,omitempty"`
	Opts     *integration.ListOptions  `json:"opts,omitempty"`
	Msg      *integration.ChatMessage  `json:"msg,omitempty"`
	Card     *integration.ApprovalCard `json:"card,omitempty"`
	Event    *integration.Event        `json:"event,omitempty"`
	Body     []byte                    `json:"body,omitempty"`
	Request  *request                  `json:"request,omitempty"`
}

// request is the part of a webhook delivery Verify looks at.
type request struct {
	Method string      `json:"method"`
	URL    string      `json:"url"`
	Header http.Header `json:"header"`
}

type normalized struct {
	Work   domain.WorkRef  `json:"work"`
	Snap   domain.Snapshot `json:"snap"`
	Prompt string          `json:"prompt"`
	Skip   string          `json:"skip"`
}

type callRequest struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
}

type callResponse struct {
	Result json.RawMessage `json:"result,omitempty"`
	Error  *wireError      `json:"error,omitempty"`
}

// wireError keeps the sentinel errors the core branches on.
type wireError struct {
	Code    string `json:"code,omitempty"`
	Message string `json:"message"`
}

const (
	codeNotConfigured = "not_configured"
	codeUnsupported   = "unsupported"
)

func toWire(err error) *wireError {
	if err == nil {
		return nil
	}
	w := &wireError{Message: err.Error()}
	switch {
	case errors.Is(err, integration.ErrNotConfigured):
		w.Code = codeNotConfigured
	case errors.Is(err, integration.ErrUnsupported):
		w.Code = codeUnsupported
	}
	return w
}

// pluginError is an error the plugin returned, with its sentinel kept.
type pluginError struct {
	msg      string
	sentinel error
}

func (e *pluginError) Error() string { return e.msg }
func (e *pluginError) Unwrap() error { return e.sentinel }

func fromWire(w *wireError) error {
	if w == nil {
		return nil
	}
	e := &pluginError{msg: w.Message}
	switch w.Code {
	case codeNotConfigured:
		e.sentinel = integration.ErrNotConfigured
	case codeUnsupported:
		e.sentinel = integration.ErrUnsupported
	}
	return e
}

// Listen stream messages. The plane sends the credential first, then a
// reply to each action; the plugin sends actions.
type listenUp struct {
	Cred  *integration.Credential `json:"cred,omitempty"`
	Reply *listenReply            `json:"reply,omitempty"`
}

type listenReply struct {
	ID   int64  `json:"id"`
	Text string `json:"text"`
}

type listenDown struct {
	ID     int64                  `json:"id"`
	Action integration.ChatAction `json:"action"`
}

// codec is plain JSON, so plugins need no protobuf tooling.
type codec struct{}

func (codec) Name() string                       { return "json" }
func (codec) Marshal(v any) ([]byte, error)      { return json.Marshal(v) }
func (codec) Unmarshal(data []byte, v any) error { return json.Unmarshal(data, v) }
