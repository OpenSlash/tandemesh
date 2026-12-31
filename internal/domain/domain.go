// Package domain holds the core types and invariants of Tandemesh.
//
// Tandemesh does not own tasks, documents or chat. It only stores execution facts:
// runs, events, machines, agents and artifacts. A WorkRef points at the
// external system that remains the source of truth.
package domain

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"
)

// RunStatus is the lifecycle state of a run.
type RunStatus string

const (
	RunQueued          RunStatus = "queued"
	RunLeased          RunStatus = "leased"
	RunPreparing       RunStatus = "preparing"
	RunRunning         RunStatus = "running"
	RunWaitingApproval RunStatus = "waiting_approval"
	RunFinalizing      RunStatus = "finalizing"
	RunSucceeded       RunStatus = "succeeded"
	RunFailed          RunStatus = "failed"
	RunCancelled       RunStatus = "cancelled"
)

// Terminal reports whether no further transition is expected.
func (s RunStatus) Terminal() bool {
	switch s {
	case RunSucceeded, RunFailed, RunCancelled:
		return true
	}
	return false
}

// Valid reports whether s is a known status.
func (s RunStatus) Valid() bool {
	switch s {
	case RunQueued, RunLeased, RunPreparing, RunRunning,
		RunWaitingApproval, RunFinalizing, RunSucceeded, RunFailed, RunCancelled:
		return true
	}
	return false
}

// WorkRef is a pointer to an external work item. It is never a copy of the
// item body: provider, instance, type and id identify it; revision guards
// write-back against concurrent edits.
type WorkRef struct {
	Provider string `json:"provider"`
	Instance string `json:"instance"`
	Type     string `json:"type"`
	ID       string `json:"id"`
	URL      string `json:"url"`
	Revision string `json:"revision"`
}

// WorkPullRequest is the WorkRef type of a pull or merge request.
const WorkPullRequest = "pull_request"

// Snapshot is an immutable, audit-only capture taken when the run is created.
type Snapshot struct {
	Title       string   `json:"title"`
	Body        string   `json:"body,omitempty"`
	BodyHash    string   `json:"bodyHash"`
	Labels      []string `json:"labels"`
	Author      string   `json:"author"`
	Assignee    string   `json:"assignee,omitempty"`
	Status      string   `json:"status,omitempty"`
	StatusGroup string   `json:"statusGroup,omitempty"`
	// StatusID is the platform state id, which survives renames; per-binding
	// state mappings key on it.
	StatusID string `json:"statusId,omitempty"`
}

// DiffStat is how much code a run changed: files touched, lines added and
// removed.
type DiffStat struct {
	Files     int `json:"files"`
	Additions int `json:"additions"`
	Deletions int `json:"deletions"`
}

// Run is a single execution instance bound to one WorkRef and one agent.
type Run struct {
	ID           string    `json:"id"`
	WorkspaceID  string    `json:"workspaceId"`
	Backend      string    `json:"backend,omitempty"`
	Work         WorkRef   `json:"work"`
	Snapshot     Snapshot  `json:"snapshot"`
	AutomationID string    `json:"automationId,omitempty"`
	AgentID      string    `json:"agentId,omitempty"`
	MachineID    string    `json:"machineId,omitempty"`
	Status       RunStatus `json:"status"`
	Priority     int       `json:"priority"`
	Attempt      int       `json:"attempt"`
	Fence        int64     `json:"fence"`
	// Retries counts the attempts made because the agent's model failed.
	// RetryAt is when a queued run is tried again; nil when it is not waiting.
	Retries int        `json:"retries,omitempty"`
	RetryAt *time.Time `json:"retryAt,omitempty"`
	// Outcome is what the agent said came of the run (RunOutcome*); empty
	// when it said nothing, which counts as done. OutcomeReason is why.
	Outcome       string `json:"outcome,omitempty"`
	OutcomeReason string `json:"outcomeReason,omitempty"`
	// DetailsClearedAt is when the plane deleted what the agent did on the
	// way, by its retention setting; nil while it is all there.
	DetailsClearedAt *time.Time `json:"detailsClearedAt,omitempty"`

	Repo   string `json:"repo,omitempty"`
	Base   string `json:"base,omitempty"`
	Branch string `json:"branch,omitempty"`
	Prompt string `json:"prompt,omitempty"`

	// VariantOf is the run this one retries or regenerates; VariantLabel
	// says which.
	VariantOf       string `json:"variantOf,omitempty"`
	VariantLabel    string `json:"variantLabel,omitempty"`
	TaskID          string `json:"taskId,omitempty"`
	Role            string `json:"role,omitempty"`
	SessionID       string `json:"sessionId,omitempty"`
	SessionRecordID string `json:"sessionRecordId,omitempty"`
	WorktreePath    string `json:"worktreePath,omitempty"`
	// Workdir is resolved at lease time from the workspace for runs with no
	// repository or worktree; it is not persisted on the run.
	Workdir string `json:"workdir,omitempty"`

	InputTokens      int               `json:"inputTokens"`
	OutputTokens     int               `json:"outputTokens"`
	CacheReadTokens  int               `json:"cacheReadTokens"`
	CacheWriteTokens int               `json:"cacheWriteTokens"`
	CostUSD          float64           `json:"costUsd"`
	UsageEstimated   bool              `json:"usageEstimated"`
	Model            string            `json:"model,omitempty"`
	AgentEnv         map[string]string `json:"agentEnv,omitempty"`
	// CreatedBy is the person who started the run; automation runs leave it
	// empty and answer to the automation's creator.
	CreatedBy string `json:"createdBy,omitempty"`
	// GuestName is set, for display, when a guest started the run.
	GuestName string     `json:"guestName,omitempty"`
	Attention *Attention `json:"attention,omitempty"`
	// WaitingFor is why a queued run does not start. Only reading one run
	// fills it in.
	WaitingFor *RunWait `json:"waitingFor,omitempty"`
	// DiffStat sums up the code the run changed, when it reported a diff.
	// Only a task's run list fills it in.
	DiffStat *DiffStat `json:"diffStat,omitempty"`

	// BackendSessionID is the agent's own session for this run, kept so an
	// interrupted attempt can continue it.
	BackendSessionID string `json:"backendSessionId,omitempty"`
	// AffinityMachineID holds a requeued run for the machine that has its
	// agent session and worktree, until AffinityUntil (nil: until the
	// machine returns).
	AffinityMachineID string     `json:"affinityMachineId,omitempty"`
	AffinityUntil     *time.Time `json:"affinityUntil,omitempty"`
	// Resume and ResumeWorktree are set at lease time, not persisted: this
	// attempt continues an interrupted one, in that worktree.
	Resume         bool   `json:"resume,omitempty"`
	ResumeWorktree string `json:"resumeWorktree,omitempty"`

	ErrorCode    string `json:"errorCode,omitempty"`
	ErrorMessage string `json:"errorMessage,omitempty"`

	CreatedAt      time.Time  `json:"createdAt"`
	StartedAt      *time.Time `json:"startedAt,omitempty"`
	EndedAt        *time.Time `json:"endedAt,omitempty"`
	LeaseExpiresAt *time.Time `json:"leaseExpiresAt,omitempty"`
}

// AuditLog records a mutating API action.
type AuditLog struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	Actor       string    `json:"actor"`
	Action      string    `json:"action"`
	Resource    string    `json:"resource"`
	Detail      string    `json:"detail,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
}

// Notification is an in-app message for the notification center.
type Notification struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspaceId"`
	Type        string `json:"type"`
	Title       string `json:"title"`
	Body        string `json:"body,omitempty"`
	Link        string `json:"link,omitempty"`
	// UserID is the one person the notification is for; empty is everyone
	// in the workspace.
	UserID string `json:"userId,omitempty"`
	// DedupeKey folds repeats of one event into one notification.
	DedupeKey string     `json:"-"`
	ReadAt    *time.Time `json:"readAt,omitempty"`
	CreatedAt time.Time  `json:"createdAt"`
}

