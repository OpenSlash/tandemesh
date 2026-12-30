// Package integration defines one uniform abstraction for every external
// system Tandemesh talks to.
//
// The insight is that task sources, chat tools, document stores and agent
// backends share the same plumbing: credentials, HTTP, retries, webhooks,
// health checks and audit. They differ in which typed operations they support.
//
// So there is exactly one Integration value, tagged with a Kind, carrying
// optional typed slots (Webhook, Work, Chat, Approver, Docs). The tag drives UI
// defaults and policy; the slots drive behaviour. Nothing is an untyped RPC bag.
package integration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// WorkRef and Snapshot are the domain types plugin signatures use, named
// here so a plugin needs no other package.
type (
	WorkRef  = domain.WorkRef
	Snapshot = domain.Snapshot
)

// Kind tags what the integration is used for. It is metadata, not behaviour.
type Kind string

const (
	KindTask  Kind = "task"  // Jira, Linear, GitHub Issues
	KindChat  Kind = "chat"  // Slack, Feishu, Teams
	KindDoc   Kind = "doc"   // Notion, Outline, Confluence
	KindEmail Kind = "email" // Outlook, Gmail
	KindAgent Kind = "agent" // ACP backends, SDK sidecars
)

// Capability is a declared operation the integration supports.
type Capability string

const (
	CapWebhook    Capability = "webhook"
	CapComment    Capability = "comment"
	CapTransition Capability = "transition"
	CapAttach     Capability = "attach"
	CapSend       Capability = "send"
	CapApprove    Capability = "approve"
	CapSearch     Capability = "search"
	CapFetch      Capability = "fetch"
	CapRun        Capability = "run"
)

// AuthKind describes how credentials are obtained.
type AuthKind string

const (
	AuthNone   AuthKind = "none"
	AuthToken  AuthKind = "token"  // personal access token or app key
	AuthOAuth2 AuthKind = "oauth2" // authorization code flow
	AuthBot    AuthKind = "bot"    // bot token issued by the platform
	AuthApp    AuthKind = "app"    // provider app installation
)

// ConfigField describes one manifest-driven setup input. The UI renders these
// fields generically instead of hardcoding provider-specific forms.
type ConfigField struct {
	Key         string   `json:"key"`
	Label       string   `json:"label,omitempty"`
	LabelKey    string   `json:"labelKey,omitempty"`
	Type        string   `json:"type,omitempty"` // text|password|url|textarea|select|toggle
	Placeholder string   `json:"placeholder,omitempty"`
	Help        string   `json:"help,omitempty"`
	HelpKey     string   `json:"helpKey,omitempty"`
	Required    bool     `json:"required,omitempty"`
	Secret      bool     `json:"secret,omitempty"`
	Options     []string `json:"options,omitempty"`
	// Advanced fields have a working default, such as the API address of a
	// cloud service; the UI tucks them away so the common case stays short.
	Advanced bool `json:"advanced,omitempty"`
	// Edit fields can be changed after connecting, in the connection's
	// edit dialog; secret ones are kept when left empty.
	Edit bool `json:"edit,omitempty"`
}

// Binding options are per-binding switches a code platform supports; each
// is also the binding setting it stores.
const (
	// BindingBacklink links the task on pull requests that reference it.
	BindingBacklink = "backlink"
	// BindingTrusted acts only on pull requests from trusted authors.
	BindingTrusted = "trustedAuthorsOnly"
)