// Machine is a registered execution host.
type Machine struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Labels []string `json:"labels"`
	Agents []string `json:"agents"`
	// Runtimes maps each backend the host can run right now to its version.
	Runtimes map[string]string `json:"runtimes,omitempty"`
	// RuntimeDetails explains every known backend, including the ones that
	// cannot run yet and why.
	RuntimeDetails []RuntimeStatus `json:"runtimeDetails,omitempty"`
	Concurrency    int             `json:"concurrency"`
	Status         string          `json:"status"`
	Version        string          `json:"version,omitempty"`
	LastSeen       time.Time       `json:"lastSeen"`
	Metrics        *MachineMetrics `json:"metrics,omitempty"`
}

// Runtime statuses reported by an execution host.
const (
	RuntimeReady          = "ready"           // the ACP launcher resolves
	RuntimeAdapterMissing = "adapter-missing" // the CLI is installed but its ACP adapter is not
	RuntimeMissing        = "missing"         // neither the CLI nor a launcher is installed
	RuntimeUnsupported    = "unsupported"     // the CLI is installed but does not speak ACP
	RuntimeBroken         = "broken"          // the launcher resolves but exits before it answers
)

// RuntimeStatus is one backend as seen by an execution host.
type RuntimeStatus struct {
	ID      string `json:"id"`
	Name    string `json:"name,omitempty"`
	Status  string `json:"status"`
	Version string `json:"version,omitempty"`
	// DirectTransports is derived by the plane, in Auto preference order.
	DirectTransports []string `json:"directTransports,omitempty"`
	// CLI is the resolved path of the agent CLI, when installed.
	CLI string `json:"cli,omitempty"`
	// Launcher is the ACP command the host starts, or would start.
	Launcher string `json:"launcher,omitempty"`
	// Source tells where the launcher came from: flag, custom, registry or path.
	Source string `json:"source,omitempty"`
	// RegistryID and RegistryVersion identify an ACP Registry install.
	RegistryID      string `json:"registryId,omitempty"`
	RegistryVersion string `json:"registryVersion,omitempty"`
	// Error says why a broken launcher cannot start.
	Error string `json:"error,omitempty"`
	// LoadSession is whether the agent declared it can continue an earlier
	// session, so interrupted runs resume; absent when not probed.
	LoadSession *bool `json:"loadSession,omitempty"`
	// SignedIn is whether the agent's CLI says it is signed in; absent when
	// the CLI cannot tell.
	SignedIn *bool `json:"signedIn,omitempty"`
	// CanIsolate is whether the host can run this backend inside a sandbox,
	// and IsolationError why not; absent from hosts too old to know.
	CanIsolate     *bool  `json:"canIsolate,omitempty"`
	IsolationError string `json:"isolationError,omitempty"`
	// CanIsolateGuest is whether it can do so for a guest's run, and
	// GuestError why not.
	CanIsolateGuest *bool  `json:"canIsolateGuest,omitempty"`
	GuestError      string `json:"guestError,omitempty"`
	// Models are those the agent offered when it was last checked, and
	// DefaultModel the one it uses unless told otherwise; absent when it did
	// not say.
	Models       []RuntimeModel `json:"models,omitempty"`
	DefaultModel string         `json:"defaultModel,omitempty"`
}

// RuntimeModel is a model an agent offers.
type RuntimeModel struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

// Machine job kinds. Jobs are queued by the plane and executed by the host.
const (
	MachineJobRuntimeCheck  = "runtime-check"
	MachineJobACPInstall    = "acp-install"
	MachineJobACPUninstall  = "acp-uninstall"
	MachineJobAgentdUpgrade = "agentd-upgrade"
	MachineJobLiveStart     = "live-start"
	// Its own kind: an agentd that does not know it must not start the
	// agent without walls.
	MachineJobLiveStartIsolated = "live-start-isolated"
	MachineJobLiveStop          = "live-stop"
	MachineJobListDirs          = "list-dirs"
	MachineJobDirectChanges     = "direct-changes"
	MachineJobDirectFiles       = "direct-files"
	MachineJobListPorts         = "list-ports"
	MachineJobPreviewOpen       = "preview-open"
)

// ListPortsRequest asks a machine which local ports answer; those of
// programs started under CWD are marked.
type ListPortsRequest struct {
	CWD string `json:"cwd"`
}

// PortList is a machine's answer to ListPortsRequest.
type PortList struct {
	Items []LocalPort `json:"items"`
}

// LocalPort is a TCP port a program on a machine listens on.
type LocalPort struct {
	Port    int    `json:"port"`
	Process string `json:"process,omitempty"`
	// Here tells the program was started in the folder asked about.
	Here bool `json:"here,omitempty"`
}

// PreviewOpenRequest asks a machine to offer connections to one of its
// local ports for a preview, until the plane no longer knows the preview.
type PreviewOpenRequest struct {
	ID   string `json:"id"`
	Port int    `json:"port"`
}

const MachineJobDirectWorktree = "direct-worktree"

type DirectWorktreeRequest struct {
	CWD      string    `json:"cwd"`
	Deadline time.Time `json:"deadline"`
}

type DirectWorktreeResult struct {
	CWD string `json:"cwd"`
}

// ListDirs asks a host for the subfolders of Path, for the folder picker.
type ListDirs struct {
	Path string `json:"path"`
}

// LiveStart asks a host to start the agent session behind a live
// conversation. The session connects back to the plane as HostID.
type LiveStart struct {
	HostID         string `json:"hostId"`
	ConversationID string `json:"conversationId"`
	Name           string `json:"name,omitempty"`
	CWD            string `json:"cwd,omitempty"`
	Transport      string `json:"transport"`
	// Runtime names an ACP runtime; the host starts it with the launcher it
	// detected, since only the host knows how the agent is installed there.
	// Command and Args are used instead when set.
	Runtime string   `json:"runtime,omitempty"`
	Command string   `json:"command,omitempty"`
	Args    []string `json:"args,omitempty"`
	// Thread resumes this agent-native session instead of starting one.
	Thread      string `json:"thread,omitempty"`
	SandboxMode string `json:"sandboxMode,omitempty"`
	// Isolation runs the agent in the sandbox. Fresh is set the first time:
	// in a Git folder the host then makes a worktree for the conversation
	// and answers with its path.
	Isolation *Isolation `json:"isolation,omitempty"`
	Fresh     bool       `json:"fresh,omitempty"`
	// Repo and Base, with Fresh, ask for a worktree of a repository from
	// agentd's own cache in place of CWD.
	Repo string `json:"repo,omitempty"`
	Base string `json:"base,omitempty"`
}

// LiveFrameLimit bounds one live session frame on every WebSocket hop. The
// library default (32 KiB) is smaller than an agent's tool output, and a
// frame over the limit drops the connection.
const LiveFrameLimit = 16 << 20

// LiveStop asks a host to end a live session it started.
type LiveStop struct {
	HostID string `json:"hostId"`
}

type DirectChangesRequest struct {
	CWD  string `json:"cwd"`
	File string `json:"file,omitempty"`
}

// DirectFilesRequest asks a machine for a folder listing, or with Read a
// file's text, at Path under CWD. The machine refuses paths that leave CWD.
type DirectFilesRequest struct {
	CWD  string `json:"cwd"`
	Path string `json:"path,omitempty"`
	Read bool   `json:"read,omitempty"`
}

// MachineJob is work the plane asks one execution host to perform locally.
type MachineJob struct {
	ID          string          `json:"id"`
	MachineID   string          `json:"machineId"`
	Kind        string          `json:"kind"`
	Payload     json.RawMessage `json:"payload,omitempty"`
	Status      string          `json:"status"`
	Result      json.RawMessage `json:"result,omitempty"`
	Error       string          `json:"error,omitempty"`
	RequestedAt time.Time       `json:"requestedAt"`
	StartedAt   *time.Time      `json:"startedAt,omitempty"`
	CompletedAt *time.Time      `json:"completedAt,omitempty"`
}

// MachineMetrics is the latest host-level resource sample.
type MachineMetrics struct {
	CPUPercent  float64   `json:"cpuPercent"`
	MemoryUsed  uint64    `json:"memoryUsedBytes"`
	MemoryTotal uint64    `json:"memoryTotalBytes"`
	DiskUsed    uint64    `json:"diskUsedBytes"`
	DiskTotal   uint64    `json:"diskTotalBytes"`
	CollectedAt time.Time `json:"collectedAt"`
}

// Event is one append-only execution fact for a run.
type Event struct {
	RunID   string         `json:"runId"`
	Seq     int            `json:"seq"`
	TS      time.Time      `json:"ts"`
	Type    string         `json:"type"`
	Payload map[string]any `json:"payload,omitempty"`
}

// What a run fails with when the agent's turn ended in an error. Only
// The first three may pass by themselves; the others need a person.
const (
	CodeAgentError       = "E_AGENT_ERROR"
	CodeModelRateLimit   = "E_MODEL_RATE_LIMIT"
	CodeModelUnavailable = "E_MODEL_UNAVAILABLE"

	CodeModelAuth     = "E_MODEL_AUTH"
	CodeModelQuota    = "E_MODEL_QUOTA"
	CodeModelContext  = "E_MODEL_CONTEXT"
	CodeModelNotFound = "E_MODEL_NOT_FOUND"
)

// MayPass tells whether a run that failed with this code is worth trying
// again as it is.
func MayPass(code string) bool {
	return code == CodeAgentError || code == CodeModelRateLimit || code == CodeModelUnavailable
}

// Event type constants.
const (
	EventRunCreated = "run.created"
	EventRunLeased  = "run.leased"
	EventRunStarted = "run.started"
	// EventRunOutcome is the agent saying what came of a task run.
	EventRunOutcome      = "run.outcome"
	EventAgentMessage    = "agent.message"
	EventToolCall        = "tool.call"
	EventToolResult      = "tool.result"
	EventRunFinished     = "run.finished"
	EventRunLeaseExpired = "run.lease_expired"
	// EventRunInterrupted: agentd stopped the run on purpose, or restarted
	// without it; the run waits for that machine.
	EventRunInterrupted = "run.interrupted"
	// EventRunResumed: the attempt continues the earlier agent session.
	EventRunResumed = "run.resumed"
	// EventRunResumeSkipped: the attempt could not continue and starts fresh.
	EventRunResumeSkipped = "run.resume_skipped"
	// EventRunRetryScheduled: the agent's model failed; the run is tried
	// again later.
	EventRunRetryScheduled = "run.retry_scheduled"
	// EventRunMessage: a person told the agent something while it worked.
	// It ends as delivered, or as missed with one of the reasons below.
	EventRunMessage          = "run.message"
	EventRunMessageDelivered = "run.message_delivered"
	EventRunMessageMissed    = "run.message_missed"
)

// MessageToRunning is the type of an AgentMessage a person sent to an agent
// while it worked. It waits in the mailbox for the run's machine; agents that
// read their own mail do not see it.
const MessageToRunning = "running"

// Why a run's agent did not get a message.
const (
	MessageUnsupported = "unsupported" // it takes none while it works
	MessageFailed      = "failed"      // it refused this one
	MessageLate        = "late"        // the run ended first
)

// Agent is a persistent agent configuration. It is not a process: runs bind to
// an agent, and the agent selects a runner backend.
type Agent struct {
	ID           string   `json:"id"`
	WorkspaceID  string   `json:"workspaceId"`
	WorkspaceIDs []string `json:"workspaceIds,omitempty"`
	MachineID    string   `json:"machineId,omitempty"`
	Name         string   `json:"name"`
	Instructions string   `json:"instructions"`
	Backend      string   `json:"backend"`
	// Role marks Tandemesh's own agents (the assistant); the API never sets it.
	Role        string         `json:"role,omitempty"`
	Model       string         `json:"model"`
	SessionMode string         `json:"sessionMode,omitempty"`
	Tools       map[string]any `json:"tools"`
	CreatedAt   time.Time      `json:"createdAt"`
	UpdatedAt   time.Time      `json:"updatedAt"`
}

// Trigger kinds for event automations.
const (
	TriggerAny     = "any"
	TriggerCreated = "created"
	TriggerUpdated = "updated"
	TriggerLabel   = "label"
	TriggerAssign  = "assign"
	TriggerComment = "comment"
	// TriggerPullRequest is separate from TriggerAny, which is about issues.
	TriggerPullRequest = "pull_request"
	// TriggerPullRequestMerged is for work that must wait for the merge,
	// such as deploying.
	TriggerPullRequestMerged = "pull_request_merged"
)

// ApprovalTTL is how long a run waits for a decision. A phone gets no push
// message, so whoever decides may be hours away.
const ApprovalTTL = 24 * time.Hour

// Approval is a pending human decision for a tool call.
type Approval struct {
	ID          string     `json:"id"`
	WorkspaceID string     `json:"workspaceId,omitempty"`
	RunID       string     `json:"runId"`
	Tool        string     `json:"tool"`
	Command     string     `json:"command"`
	Risk        string     `json:"risk"`
	Status      string     `json:"status"`
	RequestedAt time.Time  `json:"requestedAt"`
	ExpiresAt   time.Time  `json:"expiresAt"`
	DecidedAt   *time.Time `json:"decidedAt,omitempty"`
	DecidedBy   string     `json:"decidedBy,omitempty"`
	MessageRef  string     `json:"messageRef,omitempty"`
}

// Approval statuses.
const (
	ApprovalPending  = "pending"
	ApprovalApproved = "approved"
	ApprovalDenied   = "denied"
	ApprovalExpired  = "expired"
)

// Writeback is a queued result publication to an external system.
// Connection is an authenticated link to one platform account. It belongs to
// no workspace: workspaces receive its projects through ResourceBindings.
type Connection struct {
	ID              string     `json:"id"`
	Provider        string     `json:"provider"`
	Name            string     `json:"name"`
	Status          string     `json:"status"` // pending|connected|needs_reauth|revoked
	AuthMethod      string     `json:"authMethod"`
	SyncDirection   string     `json:"syncDirection"`
	Instance        string     `json:"instance"`
	BaseURL         string     `json:"baseUrl"`
	AccountLogin    string     `json:"accountLogin"`
	ExecutionMode   string     `json:"executionMode"`
	RunnerMachineID string     `json:"runnerMachineId"`
	TokenExpiresAt  *time.Time `json:"tokenExpiresAt,omitempty"`
	LastCallbackAt  *time.Time `json:"lastCallbackAt,omitempty"`
	Enabled         bool       `json:"enabled"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
	// Bindings are those in the workspace a listing was made for; AllBindings
	// span every workspace.
	Bindings    []*ResourceBinding `json:"bindings,omitempty"`
	AllBindings []*ResourceBinding `json:"allBindings,omitempty"`
	// Listener is a chat connection's long connection: "connected" or
	// the last error; empty when it holds none.
	Listener string `json:"listener,omitempty"`
	// Settings are the connection's own options the platform declares,
	// such as where agents write documents. Never secrets.
	Settings map[string]string `json:"settings,omitempty"`
}

// DocWrite is one document an agent asked to write to a platform: kept as
// the record of what was written, by which run, and whether it was allowed.
type DocWrite struct {
	ID           string    `json:"id"`
	WorkspaceID  string    `json:"workspaceId"`
	RunID        string    `json:"runId,omitempty"`
	ConnectionID string    `json:"connectionId"`
	Provider     string    `json:"provider"`
	Action       string    `json:"action"` // create|append
	Target       string    `json:"target"` // parent for create, document for append
	Title        string    `json:"title,omitempty"`
	Body         string    `json:"body"`
	Status       string    `json:"status"`
	ApprovalID   string    `json:"approvalId,omitempty"`
	URL          string    `json:"url,omitempty"`
	Error        string    `json:"error,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// Document write actions and statuses.
const (
	DocCreate = "create"
	DocAppend = "append"

	DocWritePending = "pending_approval"
	DocWriteWriting = "writing"
	DocWriteDone    = "written"
	DocWriteDenied  = "denied"
	DocWriteFailed  = "failed"
)

type ConnectionAccount struct {
	ID                string    `json:"id"`
	ConnectionID      string    `json:"connectionId"`
	Provider          string    `json:"provider"`
	Kind              string    `json:"kind"` // org|user|bot
	MemberID          string    `json:"memberId,omitempty"`
	Login             string    `json:"login"`
	Email             string    `json:"email,omitempty"`
	ExternalID        string    `json:"externalId,omitempty"`
	CredentialSubject string    `json:"credentialSubject"`
	IsDefault         bool      `json:"isDefault"`
	CreatedAt         time.Time `json:"createdAt"`
	UpdatedAt         time.Time `json:"updatedAt"`
}

type MemberIdentity struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspaceId"`
	MemberID    string `json:"memberId"`
	Provider    string `json:"provider"`
	// BaseURL is the platform server; empty for the cloud service.
	BaseURL           string    `json:"baseUrl,omitempty"`
	ExternalID        string    `json:"externalId"`
	Login             string    `json:"login"`
	Email             string    `json:"email,omitempty"`
	CredentialSubject string    `json:"credentialSubject"`
	CreatedAt         time.Time `json:"createdAt"`
	UpdatedAt         time.Time `json:"updatedAt"`
}