// Manifest is the machine-readable descriptor exposed to the UI and policy
// engine. It is the only part of an integration the core inspects.
type Manifest struct {
	ID           string          `json:"id"`
	Name         string          `json:"name"`
	Kind         Kind            `json:"kind"`
	Auth         AuthKind        `json:"auth"`
	AuthOptions  []AuthOption    `json:"authOptions,omitempty"`
	Capabilities []Capability    `json:"capabilities"`
	ConfigFields []ConfigField   `json:"configFields,omitempty"`
	ConfigSchema json.RawMessage `json:"configSchema,omitempty"`
	// BindingKind names what a connection binds to ("repo", "project",
	// "channel"). Empty derives it from Kind.
	BindingKind string `json:"bindingKind,omitempty"`
	// InstanceBaseURL means the connection's instance (e.g. a Jira site URL)
	// is also the API base URL of its credential.
	InstanceBaseURL bool `json:"instanceBaseUrl,omitempty"`
	// OAuth describes the provider's OAuth 2.0 endpoints. Nil means the
	// provider does not offer an OAuth sign-in.
	OAuth *OAuthSpec `json:"oauth,omitempty"`
	// BindingOptions lists the per-binding switches the platform supports.
	BindingOptions []string `json:"bindingOptions,omitempty"`
	// FieldSchema describes the structured fields a task source can show and
	// edit. Providers without it expose no field editor.
	FieldSchema []FieldSchema `json:"fieldSchema,omitempty"`
	// SyncLimit is the page size a task source can efficiently return. Zero
	// means the core default.
	SyncLimit int `json:"syncLimit,omitempty"`
	// Settings are options a connection keeps beside its credential and
	// shows when edited, such as where agents write. Never secrets.
	Settings []ConfigField `json:"settings,omitempty"`
}

// FieldSchema describes one editable structured field.
type FieldSchema struct {
	Key      string `json:"key"`
	LabelKey string `json:"labelKey"`
	Type     string `json:"type,omitempty"`
	Multi    bool   `json:"multi,omitempty"`
	// LabelPrefix is the legacy label convention for this field when a task
	// predates structured field projection (for example "priority:").
	LabelPrefix string `json:"labelPrefix,omitempty"`
}

// OAuthSpec is what the core needs to run an authorization-code flow and
// refresh tokens for a provider. Client credentials are configured by the
// operator, never declared here.
type OAuthSpec struct {
	AuthorizeURL string `json:"authorizeUrl"`
	TokenURL     string `json:"tokenUrl"`
	Scopes       string `json:"scopes,omitempty"`
	// BasicAuth sends the client credentials to the token endpoint as HTTP
	// Basic auth instead of form fields.
	BasicAuth bool `json:"basicAuth,omitempty"`
	// AuthorizeParams are extra query parameters for the authorize URL.
	AuthorizeParams map[string]string `json:"authorizeParams,omitempty"`
	// SelfHosted means the endpoints live on the connection's own host, so a
	// connection base URL replaces the default scheme and host.
	SelfHosted bool `json:"selfHosted,omitempty"`
	// NoIPRedirect means the platform rejects an IP address in the redirect
	// URI, so a plane on this computer calls back through localhost.
	NoIPRedirect bool `json:"noIpRedirect,omitempty"`
}

// ForBase returns the spec with its endpoints moved onto base when the
// provider is self-hosted and base is set.
func (o OAuthSpec) ForBase(base string) OAuthSpec {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if !o.SelfHosted || base == "" {
		return o
	}
	o.AuthorizeURL = rebase(o.AuthorizeURL, base)
	o.TokenURL = rebase(o.TokenURL, base)
	return o
}

func rebase(endpoint, base string) string {
	u, err := url.Parse(endpoint)
	if err != nil {
		return endpoint
	}
	return base + u.Path
}

// Credential is passed to operations explicitly; integrations never read the
// process environment.
type Credential struct {
	Provider     string            `json:"provider"`
	BaseURL      string            `json:"baseUrl,omitempty"`
	Subject      string            `json:"subject"`
	Account      string            `json:"account,omitempty"`
	AccessToken  string            `json:"accessToken"`
	RefreshToken string            `json:"refreshToken,omitempty"`
	ExpiresAt    time.Time         `json:"expiresAt,omitempty"`
	Scopes       []string          `json:"scopes,omitempty"`
	Fields       map[string]string `json:"fields,omitempty"`
}