type ExternalIdentity struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	Provider    string    `json:"provider"`
	ExternalID  string    `json:"externalId"`
	Login       string    `json:"login"`
	Email       string    `json:"email,omitempty"`
	MemberID    string    `json:"memberId"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type ResourceBinding struct {
	ID           string            `json:"id"`
	WorkspaceID  string            `json:"workspaceId"`
	ConnectionID string            `json:"connectionId"`
	Provider     string            `json:"provider"`
	ExternalID   string            `json:"externalId"`
	Name         string            `json:"name"`
	Kind         string            `json:"kind"` // repo|project|channel|resource
	Direction    string            `json:"direction"`
	AccountID    string            `json:"accountId,omitempty"`
	Settings     map[string]string `json:"settings,omitempty"`
	Enabled      bool              `json:"enabled"`
	LastSyncedAt *time.Time        `json:"lastSyncedAt,omitempty"`
	LastError    string            `json:"lastError,omitempty"`
	CreatedAt    time.Time         `json:"createdAt"`
	UpdatedAt    time.Time         `json:"updatedAt"`
}

type AssignmentRule struct {
	ID           string `json:"id"`
	WorkspaceID  string `json:"workspaceId"`
	Name         string `json:"name"`
	Provider     string `json:"provider"`
	Instance     string `json:"instance"`
	Label        string `json:"label"`
	Author       string `json:"author"`
	Assignee     string `json:"assignee"`
	AgentID      string `json:"agentId"`
	GroupID      string `json:"groupId"`
	Repo         string `json:"repo"`
	AutoDispatch bool   `json:"autoDispatch"`
	// Skip keeps the rule off the work items that fail the basic check.
	Skip      Skip      `json:"skip,omitzero"`
	Policy    string    `json:"policy"`
	Enabled   bool      `json:"enabled"`
	Priority  int       `json:"priority"`
	CreatedAt time.Time `json:"createdAt"`
}

// Connection statuses.
const (
	ConnectionPending     = "pending"
	ConnectionConnected   = "connected"
	ConnectionNeedsReauth = "needs_reauth"
	ConnectionRevoked     = "revoked"
)

type Writeback struct {
	ID           string     `json:"id"`
	RunID        string     `json:"runId"`
	Provider     string     `json:"provider"`
	ConnectionID string     `json:"connectionId"`
	AccountID    string     `json:"accountId,omitempty"`
	Action       string     `json:"action"` // comment|attach
	Work         WorkRef    `json:"work"`
	Markdown     string     `json:"markdown,omitempty"`
	URL          string     `json:"url,omitempty"`
	Kind         string     `json:"kind,omitempty"`
	Attempts     int        `json:"attempts"`
	NextAt       time.Time  `json:"nextAt"`
	DoneAt       *time.Time `json:"doneAt,omitempty"`
	LastError    string     `json:"lastError,omitempty"`
}

// Automation is a unified scheduled or event-triggered agent action.
type Automation struct {
	ID           string            `json:"id"`
	WorkspaceID  string            `json:"workspaceId"`
	Name         string            `json:"name"`
	Schedule     string            `json:"schedule,omitempty"`
	Provider     string            `json:"provider,omitempty"`
	Instance     string            `json:"instance,omitempty"`
	TriggerKind  string            `json:"triggerKind,omitempty"`
	TriggerValue string            `json:"triggerValue,omitempty"`
	Writeback    map[string]any    `json:"writeback,omitempty"`
	StateMap     map[string]string `json:"stateMap,omitempty"`
	ConnectionID string            `json:"connectionId,omitempty"`
	// ConnectionInferred records that ConnectionID was inferred from the
	// project binding rather than chosen explicitly, so a binding takeover may
	// follow the project. It is internal state.
	ConnectionInferred bool   `json:"-"`
	Priority           int    `json:"priority,omitempty"`
	AgentID            string `json:"agentId"`
	// GroupID hands the work to a group instead, which takes it through its
	// flow: the event's task, or the automation's own task with the prompt.
	GroupID  string `json:"groupId,omitempty"`
	Repo     string `json:"repo"`
	Base     string `json:"base"`
	Prompt   string `json:"prompt"`
	Enabled  bool   `json:"enabled"`
	Precheck string `json:"precheck,omitempty"`
	// Skip leaves alone the work items that fail the basic check.
	Skip               Skip       `json:"skip,omitzero"`
	MissedGraceSeconds int        `json:"missedGraceSeconds"`
	SessionID          string     `json:"sessionId,omitempty"`
	ReuseSession       bool       `json:"reuseSession"`
	LastStatus         string     `json:"lastStatus,omitempty"`
	LastError          string     `json:"lastError,omitempty"`
	CreatedBy          string     `json:"createdBy,omitempty"`
	NextRun            *time.Time `json:"nextRun,omitempty"`
	LastRun            *time.Time `json:"lastRun,omitempty"`
	CreatedAt          time.Time  `json:"createdAt"`
}

// Task is the projection of an external work item. The source system remains
// the record; this row exists so the workspace can be task-first.
type Task struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspaceId"`
	Provider    string `json:"provider"`
	Instance    string `json:"instance"`
	// InstanceName is the display name of the source project, derived on read.
	InstanceName string `json:"instanceName,omitempty"`
	WorkType     string `json:"workType"`
	WorkID       string `json:"workId"`
	URL          string `json:"url"`
	Revision     string `json:"revision"`
	// A pull request's branches; HeadRepo differs from Instance for a fork.
	HeadBranch         string              `json:"headBranch,omitempty"`
	HeadRepo           string              `json:"headRepo,omitempty"`
	BaseBranch         string              `json:"baseBranch,omitempty"`
	Title              string              `json:"title"`
	Body               string              `json:"body"`
	Labels             []string            `json:"labels"`
	Author             string              `json:"author"`
	Assignee           string              `json:"assignee"`
	AssigneeMemberID   string              `json:"assigneeMemberId,omitempty"`
	Origin             string              `json:"origin,omitempty"`
	Fields             map[string][]string `json:"fields,omitempty"`
	AssigneeAgentID    string              `json:"assigneeAgentId"`
	AssigneeGroupID    string              `json:"assigneeGroupId"`
	AutoDispatchedAt   *time.Time          `json:"autoDispatchedAt,omitempty"`
	Status             string              `json:"status"`
	PlatformState      string              `json:"platformState"`
	PlatformStateGroup string              `json:"platformStateGroup"`
	ExecutionState     string              `json:"executionState"`
	Execution          *TaskExecution      `json:"execution,omitempty"`
	InboxState         string              `json:"inboxState"`
	InboxReadAt        *time.Time          `json:"inboxReadAt,omitempty"`
	IterationID        string              `json:"iterationId,omitempty"`
	ParentID           string              `json:"parentId,omitempty"`
	DoneAt             *time.Time          `json:"doneAt,omitempty"`
	RunCount           int                 `json:"runCount"`
	CommentCount       int                 `json:"commentCount"`
	LastComment        string              `json:"lastComment,omitempty"`
	LastCommentBy      string              `json:"lastCommentBy,omitempty"`
	ActiveRuns         int                 `json:"activeRuns"`
	ActiveAgentID      string              `json:"activeAgentId"`
	FailedRuns         int                 `json:"failedRuns"`
	Succeeded          int                 `json:"succeededRuns"`
	ReadyToClose       bool                `json:"readyToClose"`
	CreatedAt          time.Time           `json:"createdAt"`
	UpdatedAt          time.Time           `json:"updatedAt"`
	SyncedAt           time.Time           `json:"syncedAt"`
}