// Event is a normalized inbound delivery. Kind-specific details that policy
// needs (labels, assignee) are lifted into generic fields so the core never
// parses provider payloads.
type Event struct {
	Delivery string `json:"delivery"`
	Kind     string `json:"kind"`
	// CommentID identifies a comment so a webhook and a poll that see the same
	// comment start an automation only once.
	CommentID string   `json:"commentId,omitempty"`
	Actor     string   `json:"actor"`
	Labels    []string `json:"labels,omitempty"`
	Assignee  string   `json:"assignee,omitempty"`
	// AssigneeKnown marks the payload as carrying assignment information even
	// when Assignee is empty (an explicit unassignment).
	AssigneeKnown bool `json:"assigneeKnown,omitempty"`
	// BodyOmitted marks a payload without the item's description, as comment
	// events often are, so the one already stored is kept.
	BodyOmitted bool         `json:"bodyOmitted,omitempty"`
	Attachments []Attachment `json:"attachments,omitempty"`
	// AttachmentsKnown marks the attachment list as complete (even when empty),
	// so the event can replace the task's attachment projection.
	AttachmentsKnown bool                `json:"attachmentsKnown,omitempty"`
	Fields           map[string][]string `json:"fields,omitempty"`
	Text             string              `json:"text,omitempty"`
	// PullRequest is set instead of the rest when the event is about one.
	PullRequest *PullRequestEvent `json:"pullRequest,omitempty"`
	// Pipeline is set for a build pipeline event.
	Pipeline *PipelineEvent `json:"pipeline,omitempty"`
	// Push is set for a repository push event.
	Push *PushEvent      `json:"push,omitempty"`
	Raw  json.RawMessage `json:"raw,omitempty"`
}

// KindSync marks a delivery that says only that something changed, such as a
// comment whose payload lacks its work item: the plane syncs at once instead
// of reading the delivery as an item.
const KindSync = "sync"

// Webhook covers task sources and any provider that pushes events.
type Webhook interface {
	Verify(r *http.Request, body []byte) error
	Parse(body []byte) (Event, error)
	Normalize(Event) (domain.WorkRef, domain.Snapshot, string, string, error)
}

// User is a provider account search result.
type User struct {
	ID    string `json:"id"`
	Login string `json:"login"`
	Name  string `json:"name,omitempty"`
	Email string `json:"email,omitempty"`
}

// UserSearcher finds provider users for identity mapping.
type UserSearcher interface {
	SearchUsers(ctx context.Context, cred Credential, query string, limit int) ([]User, error)
}

// FieldUpdate updates structured fields by canonical key (priority, components,
// fixVersions) or by a provider field id (for custom fields). A key with an
// empty value list asks the provider to clear it.
type FieldUpdate struct {
	Values map[string][]string
	// Types optionally carries the provider field type for each key (for
	// example number, boolean or option) so a writer can serialize values
	// without another metadata lookup.
	Types map[string]string
}

// FieldCatalog exposes provider field value candidates.
type FieldCatalog interface {
	ListFieldOptions(ctx context.Context, cred Credential, instance, project string) (map[string][]string, error)
}

// FieldWriter updates structured fields on a work item.
type FieldWriter interface {
	UpdateFields(ctx context.Context, work domain.WorkRef, cred Credential, update FieldUpdate) error
}

// AssigneeWriter assigns a provider user to a work item.
type AssigneeWriter interface {
	Assign(ctx context.Context, work domain.WorkRef, cred Credential, assignee string) error
}

// LabelWriter adds a label to a work item, creating the label when the
// platform allows.
type LabelWriter interface {
	AddLabel(ctx context.Context, work domain.WorkRef, cred Credential, label string) error
}

// WorkWriter covers write-back to a task source.
type WorkWriter interface {
	Comment(ctx context.Context, work domain.WorkRef, cred Credential, markdown string) (string, error)
	Transition(ctx context.Context, work domain.WorkRef, cred Credential, to string) error
	Attach(ctx context.Context, work domain.WorkRef, cred Credential, kind, url string) error
}

// ChatMessage is the transport-neutral message shape.
type ChatMessage struct {
	Channel string          `json:"channel"`
	Text    string          `json:"text"`
	Thread  string          `json:"thread,omitempty"`
	Blocks  json.RawMessage `json:"blocks,omitempty"`
}

// ApprovalCard is the transport-neutral approval payload.
type ApprovalCard struct {
	ApprovalID string `json:"approvalId"`
	Channel    string `json:"channel"`
	RunID      string `json:"runId"`
	Tool       string `json:"tool"`
	Command    string `json:"command"`
	Risk       string `json:"risk"`
	ApproveURL string `json:"approveUrl"`
	DenyURL    string `json:"denyUrl"`
}

// Card button values: a press delivered over a Listener carries one of these
// action IDs, with the approval ID as its value.
const (
	ActionApprove = "tandemesh_approve"
	ActionDeny    = "tandemesh_deny"
)

// ChatAction is a press on an approval card's button.
type ChatAction struct {
	ApprovalID string
	Decision   string // approved|denied
	User       string // who pressed it, as the platform names them
}