// Where agents are with a task, next to its status on its platform.
const (
	ExecutionNeedsYou = "needs_you"
	ExecutionRunning  = "running"
	ExecutionQueued   = "queued"
	ExecutionFailed   = "failed"
	// ExecutionToReview is work that ended well and waits for a person to
	// look at it; closing the task or running again ends it.
	ExecutionToReview = "to_review"
	// ExecutionSkipped is a run that ended well after its agent found
	// nothing to do: a repeated event, an update it does not handle.
	ExecutionSkipped = "skipped"
)

// What an agent says came of its run of a task.
const (
	RunOutcomeDone = "done"
	// RunOutcomeSkipped: nothing to do here.
	RunOutcomeSkipped = "skipped"
	// RunOutcomeHandedBack: a person should take it, such as work outside
	// what the agent may do or a decision only they can make.
	RunOutcomeHandedBack = "handed_back"
)

// ValidRunOutcome reports whether an agent may report o.
func ValidRunOutcome(o string) bool {
	return o == RunOutcomeDone || o == RunOutcomeSkipped || o == RunOutcomeHandedBack
}

// TaskExecution is where agents are with a task; a task nothing happens on
// has none. It is derived on read.
type TaskExecution struct {
	State string `json:"state"`
	// Reason is the attention reason when the task needs a person, or
	// "unpublished" for a group's finished work that could not be pushed.
	Reason      string `json:"reason,omitempty"`
	RunID       string `json:"runId,omitempty"`
	SessionID   string `json:"sessionId,omitempty"`
	AgentID     string `json:"agentId,omitempty"`
	MachineID   string `json:"machineId,omitempty"`
	MachineName string `json:"machineName,omitempty"`
	// Note is the agent's reason when it skipped the task or handed it back.
	Note  string    `json:"note,omitempty"`
	Since time.Time `json:"since"`
}

type ImportBatch struct {
	ID           string     `json:"id"`
	WorkspaceID  string     `json:"workspaceId"`
	Provider     string     `json:"provider"`
	ConnectionID string     `json:"connectionId"`
	Query        string     `json:"query"`
	Status       string     `json:"status"`
	Imported     int        `json:"imported"`
	NextStartAt  int        `json:"nextStartAt"`
	Limit        int        `json:"limit"`
	Failed       int        `json:"failed"`
	Error        string     `json:"error,omitempty"`
	CreatedAt    time.Time  `json:"createdAt"`
	FinishedAt   *time.Time `json:"finishedAt,omitempty"`
}

type TaskField struct {
	TaskID   string `json:"taskId"`
	Provider string `json:"provider"`
	Key      string `json:"key"`
	Value    string `json:"value"`
}

type TaskAttachment struct {
	ID         string    `json:"id"`
	TaskID     string    `json:"taskId"`
	Provider   string    `json:"provider"`
	ExternalID string    `json:"externalId"`
	Name       string    `json:"name"`
	URL        string    `json:"url"`
	Mime       string    `json:"mime,omitempty"`
	Size       int64     `json:"size,omitempty"`
	Author     string    `json:"author,omitempty"`
	Source     string    `json:"source,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
}

type TaskCommitLink struct {
	ID          string    `json:"id"`
	TaskID      string    `json:"taskId"`
	WorkspaceID string    `json:"workspaceId"`
	Provider    string    `json:"provider"`
	Repo        string    `json:"repo"`
	SHA         string    `json:"sha"`
	URL         string    `json:"url"`
	Message     string    `json:"message"`
	Author      string    `json:"author,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
}

type TaskPullRequest struct {
	ID           string     `json:"id"`
	TaskID       string     `json:"taskId"`
	WorkspaceID  string     `json:"workspaceId"`
	Provider     string     `json:"provider"`
	Repo         string     `json:"repo"`
	Number       int        `json:"number"`
	URL          string     `json:"url"`
	Title        string     `json:"title"`
	State        string     `json:"state"`
	Branch       string     `json:"branch,omitempty"`
	Author       string     `json:"author,omitempty"`
	BacklinkedAt *time.Time `json:"backlinkedAt,omitempty"`
	CreatedAt    time.Time  `json:"createdAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`
}

// Task statuses.
const (
	TaskOpen       = "open"
	TaskInProgress = "in_progress"
	TaskDone       = "done"
	// TaskCancelled is a task closed without being done (a platform
	// "cancelled" state); it is never dispatched to an agent.
	TaskCancelled = "cancelled"
)

// Agent roles on a task.
const (
	RoleLead        = "lead"
	RoleImplementer = "implementer"
	RoleReviewer    = "reviewer"
)