// Listener holds a long connection the platform delivers card presses over,
// so approving from chat works without a public URL.
type Listener interface {
	// CanListen reports whether the credential carries what the connection
	// needs; cards then use buttons that call back over it.
	CanListen(cred Credential) bool
	// Listen blocks until ctx ends or the connection drops. handle returns
	// the text shown in place of the card.
	Listen(ctx context.Context, cred Credential, handle func(context.Context, ChatAction) string) error
}

// Chat covers messaging integrations.
type Chat interface {
	Send(ctx context.Context, cred Credential, msg ChatMessage) (string, error)
	Update(ctx context.Context, cred Credential, ref string, msg ChatMessage) error
}

// Approver covers integrations that can carry an approval card.
type Approver interface {
	RequestApproval(ctx context.Context, cred Credential, card ApprovalCard) (string, error)
}

// DocHit and Document are the transport-neutral document shapes.
type DocHit struct {
	ID      string `json:"id,omitempty"`
	Title   string `json:"title"`
	URL     string `json:"url"`
	Snippet string `json:"snippet"`
}

type Document struct {
	Title     string `json:"title"`
	URL       string `json:"url"`
	Text      string `json:"text"`
	UpdatedAt string `json:"updatedAt,omitempty"`
}

// Docs covers read-only document sources.
type Docs interface {
	Search(ctx context.Context, cred Credential, query string, limit int) ([]DocHit, error)
	Fetch(ctx context.Context, cred Credential, url string) (Document, error)
}

// DocLinks is implemented by a document source that can tell its own links,
// so a link pasted in a task reaches the connection able to read it.
type DocLinks interface {
	OwnsLink(cred Credential, link string) bool
}

// DocDraft is a new document: its title and Markdown body, under Parent, a
// link the platform reads as where documents go (a page, a collection).
type DocDraft struct {
	Parent   string
	Title    string
	Markdown string
}

// DocWriter is implemented by a document source agents may write to. It
// only adds: a new document, or a section at the end of one. Nothing an
// agent writes replaces or removes what people wrote.
type DocWriter interface {
	CreateDoc(ctx context.Context, cred Credential, draft DocDraft) (Document, error)
	AppendDoc(ctx context.Context, cred Credential, link, markdown string) (Document, error)
}

// Connection settings of document sources that agents may write to.
const (
	// SettingWriteParent is where agents create documents; a connection
	// without it is read-only.
	SettingWriteParent = "writeParent"
	// SettingWriteAuto writes without asking a person first when "true".
	SettingWriteAuto = "writeAuto"
)

// WriteSettings are the connection settings of a DocWriter source.
func WriteSettings() []ConfigField {
	return []ConfigField{
		{Key: SettingWriteParent, LabelKey: "providers.writeParent", HelpKey: "providers.writeParentHelp", Type: "url", Edit: true},
		{Key: SettingWriteAuto, LabelKey: "providers.writeAuto", HelpKey: "providers.writeAutoHelp", Type: "toggle", Edit: true},
	}
}

// Integration is the single value every adapter returns. Optional slots decide
// what it can do; Manifest.Kind decides how the product presents it.
// WebhookUnregistrar removes a provider webhook when a connection is deleted.
type WebhookUnregistrar interface {
	UnregisterWebhook(ctx context.Context, cred Credential, instance, url string) error
}

// WebhookRegistrar creates a webhook in the provider when supported.
type WebhookRegistrar interface {
	RegisterWebhook(ctx context.Context, cred Credential, instance, url, secret string) (string, error)
}

// WebhookSecretRegistrar is implemented by platforms that generate the webhook
// signing secret themselves and return it only at creation time.
type WebhookSecretRegistrar interface {
	RegisterWebhookWithSecret(ctx context.Context, cred Credential, instance, url, secret string) (id, webhookSecret string, err error)
}

type Integration struct {
	Manifest  Manifest
	Webhook   Webhook
	Registrar WebhookRegistrar
	Work      WorkWriter
	Chat      Chat
	Approver  Approver
	Listener  Listener
	Docs      Docs
	Probe     Prober
	Reader    Reader
	States    StateLister
}

// State is a provider state a work item can transition to.
type State struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Group string `json:"group,omitempty"`
}

// StateLister exposes provider states for connection setup.
type StateLister interface {
	ListStates(ctx context.Context, cred Credential, instance string) ([]State, error)
}

// SecretVerifier verifies webhooks with a per-connection secret.
type SecretVerifier interface {
	VerifyWithSecret(r *http.Request, body []byte, secret string) error
}

// SecretConfigured reports whether the adapter has a webhook secret from its
// own configuration (environment), used as the fallback when no per-connection
// secret is stored.
type SecretConfigured interface {
	HasWebhookSecret() bool
}

// Prober checks that a credential actually works against the provider.
type Prober interface {
	Probe(ctx context.Context, cred Credential) error
}

// Account is the platform user a credential belongs to.
type Account struct {
	ID    string
	Login string
	Email string
}

// AccountReader reports who a credential belongs to, so connecting an account
// also tells Tandemesh which platform user is the person connecting it.
type AccountReader interface {
	CurrentAccount(ctx context.Context, cred Credential) (Account, error)
}

// ListOptions narrows an inbox query.
type ListOptions struct {
	Instance string
	Limit    int
	Since    time.Time
	Fields   map[string]string
}

// WorkItem is a task source row for the inbox.
type WorkItem struct {
	Ref         domain.WorkRef      `json:"ref"`
	Title       string              `json:"title"`
	Body        string              `json:"body,omitempty"`
	Labels      []string            `json:"labels,omitempty"`
	Author      string              `json:"author,omitempty"`
	Assignee    string              `json:"assignee,omitempty"`
	Status      string              `json:"status,omitempty"`
	StatusGroup string              `json:"statusGroup,omitempty"`
	StatusID    string              `json:"statusId,omitempty"`
	Attachments []Attachment        `json:"attachments,omitempty"`
	Fields      map[string][]string `json:"fields,omitempty"`
	Updated     time.Time           `json:"updated"`
}

// Attachment is a file linked from a work item.
type Attachment struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	URL       string    `json:"url"`
	Mime      string    `json:"mime,omitempty"`
	Size      int64     `json:"size,omitempty"`
	Author    string    `json:"author,omitempty"`
	CreatedAt time.Time `json:"createdAt,omitempty"`
}

// PipelineEvent is a normalized build pipeline event from a code host.
type PipelineEvent struct {
	ID            string `json:"id,omitempty"`
	Project       string `json:"project,omitempty"`
	Ref           string `json:"ref,omitempty"`
	SHA           string `json:"sha,omitempty"`
	Status        string `json:"status,omitempty"`
	URL           string `json:"url,omitempty"`
	CommitMessage string `json:"commitMessage,omitempty"`
	CommitTitle   string `json:"commitTitle,omitempty"`
}

// PushCommit is one commit in a normalized push event.
type PushCommit struct {
	ID      string `json:"id"`
	URL     string `json:"url,omitempty"`
	Message string `json:"message,omitempty"`
	Author  string `json:"author,omitempty"`
}

// PushEvent is a normalized repository push event from a code host.
type PushEvent struct {
	Ref     string       `json:"ref,omitempty"`
	Repo    string       `json:"repo"`
	Commits []PushCommit `json:"commits"`
}

// ImportPager searches one page of historical work items.
type ImportPager interface {
	SearchIssuesPage(ctx context.Context, cred Credential, instance, jql string, startAt, limit int) ([]WorkItem, error)
}

// ImportReader searches historical work items for a bulk import.
type ImportReader interface {
	SearchIssues(ctx context.Context, cred Credential, instance, jql string, limit int) ([]WorkItem, error)
}

// AttachmentReader streams a provider attachment with credentials applied.
type AttachmentReader interface {
	OpenAttachment(ctx context.Context, cred Credential, attachment Attachment) (io.ReadCloser, string, error)
}

// Comment is one platform discussion entry.
type Comment struct {
	ID          string       `json:"id"`
	Author      string       `json:"author,omitempty"`
	Body        string       `json:"body"`
	Attachments []Attachment `json:"attachments,omitempty"`
	CreatedAt   time.Time    `json:"createdAt"`
}

// CommentReader optionally exposes platform discussion for a work item.
type CommentReader interface {
	ListComments(ctx context.Context, cred Credential, ref domain.WorkRef) ([]Comment, error)
}