// TaskNote is a local instruction for the agents working a task. It is not
// written back to the source system.
type TaskNote struct {
	ID        string    `json:"id"`
	TaskID    string    `json:"taskId"`
	Author    string    `json:"author"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
}

// TaskInbox is one user's triage state for a task.
type TaskInbox struct {
	TaskID    string     `json:"taskId"`
	UserID    string     `json:"userId"`
	State     string     `json:"state"`
	ReadAt    *time.Time `json:"readAt,omitempty"`
	UpdatedAt time.Time  `json:"updatedAt"`
}

// Isolation is what an isolated run may use besides its own folder, its
// agent and the agent's model.
type Isolation struct {
	// Domains are more sites it may reach, as "host", "*.host" or either
	// with a port.
	Domains []string `json:"domains"`
	// Guest: a guest started the run, or the conversation it goes on in, so
	// nothing of the owner's own may come along.
	Guest bool `json:"guest,omitempty"`
	// Open leaves the sandbox out for a guest whose owner chose so. The
	// host still checks that no personal subscription is used. An agentd too
	// old to know this isolates the agent.
	Open bool `json:"open,omitempty"`
}

// Workspace partitions the local workspace list into projects.
type Workspace struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
	// Workdir is the directory on the execution machine where task runs
	// without a repository start; it need not be a git checkout.
	Workdir string `json:"workdir,omitempty"`
	// Instructions is plain text every agent working in the workspace reads,
	// alone or in a group; who does what belongs in a group's charter.
	Instructions string `json:"instructions,omitempty"`
	// Isolation keeps its agents' runs inside a sandbox; nil runs them as
	// the machine's user.
	Isolation *Isolation `json:"isolation,omitempty"`
	CreatedAt time.Time  `json:"createdAt"`
	// DisabledAt is when the workspace was stopped: hidden, with syncing and
	// automations paused, until it is restored or deleted for good.
	DisabledAt *time.Time `json:"disabledAt,omitempty"`
}

// Group is a named team of agents inside a workspace.
type Group struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspaceId"`
	Name        string `json:"name"`
	Description string `json:"description"`
	// Flow is the group's own order of work; nil works the default flow.
	Flow *GroupFlow `json:"flow,omitempty"`
	// OwnFlow is the group's own flow in the steps every flow uses. It
	// replaces Flow once the group saves its flow again.
	OwnFlow   *Flow     `json:"ownFlow,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// GroupMember links an agent to a group with a role. A group has at most one
// lead, who receives the group's tasks and decides who works on them. Duty is
// what the agent does in this group: an agent in several groups, or several
// workspaces, has a duty in each, and none of its own.
type GroupMember struct {
	GroupID string `json:"groupId"`
	AgentID string `json:"agentId"`
	Role    string `json:"role"`
	Duty    string `json:"duty,omitempty"`
}

// GroupMemory is a lesson a group keeps across tasks. It is an execution
// fact, written by members or people, and goes into every member's prompt.
type GroupMemory struct {
	ID        string    `json:"id"`
	GroupID   string    `json:"groupId"`
	Body      string    `json:"body"`
	Source    string    `json:"source"` // run id, or "manual"
	CreatedAt time.Time `json:"createdAt"`
}

// Group run phases, in order. A run without a reviewer skips review; one
// with a single piece of work skips the summary.
const (
	GroupPhasePlan = "plan"
	// GroupPhaseConfirm waits for a person to approve the lead's plan for a feature.
	GroupPhaseConfirm = "confirm"
	GroupPhaseWork    = "work"
	GroupPhaseReview  = "review"
	GroupPhaseSummary = "summary"

	GroupKindInvestigate = "investigate"
	GroupKindBug         = "bug"
	GroupKindFeature     = "feature"

	GroupRunRunning   = "running"
	GroupRunSucceeded = "succeeded"
	GroupRunFailed    = "failed"
	GroupRunCancelled = "cancelled"
)

// GroupRun is one task worked by a group: the lead plans, members work
// (several at once, or one after another), a reviewer checks, and the lead
// sums up. The group is the task's only executor; its members are not.
type GroupRun struct {
	ID           string            `json:"id"`
	WorkspaceID  string            `json:"workspaceId"`
	GroupID      string            `json:"groupId"`
	TaskID       string            `json:"taskId"`
	AutomationID string            `json:"automationId,omitempty"`
	Revision     string            `json:"revision,omitempty"`
	Status       string            `json:"status"`
	Phase        string            `json:"phase"`
	Round        int               `json:"round"`
	Repo         string            `json:"repo,omitempty"`
	Sequential   bool              `json:"sequential"`
	Assignments  []GroupAssignment `json:"assignments"`
	PlanRunID    string            `json:"planRunId,omitempty"`
	ReviewRunID  string            `json:"reviewRunId,omitempty"`
	SummaryRunID string            `json:"summaryRunId,omitempty"`
	Feedback     string            `json:"feedback,omitempty"`
	Error        string            `json:"error,omitempty"`
	// ApprovalNote is what the person added when approving the plan; the
	// members and the reviewer work to it.
	ApprovalNote string `json:"approvalNote,omitempty"`
	// Kind is what the lead judged the task to be: investigate, bug or feature.
	Kind string `json:"kind,omitempty"`
	// GateID is the decision a person makes on the plan, while confirming.
	GateID string `json:"gateId,omitempty"`
	// WorktreeRunID is the run whose worktree every member works in, so each
	// one sees the code the others changed.
	WorktreeRunID string `json:"worktreeRunId,omitempty"`
	// PublishJobID is the git job that commits, pushes and opens a draft pull
	// request for the shared worktree once the flow ends. PullRequest is its
	// URL; PublishError says why it could not be opened. People merge.
	PublishJobID string `json:"publishJobId,omitempty"`
	// HandoffJobID pushes the group's work from the machine that holds it,
	// so a member on another machine can continue from the branch.
	HandoffJobID string `json:"handoffJobId,omitempty"`
	PullRequest  string `json:"pullRequest,omitempty"`
	PublishError string `json:"publishError,omitempty"`
	// Flow is the flow this run follows, fixed when it starts; Step indexes
	// the current step.
	Flow GroupFlow `json:"flow,omitzero"`
	Step int       `json:"step"`
	// Planned is the lead's plan: the parts each lead-assigned work step
	// hands out.
	Planned []GroupAssignment `json:"planned,omitempty"`
	// Spec is the group's own flow the run copied when it started; a run
	// without it follows Flow. Slots says which member fills each of
	// Spec's slots.
	Spec      *Flow             `json:"spec,omitempty"`
	Slots     map[string]string `json:"slots,omitempty"`
	CreatedAt time.Time         `json:"createdAt"`
	UpdatedAt time.Time         `json:"updatedAt"`
}

// GroupAssignment is one member's part of a group run.
type GroupAssignment struct {
	AgentID string `json:"agentId"`
	Task    string `json:"task"`
	RunID   string `json:"runId,omitempty"`
	// Step is the flow step the part belongs to.
	Step int `json:"step"`
}

type CommentThread struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	TaskID      string    `json:"taskId"`
	Provider    string    `json:"provider"`
	ExternalID  string    `json:"externalId"`
	Source      string    `json:"source"`
	Resolved    bool      `json:"resolved"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// CommentDelivery records one outbound comment target outcome.
type CommentDelivery struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	TaskID      string    `json:"taskId"`
	CommentID   string    `json:"commentId"`
	Provider    string    `json:"provider"`
	Status      string    `json:"status"` // pending|sent|failed|uncertain
	ExternalID  string    `json:"externalId,omitempty"`
	Error       string    `json:"error,omitempty"`
	Attempts    int       `json:"attempts"`
	UpdatedAt   time.Time `json:"updatedAt"`
}
type ExternalComment struct {
	ID               string    `json:"id"`
	TaskID           string    `json:"taskId"`
	Provider         string    `json:"provider"`
	ExternalID       string    `json:"externalId"`
	Author           string    `json:"author"`
	Body             string    `json:"body"`
	ThreadID         string    `json:"threadId,omitempty"`
	ParentExternalID string    `json:"parentExternalId,omitempty"`
	AuthorExternalID string    `json:"authorExternalId,omitempty"`
	AuthorMemberID   string    `json:"authorMemberId,omitempty"`
	Direction        string    `json:"direction,omitempty"`
	CreatedAt        time.Time `json:"createdAt"`
}

type SyncCursor struct {
	ConnectionID           string    `json:"connectionId"`
	BindingID              string    `json:"bindingId,omitempty"`
	Cursor                 time.Time `json:"cursor"`
	LastSyncedAt           time.Time `json:"lastSyncedAt"`
	LastFullAt             time.Time `json:"lastFullAt"`
	CommentAutomationSince time.Time `json:"-"`
	LastError              string    `json:"lastError"`
}

type WebhookDelivery struct {
	ID           string    `json:"id"`
	Provider     string    `json:"provider"`
	AutomationID string    `json:"automationId"`
	Delivery     string    `json:"delivery"`
	Kind         string    `json:"kind"`
	Status       string    `json:"status"`
	Reason       string    `json:"reason"`
	RunID        string    `json:"runId"`
	Body         string    `json:"body,omitempty"`
	Attempts     int       `json:"attempts"`
	CreatedAt    time.Time `json:"createdAt"`
}

// TaskEvent records a human or system action on a task projection.
type TaskEvent struct {
	ID        string         `json:"id"`
	TaskID    string         `json:"taskId"`
	Actor     string         `json:"actor"`
	Type      string         `json:"type"`
	Payload   map[string]any `json:"payload,omitempty"`
	CreatedAt time.Time      `json:"createdAt"`
}