// Reader lists work assigned to the credential owner.
type Reader interface {
	ListAssigned(ctx context.Context, cred Credential, opts ListOptions) ([]WorkItem, error)
}

// PullRequest is a source-control pull request that may reference a task.
type PullRequest struct {
	Number            int
	URL               string
	Title             string
	Body              string
	State             string
	Branch            string
	Author            string
	AuthorAssociation string
	// The rest lets a pull request start automations; a reader that leaves
	// HeadSHA empty only links pull requests to tasks.
	HeadSHA  string
	HeadRepo string // the repository the branch is in; a fork's differs
	Base     string
	Labels   []string
	Draft    bool
	MergedAt time.Time // zero unless merged
	MergeSHA string
	Assignee string
	// ClosedAt is when it was merged or closed; zero while open. One closed
	// before its repository was bound, or at an unknown time, is no task.
	ClosedAt time.Time
}

// Ways to merge, and whether the platform would let it happen.
const (
	MergeCommit = "merge"
	MergeSquash = "squash"
	MergeRebase = "rebase"

	MergeClean    = "clean"
	MergeConflict = "conflict"
	MergeBehind   = "behind"  // the target moved on and must be merged in first
	MergeBlocked  = "blocked" // a rule of the repository is not met
	MergeUnknown  = "unknown" // the platform is still working it out
)

// SortMergeMethods puts methods in the order platforms offer them.
func SortMergeMethods(methods []string) []string {
	order := []string{MergeCommit, MergeSquash, MergeRebase}
	slices.SortFunc(methods, func(a, b string) int { return slices.Index(order, a) - slices.Index(order, b) })
	return methods
}

// MergeStatus is what a person looks at before merging a pull request.
type MergeStatus struct {
	State        string   `json:"state"` // draft, open, merged or closed
	HeadSHA      string   `json:"headSha"`
	Base         string   `json:"base"`
	Merge        string   `json:"merge"`  // one of the Merge* results
	Checks       string   `json:"checks"` // none, pending, passing, failing or unknown
	FailedChecks []string `json:"failedChecks"`
	Review       string   `json:"review"` // approved, changes_requested, review_required or empty
	Methods      []string `json:"methods"`
}

// PullRequestMerger merges pull requests for a person who asked for it.
// Merge refuses when the head is no longer headSHA: what is merged is what
// was looked at.
type PullRequestMerger interface {
	MergeStatus(ctx context.Context, cred Credential, repo string, number int) (MergeStatus, error)
	MarkReady(ctx context.Context, cred Credential, repo string, number int) error
	Merge(ctx context.Context, cred Credential, repo string, number int, headSHA, method string) error
}

// PullRequestEvent is a webhook event about a pull or merge request.
type PullRequestEvent struct {
	Repo        string
	PullRequest PullRequest
	// Changed is whether it was opened, pushed to, edited, labelled, merged
	// or closed, as opposed to, say, reviewed.
	Changed bool
}

// Status is the pull request's state on every platform: draft, open,
// merged or closed (without merging).
func (p PullRequest) Status() string {
	switch {
	case !p.MergedAt.IsZero():
		return "merged"
	case p.State != "open":
		return "closed"
	case p.Draft:
		return "draft"
	}
	return "open"
}

// Commit is a source-control commit that may reference a task.
type Commit struct {
	SHA     string
	URL     string
	Message string
	Author  string
}

// CommitReader lists commits for a repository.
type CommitReader interface {
	ListCommits(ctx context.Context, cred Credential, repo string, limit int) ([]Commit, error)
}

// CommitReaderForRef lists commits for a branch or ref.
type CommitReaderForRef interface {
	ListCommitsForRef(ctx context.Context, cred Credential, repo, ref string, limit int) ([]Commit, error)
}

// CatalogItem is a selectable workspace or project from a provider.
type CatalogItem struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug,omitempty"`
	// Instance is the binding external ID that selects this item; empty when
	// the item cannot be bound itself (a GitHub owner is not a repository).
	Instance string `json:"instance,omitempty"`
}

// CatalogReader discovers workspaces and projects for binding. Workspaces
// group projects; the UI binds an item by its Instance.
type CatalogReader interface {
	ListWorkspaces(ctx context.Context, cred Credential) ([]CatalogItem, error)
	ListProjects(ctx context.Context, cred Credential, workspace string) ([]CatalogItem, error)
}

// PullRequestReader lists pull requests for a repository.
type PullRequestReader interface {
	ListPullRequests(ctx context.Context, cred Credential, repo string) ([]PullRequest, error)
}

// OutboundCommentMarker marks comments written by Tandemesh so polling does not echo them back.
const OutboundCommentMarker = "<!-- tandemesh:outbound -->"

// Optional is implemented by slot values that carry methods for more
// optional interfaces than they serve, such as the proxy for an
// out-of-process plugin. Implements reports whether the interface target
// points to (a nil *T) is really served.
type Optional interface {
	Implements(target any) bool
}

// As reports whether a slot value serves the optional interface T. Use it
// instead of a type assertion, so values that implement Optional answer
// truthfully.
func As[T any](v any) (T, bool) {
	t, ok := v.(T)
	if !ok {
		return t, false
	}
	if o, ok := v.(Optional); ok && !o.Implements((*T)(nil)) {
		var zero T
		return zero, false
	}
	return t, true
}

// ErrUnsupported is returned when a slot is nil.
var ErrUnsupported = errors.New("operation not supported by this integration")

// ErrNotConfigured is returned when a connection lacks the settings an
// operation needs (for example no default channel). Callers fanning out
// notifications skip such integrations quietly.
var ErrNotConfigured = errors.New("integration is not configured for this operation")

// Supported reports whether the integration declares and implements a capability.
func (i *Integration) Supported(c Capability) bool {
	if i == nil {
		return false
	}
	declared := false
	for _, have := range i.Manifest.Capabilities {
		if have == c {
			declared = true
			break
		}
	}
	if !declared {
		return false
	}
	switch c {
	case CapWebhook:
		return i.Webhook != nil
	case CapComment, CapTransition, CapAttach:
		return i.Work != nil
	case CapSend:
		return i.Chat != nil
	case CapApprove:
		return i.Approver != nil && i.Chat != nil
	case CapSearch, CapFetch:
		return i.Docs != nil
	}
	return false
}

// Feature names an optional interface an integration implements beyond its
// declared capabilities. The UI uses them to decide which actions to offer.
type Feature string

const (
	FeatureWebhookRegister Feature = "webhook.register"
	FeatureWorkList        Feature = "work.list"
	FeatureImport          Feature = "work.import"
	FeaturePullRequests    Feature = "pullRequests"
	FeatureCommits         Feature = "commits"
	FeatureStates          Feature = "states"
	FeatureCatalog         Feature = "catalog"
	FeatureFieldCatalog    Feature = "fields.catalog"
	FeatureFieldMetadata   Feature = "fields.metadata"
	FeatureFieldUpdate     Feature = "fields.update"
	FeatureUserSearch      Feature = "users.search"
)

// Features reports the optional interfaces the integration implements.
func (i *Integration) Features() []Feature {
	if i == nil {
		return nil
	}
	out := []Feature{}
	add := func(ok bool, f Feature) {
		if ok {
			out = append(out, f)
		}
	}
	add(i.Registrar != nil, FeatureWebhookRegister)
	add(i.Reader != nil, FeatureWorkList)
	add(i.States != nil, FeatureStates)
	_, ok := As[ImportReader](i.Reader)
	add(ok, FeatureImport)
	_, ok = As[PullRequestReader](i.Reader)
	add(ok, FeaturePullRequests)
	_, ok = As[CommitReader](i.Reader)
	add(ok, FeatureCommits)
	_, ok = As[CatalogReader](i.Reader)
	add(ok, FeatureCatalog)
	_, ok = As[UserSearcher](i.Reader)
	add(ok, FeatureUserSearch)
	_, ok = As[FieldCatalog](i.Work)
	add(ok, FeatureFieldCatalog)
	_, ok = As[FieldMetadataReader](i.Work)
	add(ok, FeatureFieldMetadata)
	_, ok = As[FieldWriter](i.Work)
	add(ok, FeatureFieldUpdate)
	return out
}

// ResourceKind returns BindingKind, or a default for the integration kind.
func (m Manifest) ResourceKind() string {
	if m.BindingKind != "" {
		return m.BindingKind
	}
	switch m.Kind {
	case KindTask:
		return "project"
	case KindChat:
		return "channel"
	}
	return "resource"
}