// SavedView is a named task filter inside a workspace.
type SavedView struct {
	ID          string            `json:"id"`
	WorkspaceID string            `json:"workspaceId"`
	Name        string            `json:"name"`
	Filters     map[string]string `json:"filters"`
	CreatedAt   time.Time         `json:"createdAt"`
}

// Iteration is a sprint-like period inside a workspace.
type Iteration struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	Name        string    `json:"name"`
	StartDate   string    `json:"startDate"`
	EndDate     string    `json:"endDate"`
	Status      string    `json:"status"`
	TaskCount   int       `json:"taskCount"`
	DoneCount   int       `json:"doneCount"`
	CreatedAt   time.Time `json:"createdAt"`
}

// BurndownPoint is one day of an iteration burndown.
type BurndownPoint struct {
	Date      string `json:"date"`
	Remaining int    `json:"remaining"`
	Total     int    `json:"total"`
}

// IterationStats summarises an iteration.
type IterationStats struct {
	Total      int `json:"total"`
	Done       int `json:"done"`
	Open       int `json:"open"`
	InProgress int `json:"inProgress"`
}

// Skill is a workspace-scoped playbook injected into agent prompts.
type Skill struct {
	ID          string   `json:"id"`
	WorkspaceID string   `json:"workspaceId"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Version     string   `json:"version,omitempty"`
	Source      string   `json:"source"`
	SourceURL   string   `json:"sourceUrl,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	Enabled     bool     `json:"enabled"`
	Checksum    string   `json:"checksum,omitempty"`
	Body        string   `json:"body"`
	// Files are what the skill brings beside its SKILL.md, without content.
	Files     []SkillFile `json:"files,omitempty"`
	CreatedAt time.Time   `json:"createdAt"`
	UpdatedAt time.Time   `json:"updatedAt"`
}

// TaskComment is a local discussion entry on a task.
type TaskComment struct {
	ID        string    `json:"id"`
	TaskID    string    `json:"taskId"`
	Author    string    `json:"author"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
}

// Task execution states used by the dispatch/DAG layer.
const (
	TaskExecutionPending    = "pending"
	TaskExecutionReady      = "ready"
	TaskExecutionDispatched = "dispatched"
	TaskExecutionCompleted  = "completed"
	TaskExecutionFailed     = "failed"
	TaskExecutionBlocked    = "blocked"
)

// Dispatch statuses.
const (
	DispatchPending       = "pending"
	DispatchRunning       = "running"
	DispatchSucceeded     = "succeeded"
	DispatchFailed        = "failed"
	DispatchCancelled     = "cancelled"
	DispatchCircuitBroken = "circuit_broken"
)

// Dispatch is one execution attempt of a task. The task outlives dispatches.
type Dispatch struct {
	ID            string     `json:"id"`
	TaskID        string     `json:"taskId"`
	WorkspaceID   string     `json:"workspaceId"`
	RunID         string     `json:"runId,omitempty"`
	AgentID       string     `json:"agentId,omitempty"`
	Attempt       int        `json:"attempt"`
	Status        string     `json:"status"`
	Outcome       string     `json:"outcome,omitempty"`
	Result        string     `json:"result,omitempty"`
	FilesModified []string   `json:"filesModified,omitempty"`
	FailureCount  int        `json:"failureCount"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
	EndedAt       *time.Time `json:"endedAt,omitempty"`
}

// AgentMessage is mailbox mail between agent runs working the same task.
type AgentMessage struct {
	ID          string     `json:"id"`
	WorkspaceID string     `json:"workspaceId"`
	TaskID      string     `json:"taskId"`
	RunID       string     `json:"runId,omitempty"`
	DispatchID  string     `json:"dispatchId,omitempty"`
	Sender      string     `json:"sender"`
	Recipient   string     `json:"recipient"`
	Type        string     `json:"type"`
	Subject     string     `json:"subject"`
	Body        string     `json:"body"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"createdAt"`
	HandledAt   *time.Time `json:"handledAt,omitempty"`
}

// DecisionGate blocks a task until a human records a resolution.
type DecisionGate struct {
	ID         string     `json:"id"`
	TaskID     string     `json:"taskId"`
	DispatchID string     `json:"dispatchId,omitempty"`
	Question   string     `json:"question"`
	Options    []string   `json:"options"`
	Resolution string     `json:"resolution,omitempty"`
	Status     string     `json:"status"`
	CreatedAt  time.Time  `json:"createdAt"`
	ResolvedAt *time.Time `json:"resolvedAt,omitempty"`
}

// DiffAnnotation is a line-anchored review note on an agent-produced diff.
type DiffAnnotation struct {
	ID          string     `json:"id"`
	WorkspaceID string     `json:"workspaceId"`
	TaskID      string     `json:"taskId"`
	RunID       string     `json:"runId,omitempty"`
	FilePath    string     `json:"filePath"`
	Line        int        `json:"line"`
	Side        string     `json:"side"`
	Body        string     `json:"body"`
	Author      string     `json:"author"`
	Status      string     `json:"status"`
	BatchID     string     `json:"batchId,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
	SentAt      *time.Time `json:"sentAt,omitempty"`
	ResolvedAt  *time.Time `json:"resolvedAt,omitempty"`
}

// Worktree is the control-plane projection of an agent's on-disk git worktree.
type Worktree struct {
	ID                string     `json:"id"`
	WorkspaceID       string     `json:"workspaceId"`
	TaskID            string     `json:"taskId"`
	RunID             string     `json:"runId"`
	Repo              string     `json:"repo"`
	Path              string     `json:"path"`
	Branch            string     `json:"branch"`
	BaseRef           string     `json:"baseRef"`
	StartRef          string     `json:"startRef"`
	Status            string     `json:"status"`
	CheckpointComment string     `json:"checkpointComment,omitempty"`
	WorkspaceStatus   string     `json:"workspaceStatus,omitempty"`
	CreatedAt         time.Time  `json:"createdAt"`
	UpdatedAt         time.Time  `json:"updatedAt"`
	ArchivedAt        *time.Time `json:"archivedAt,omitempty"`
}

// WorktreeCleanup asks an execution machine to delete a worktree from disk.
type WorktreeCleanup struct {
	ID          string     `json:"id"`
	WorktreeID  string     `json:"worktreeId"`
	RunID       string     `json:"runId"`
	Path        string     `json:"path"`
	Repo        string     `json:"repo"`
	MachineID   string     `json:"machineId"`
	Status      string     `json:"status"`
	Attempts    int        `json:"attempts"`
	Error       string     `json:"error,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
	CompletedAt *time.Time `json:"completedAt,omitempty"`
}

// Why a run waits.
const (
	// WaitOffline: the machine it is bound to is offline.
	WaitOffline = "offline"
	// WaitBusy: the machine it is bound to, or every one that could take it,
	// is at its limit.
	WaitBusy = "busy"
	// WaitRuntime: the machine it is bound to, or every one online, lacks
	// its agent.
	WaitRuntime = "runtime"
)

// RunWait is what a run waits for. Machine is empty when any would do.
type RunWait struct {
	Reason  string `json:"reason"`
	Machine string `json:"machine,omitempty"`
	Runtime string `json:"runtime,omitempty"`
}

// WorksOnTask reports whether the run does its task's work, as opposed to
// answering a chat about the task. Only such a run says what came of it.
func (r *Run) WorksOnTask() bool {
	return r.TaskID != "" && r.Role != "chat"
}