// Registry holds the compiled-in integrations. One registry, many kinds.
type Registry struct {
	mu    sync.RWMutex
	items map[string]*Integration
}

// NewRegistry creates an empty registry.
func NewRegistry() *Registry {
	return &Registry{items: map[string]*Integration{}}
}

// Register validates and adds an integration.
func (r *Registry) Register(i *Integration) error {
	if i == nil || i.Manifest.ID == "" {
		return fmt.Errorf("integration manifest id is required")
	}
	switch i.Manifest.Kind {
	case KindTask, KindChat, KindDoc, KindEmail, KindAgent:
	default:
		return fmt.Errorf("integration %q has unknown kind %q", i.Manifest.ID, i.Manifest.Kind)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.items[i.Manifest.ID]; exists {
		return fmt.Errorf("integration %q already registered", i.Manifest.ID)
	}
	r.items[i.Manifest.ID] = i
	return nil
}

// Get returns an integration by manifest id.
func (r *Registry) Get(id string) (*Integration, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	i, ok := r.items[id]
	return i, ok
}

// List returns manifests sorted by kind then id.
func (r *Registry) List() []Manifest {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Manifest, 0, len(r.items))
	for _, i := range r.items {
		out = append(out, i.Manifest)
	}
	sort.Slice(out, func(a, b int) bool {
		if out[a].Kind != out[b].Kind {
			return out[a].Kind < out[b].Kind
		}
		return out[a].ID < out[b].ID
	})
	return out
}

// ListByKind filters manifests by kind.
func (r *Registry) ListByKind(kind Kind) []Manifest {
	all := r.List()
	out := all[:0]
	for _, m := range all {
		if m.Kind == kind {
			out = append(out, m)
		}
	}
	return out
}

// IsAuthError reports whether a provider error looks like an expired or revoked credential.
func IsAuthError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, needle := range []string{"401", "403", "unauthorized", "forbidden", "invalid token", "authentication", "reauth"} {
		if strings.Contains(msg, needle) {
			return true
		}
	}
	return false
}

// FieldMetadata describes one editable Jira field.
type FieldMetadata struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Type     string   `json:"type,omitempty"`
	Required bool     `json:"required"`
	Allowed  []string `json:"allowed,omitempty"`
}

// FieldMetadataReader exposes editable field metadata for a work item.
type FieldMetadataReader interface {
	ListFieldMetadata(ctx context.Context, cred Credential, instance, issue string) ([]FieldMetadata, error)
}

// AuthOption declares one supported authentication method for a provider.
type AuthOption struct {
	Kind     AuthKind      `json:"kind"`
	LabelKey string        `json:"labelKey,omitempty"`
	Default  bool          `json:"default,omitempty"`
	Fields   []ConfigField `json:"fields,omitempty"`
}

// Validate checks that an integration fills the slots its kind requires and
// implements every capability it declares, so a mistake fails at start-up
// instead of when a user first needs the missing operation.
func (i *Integration) Validate() error {
	m := i.Manifest
	var missing []string
	need := func(ok bool, slot string) {
		if !ok {
			missing = append(missing, slot)
		}
	}
	need(i.Probe != nil, "Probe")
	switch m.Kind {
	case KindTask:
		need(i.Webhook != nil, "Webhook")
		need(i.Work != nil, "Work")
		need(i.Reader != nil, "Reader")
		_, catalog := As[CatalogReader](i.Reader)
		need(catalog, "Reader.CatalogReader")
		_, account := As[AccountReader](i.Reader)
		need(account, "Reader.AccountReader")
	case KindChat:
		need(i.Chat != nil, "Chat")
	case KindDoc, KindEmail:
		need(i.Docs != nil, "Docs")
	case KindAgent:
	default:
		return fmt.Errorf("integration %q has unknown kind %q", m.ID, m.Kind)
	}
	if i.Listener != nil {
		need(i.Chat != nil, "Chat (for Listener)")
	}
	for _, c := range m.Capabilities {
		need(i.Supported(c), "capability "+string(c))
	}
	for _, opt := range m.BindingOptions {
		need(opt == BindingBacklink || opt == BindingTrusted, "known binding option "+opt)
	}
	if len(missing) > 0 {
		return fmt.Errorf("integration %q (%s) is missing %s", m.ID, m.Kind, strings.Join(missing, ", "))
	}
	return nil
}