// AgentSession is a persistent conversation with an agent across runs.
type AgentSession struct {
	ID               string     `json:"id"`
	WorkspaceID      string     `json:"workspaceId"`
	TaskID           string     `json:"taskId,omitempty"`
	AgentID          string     `json:"agentId"`
	Backend          string     `json:"backend,omitempty"`
	Model            string     `json:"model,omitempty"`
	Reasoning        string     `json:"reasoning,omitempty"`
	Mode             string     `json:"mode"`
	Title            string     `json:"title"`
	Repo             string     `json:"repo,omitempty"`
	Base             string     `json:"base,omitempty"`
	WorktreeID       string     `json:"worktreeId,omitempty"`
	Status           string     `json:"status"`
	LastRunStatus    string     `json:"lastRunStatus,omitempty"`
	BackendSessionID string     `json:"backendSessionId,omitempty"`
	LastRunID        string     `json:"lastRunId,omitempty"`
	CreatedBy        string     `json:"createdBy,omitempty"`
	Attention        *Attention `json:"attention,omitempty"`
	// WaitingFor is why the last message has not started, or what a new one
	// would wait for. Only reading one session fills it in.
	WaitingFor *RunWait   `json:"waitingFor,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  time.Time  `json:"updatedAt"`
	ClosedAt   *time.Time `json:"closedAt,omitempty"`
	Context    string     `json:"-"`
	// GroupRunID ties a chat with a group's lead to the group run it is
	// about. Such a chat is never reused for the lead's own task runs.
	GroupRunID string `json:"groupRunId,omitempty"`
	// GroupID is the group a chat was opened for from its card; the chat may
	// hand its work to that group once.
	GroupID string `json:"groupId,omitempty"`
}

// SessionMessage is one durable message in an agent conversation.
type SessionMessage struct {
	ID        string `json:"id"`
	SessionID string `json:"sessionId"`
	RunID     string `json:"runId,omitempty"`
	Role      string `json:"role"`
	Kind      string `json:"kind"`
	Text      string `json:"text"`
	// ToolCallID pairs a tool call with its result: calls made at once end
	// in any order.
	ToolCallID string    `json:"toolCallId,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
}

// TerminalSession is a live pseudo-terminal attached to a workspace session.
type TerminalEvent struct {
	TerminalID string    `json:"terminalId"`
	Seq        int       `json:"seq"`
	Data       string    `json:"data"`
	CreatedAt  time.Time `json:"createdAt"`
}

type TerminalInput struct {
	ID         string    `json:"id"`
	TerminalID string    `json:"terminalId"`
	Seq        int       `json:"seq"`
	Data       string    `json:"data"`
	CreatedAt  time.Time `json:"createdAt"`
}

type TerminalSession struct {
	ID             string `json:"id"`
	WorkspaceID    string `json:"workspaceId"`
	AgentSessionID string `json:"agentSessionId,omitempty"`
	MachineID      string `json:"machineId,omitempty"`
	Shell          string `json:"shell"`
	Cwd            string `json:"cwd,omitempty"`
	// Name is what a person called it; empty names it automatically.
	Name       string     `json:"name,omitempty"`
	Cols       int        `json:"cols"`
	Rows       int        `json:"rows"`
	Status     string     `json:"status"`
	ExitCode   *int       `json:"exitCode,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastSeenAt *time.Time `json:"lastSeenAt,omitempty"`
	// ProgramStatus is what programs in the terminal report about
	// themselves (OSC 7501), one entry per record.
	ProgramStatus []ProgramStatus `json:"programStatus,omitempty"`
	// SessionArchived: the agent session it was opened beside is archived.
	// A program running in it kept it open; it waits for the person to
	// close it.
	SessionArchived bool `json:"sessionArchived,omitempty"`
	// CLI is the agent CLI last seen running in it; reopening continues it.
	CLI *TerminalCLI `json:"cli,omitempty"`
	// Starts counts how often it was opened again.
	Starts int `json:"-"`
}

// TerminalCLI is an agent CLI a person ran in a terminal.
type TerminalCLI struct {
	Agent string `json:"agent"` // codex or claude
	// SessionID is the conversation it has open; empty before its first message.
	SessionID string `json:"sessionId,omitempty"`
	// Cwd is the folder that conversation works in.
	Cwd string `json:"cwd,omitempty"`
	// Pick: it could not be told which conversation is open.
	Pick bool `json:"pick,omitempty"`
}

var cliSession = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z_-]{0,127}$`)

// ValidCLISession says whether id is safe to put in a command line.
func ValidCLISession(id string) bool { return cliSession.MatchString(id) }

// Program states a terminal program reports through OSC 7501.
const (
	ProgramIdle    = "idle"
	ProgramWorking = "working"
	ProgramDone    = "done"
	ProgramBlocked = "blocked"
	ProgramError   = "error"
	// ProgramClear is not a state: it removes the record and those beneath it.
	ProgramClear = "clear"
)

// ProgramStatus is one OSC 7501 record of a terminal. Title and Msg come from
// the program and are untrusted display text.
type ProgramStatus struct {
	// ID is the record path, "" for the program's root record.
	ID        string    `json:"id,omitempty"`
	State     string    `json:"state"`
	Kind      string    `json:"kind,omitempty"`
	Progress  *int      `json:"progress,omitempty"`
	App       string    `json:"app,omitempty"`
	Title     string    `json:"title,omitempty"`
	Msg       string    `json:"msg,omitempty"`
	UpdatedAt time.Time `json:"updatedAt,omitzero"`
}

type SessionComment struct {
	ID        string    `json:"id"`
	SessionID string    `json:"sessionId"`
	File      string    `json:"file"`
	Line      int       `json:"line"`
	Side      string    `json:"side"`
	Body      string    `json:"body"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}
type GitJob struct {
	ID         string `json:"id"`
	SessionID  string `json:"sessionId"`
	WorktreeID string `json:"worktreeId"`
	MachineID  string `json:"machineId"`
	Path       string `json:"path"`
	Action     string `json:"action"`
	Message    string `json:"message"`
	// Branch is the one the job may push, when it was decided beforehand.
	Branch      string     `json:"branch,omitempty"`
	Status      string     `json:"status"`
	ResultJSON  string     `json:"resultJson,omitempty"`
	Error       string     `json:"error,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
	CompletedAt *time.Time `json:"completedAt,omitempty"`
}
type AgentQuestion struct {
	ID         string     `json:"id"`
	SessionID  string     `json:"sessionId"`
	RunID      string     `json:"runId"`
	Question   string     `json:"question"`
	Options    []string   `json:"options,omitempty"`
	Status     string     `json:"status"`
	Answer     string     `json:"answer,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
	AnsweredAt *time.Time `json:"answeredAt,omitempty"`
	ExpiresAt  *time.Time `json:"expiresAt,omitempty"`
}
type HistoryScan struct {
	ID          string     `json:"id"`
	MachineID   string     `json:"machineId"`
	Status      string     `json:"status"`
	Error       string     `json:"error,omitempty"`
	RequestedAt time.Time  `json:"requestedAt"`
	CompletedAt *time.Time `json:"completedAt,omitempty"`
}
type SessionShare struct {
	Token     string     `json:"token"`
	SessionID string     `json:"sessionId"`
	CreatedBy string     `json:"createdBy,omitempty"`
	CreatedAt time.Time  `json:"createdAt"`
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
}

// InstanceCovers reports whether a connection or binding scope covers a work
// item's instance: the same instance, or a parent scope such as a Plane
// workspace "acme" covering "acme/<project>".
func InstanceCovers(scope, instance string) bool {
	return scope == instance || (scope != "" && strings.HasPrefix(instance, scope+"/"))
}

// PlatformStateUnbound marks a synced task whose project is no longer bound
// to its workspace but which has execution history worth keeping.
const PlatformStateUnbound = "unbound"

// TaskClosed reports whether a task status means no more work: done or
// cancelled. Closed tasks satisfy dependencies and are not dispatched.
func TaskClosed(status string) bool {
	return status == TaskDone || status == TaskCancelled
}

// Comment writeback: whether a run's result goes to the platform as a
// comment is a project setting, in its binding's settings (off, success or
// always). A run someone asked to answer on the platform is marked with an
// idempotency key of ExplicitCommentKey and the run id.
const (
	SettingWritebackComment = "writebackComment"
	ExplicitCommentKey      = "writeback-comment:"
)
