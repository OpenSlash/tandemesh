import { apiErrorFrom, networkError } from './errors'

const JSON_HEADERS = { 'Content-Type': 'application/json' }

async function request<T>(url: string, init?: RequestInit): Promise<T> {
  const headers = new Headers(init?.headers)
  const workspace = localStorage.getItem('tandemesh.workspace')
  if (workspace) headers.set('X-Tandemesh-Workspace', workspace)
  let resp: Response
  try {
    resp = await fetch(url, { ...init, headers })
  } catch (cause) {
    if (cause instanceof DOMException && cause.name === 'AbortError') throw cause
    throw networkError(cause)
  }
  if (!resp.ok) throw apiErrorFrom(resp.status, await resp.text().catch(() => ''))
  // Some answers besides 204 have no body, such as 201 for a new dependency.
  const body = await resp.text()
  return (body ? JSON.parse(body) : undefined) as T
}

export type RunStatus =
  | 'queued'
  | 'leased'
  | 'preparing'
  | 'running'
  | 'waiting_approval'
  | 'finalizing'
  | 'succeeded'
  | 'failed'
  | 'cancelled'

export interface WorkRef {
  provider: string
  instance: string
  type: string
  id: string
  url: string
  revision: string
}

/** Why a run or session waits on a person. */
export interface Attention {
  reason: 'direct' | 'paused' | 'approval' | 'question' | 'interrupted' | 'failed' | 'terminal' | 'confirm' | 'review' | 'handed_back'
  since: string
  ref: string
}

export interface WorkState {
  id: string
  workspaceId: string
  machineId: string
  folder: string
  title: string
  kind: 'conversation' | 'terminal'
  online: boolean
  state: 'starting' | 'working' | 'waiting' | 'input' | 'idle' | 'completed' | 'failed' | 'paused' | 'unknown'
  source: string
  updatedAt: string
  stale: boolean
}

export interface AttentionItem extends Attention {
  conversationId?: string
  workspaceId: string
  runId?: string
  sessionId?: string
  /** Set when the item is answered on a task: a plan to confirm, a group that stopped, work to review. */
  taskId?: string
  automationId?: string
  title: string
  owner?: string
  /** Set when a guest started the run. */
  guestName?: string
  count?: number
  /** The agent's reason for a task it handed back. */
  note?: string
  /** Set for terminal items, which are answered in the terminal itself. */
  terminalId?: string
  kind?: 'permission' | 'question' | 'auth'
}

/** The plane's database, and how long run details stay in it. */
export interface StorageStatus {
  sizeBytes: number
  /** Reused for new data; only compacting gives it back to the disk. */
  freeBytes: number
  compactable: boolean
  runRetentionDays: number
  /** What can be chosen, with how many runs it would clear now. */
  choices: { days: number; runs: number }[]
}

export interface Run {
  /** When the retention setting deleted what the agent did on the way. */
  detailsClearedAt?: string
  attention?: Attention
  /** How much code the run changed; only on a task's runs. */
  diffStat?: { files: number; additions: number; deletions: number }
  automationId?: string
  workspaceId?: string
  createdBy?: string
  /** Set when a guest started the run. */
  guestName?: string
  id: string
  work: WorkRef
  snapshot?: { title?: string }
  agentId: string
  machineId?: string
  status: RunStatus
  priority: number
  attempt: number
  /** When a queued run is tried again after its agent's model failed. */
  retryAt?: string
  retries?: number
  waitingFor?: RunWait
  fence: number
  repo?: string
  base?: string
  branch?: string
  prompt?: string
  /** The run this one retries or regenerates. */
  variantOf?: string
  variantLabel?: string
  taskId?: string
  role?: string
  inputTokens?: number
  outputTokens?: number
  cacheReadTokens?: number
  cacheWriteTokens?: number
  costUsd?: number
  usageEstimated?: boolean
  model?: string
  errorCode?: string
  errorMessage?: string
  createdAt: string
  startedAt?: string
  endedAt?: string
  leaseExpiresAt?: string
}

/** One line of a run's timeline; the plane decides how events become lines. */
export type TimelineRow =
  | { kind: 'say'; seq: number; ts: string; text: string }
  | { kind: 'steps'; seq: number; ts: string; steps: TimelineStep[] }
  | { kind: 'plan'; seq: number; ts: string; plan: { text: string; status: 'pending' | 'started' | 'completed' }[] }
  | { kind: 'told'; seq: number; ts: string; text: string; state: string }
  | { kind: 'event'; seq: number; ts: string; event: { type: string; bad?: boolean; payload?: Record<string, unknown> } }

export interface TimelineStep {
  seq: number
  kind: 'tool' | 'thought'
  text: string
  status?: string
  output?: string
}

export interface RunTimeline {
  runId: string
  rows: TimelineRow[]
  hasMore: boolean
  /** The agent's last reply. */
  result: string
}

export interface RunEvent {
  runId: string
  seq: number
  ts: string
  type: string
  payload?: Record<string, unknown>
}

export interface Approval {
  id: string
  runId: string
  tool: string
  command: string
  risk: string
  status: string
  requestedAt: string
  expiresAt: string
}

export interface AgentQuestion {
  id: string
  sessionId: string
  runId: string
  question: string
  options?: string[]
  status: string
  answer?: string
  createdAt: string
  answeredAt?: string
  expiresAt?: string
}

/** Whether a pull request can be merged, and what merging it sets off. */
export interface MergeStatus {
  state: 'draft' | 'open' | 'merged' | 'closed'
  headSha: string
  base: string
  merge: 'clean' | 'conflict' | 'behind' | 'blocked' | 'unknown'
  checks: 'none' | 'pending' | 'passing' | 'failing' | 'unknown'
  failedChecks: string[]
  review: string
  methods: string[]
  automations: string[]
  /** The latest time an agent was asked; ready is null without a verdict. */
  check: { runId: string; agentId: string; status: RunStatus; ready: boolean | null; report?: string; stale: boolean } | null
}

export interface TaskExecution {
  state: 'needs_you' | 'running' | 'queued' | 'failed' | 'to_review' | 'skipped'
  /** Why it needs a person. */
  reason?: 'approval' | 'question' | 'confirm' | 'interrupted' | 'failed' | 'unpublished' | 'handed_back'
  /** The agent's reason when it skipped the task or handed it back. */
  note?: string
  runId?: string
  sessionId?: string
  agentId?: string
  machineId?: string
  machineName?: string
  since: string
}

export interface Task {
  id: string
  workspaceId: string
  provider: string
  instance: string
  /** Display name of the source project, resolved by the API. */
  instanceName?: string
  workType: string
  workId: string
  url: string
  revision: string
  title: string
  body: string
  labels: string[]
  author: string
  assignee: string
  assigneeMemberId?: string
  origin?: string
  fields?: Record<string, string[]>
  assigneeAgentId: string
  assigneeGroupId?: string
  status: string
  /** For a pull request: draft, open, merged or closed. */
  platformState?: string
  executionState?: string
  /** Where agents are with the task; absent when nothing happens on it. */
  execution?: TaskExecution
  inboxState: string
  inboxReadAt?: string
  iterationId?: string
  parentId?: string
  doneAt?: string
  commentCount: number
  lastComment?: string
  lastCommentBy?: string
  runCount: number
  activeRuns: number
  activeAgentId?: string
  failedRuns: number
  succeededRuns: number
  readyToClose: boolean
  createdAt: string
  updatedAt: string
  syncedAt: string
}

export interface Dispatch {
  id: string
  taskId: string
  workspaceId: string
  runId?: string
  agentId?: string
  agentIds?: string[]
  agents?: { agentId: string; prompt?: string; model?: string; role?: string }[]
  attempt: number
  status: string
  outcome?: string
  result?: string
  filesModified?: string[]
  failureCount: number
  createdAt: string
  updatedAt: string
  endedAt?: string
}

/** What a queued run waits for, or a new one would; no machine means any would do. */
export interface RunWait {
  reason: 'offline' | 'busy' | 'runtime'
  machine?: string
  runtime?: string
}

export interface AgentSession {
  attention?: Attention
  waitingFor?: RunWait
  id: string
  workspaceId: string
  taskId?: string
  agentId: string
  backend?: string
  model?: string
  reasoning?: string
  createdBy?: string
  mode: string
  title: string
  repo?: string
  base?: string
  worktreeId?: string
  status: string
  lastRunStatus?: string
  backendSessionId?: string
  lastRunId?: string
  /** Set on a chat with a group's lead: the group run it is about. */
  groupRunId?: string
  /** Set on a chat opened from a group's card: the group it may hand its work to. */
  groupId?: string
  createdAt: string
  updatedAt: string
  closedAt?: string
}

export interface SessionGitStatus {
  worktreeId?: string
  branch: string
  clean: boolean
  changes: string[]
  lastCommit?: string
  remote?: boolean
  commits?: { hash: string; subject: string; author: string; at: string }[]
}

export interface PRState {
  url: string
  state: string
  draft: boolean
  title?: string
}

export interface GitJob {
  id: string
  sessionId: string
  worktreeId: string
  machineId: string
  path: string
  action: string
  message: string
  status: string
  resultJson?: string
  error?: string
}

export interface SessionComment {
  id: string
  sessionId: string
  file: string
  line: number
  side: string
  body: string
  status: string
  createdAt: string
}

export interface LiveHost {
  id: string
  name?: string
  runtime?: string
  runtimeSession?: string
  connectedAt: string
  clients: number
  managed?: boolean
}

export type DirectTransport = 'native' | 'acp'

export interface Conversation {
  /** Its agent runs in the sandbox. */
  isolated?: boolean
  /** The guest who opened it, when it is not the owner's own. */
  guestName?: string
  transport?: DirectTransport
  id: string
  workspaceId: string
  agentId: string
  machineId: string
  runtimeId: string
  title: string
  provider: string
  backendSessionId?: string
  hostId?: string
  cwd?: string
  status: string
  /** Whether the session is connected now, and what it does: working, waiting on a permission, or idle when absent. */
  online?: boolean
  activity?: 'working' | 'waiting'
  createdAt: string
  updatedAt: string
}

export interface DirectoryEntry {
  name: string
  path: string
}

/** An entry of a conversation's working folder; path is relative to it. */
export interface FileNode {
  name: string
  path: string
  dir: boolean
  size: number
}

export interface FileFolder {
  path: string
  entries: FileNode[]
  truncated?: boolean
}

export interface FileText {
  path: string
  size: number
  binary?: boolean
  truncated?: boolean
  text: string
  /** Set for raster images, which carry their bytes in data (base64). */
  mime?: string
  data?: string
}

export interface DirectoryListing {
  path: string
  parent: string
  roots?: DirectoryEntry[]
  entries: DirectoryEntry[]
}

export interface ConversationMessage {  id: string
  conversationId: string
  role: string
  kind: string
  text: string
  createdAt: string
}

export interface HistoryEntry {
  id: string
  agent: string
  title: string
  cwd: string
  branch?: string
  model?: string
  preview?: string
  path?: string
  messageCount: number
  updatedAt: string
  machineId?: string
  machineName?: string
}

export interface SessionMessage {
  id?: string
  runId: string
  role: string
  kind: string
  text: string
  /** Pairs a tool with its result; missing on older messages. */
  toolCallId?: string
  ts: number
}

export interface TerminalEvent {
  terminalId: string
  seq: number
  data: string
  createdAt: string
}

export interface TerminalSession {
  id: string
  workspaceId: string
  agentSessionId?: string
  machineId?: string
  shell: string
  cwd?: string
  /** What a person called it; without one it is named automatically. */
  name?: string
  cols: number
  rows: number
  status: string
  exitCode?: number
  createdAt: string
  lastSeenAt?: string
  programStatus?: ProgramStatus[]
  /** Its agent session is archived; a program running in it kept it open. */
  sessionArchived?: boolean
  /** The agent CLI last seen running in it; reopening continues it. */
  cli?: { agent: 'codex' | 'claude'; sessionId?: string; cwd?: string; pick?: boolean }
}

/** What a program in a terminal reports about itself (OSC 7501). title and msg are untrusted text. */
export interface ProgramStatus {
  id?: string
  state: 'idle' | 'working' | 'done' | 'blocked' | 'error'
  kind?: 'permission' | 'question' | 'auth'
  progress?: number
  app?: string
  title?: string
  msg?: string
  updatedAt?: string
}
export interface WorktreeCleanup {
  id: string
  worktreeId: string
  machineId: string
  status: string
  error?: string
  createdAt: string
  completedAt?: string
}

export interface Worktree {
  id: string
  workspaceId: string
  taskId: string
  runId: string
  repo: string
  path: string
  branch: string
  baseRef: string
  startRef: string
  status: string
  checkpointComment?: string
  workspaceStatus?: string
  createdAt: string
  updatedAt: string
  archivedAt?: string
}

export interface AgentMessage {
  id: string
  workspaceId: string
  taskId: string
  runId?: string
  dispatchId?: string
  sender: string
  recipient: string
  type: string
  subject: string
  body: string
  status: string
  createdAt: string
  handledAt?: string
}

export interface DecisionGate {
  id: string
  taskId: string
  dispatchId?: string
  question: string
  options: string[]
  resolution?: string
  status: string
  createdAt: string
  resolvedAt?: string
}

export interface DiffAnnotation {
  id: string
  workspaceId: string
  taskId: string
  runId?: string
  filePath: string
  line: number
  side: string
  body: string
  author: string
  status: string
  batchId?: string
  createdAt: string
  sentAt?: string
  resolvedAt?: string
}

export interface Workspace {
  id: string
  name: string
  slug: string
  workdir?: string
  /** Read by every agent working in the workspace; mentions are <@agentId>. */
  instructions?: string
  /** Set while its agents run inside a sandbox: the sites they may reach besides their model. */
  isolation?: { domains: string[] }
  createdAt: string
  /** When the workspace was stopped; absent while open. */
  disabledAt?: string
}

/** What deleting a workspace takes with it. */
export interface WorkspaceContents {
  tasks: number
  runs: number
  agents: number
  groups: number
  automations: number
  projects: number
  skills: number
}

export interface Iteration {
  id: string
  workspaceId: string
  name: string
  startDate: string
  endDate: string
  status: string
  taskCount: number
  doneCount: number
  createdAt: string
}

export interface BurndownPoint {
  date: string
  remaining: number
  total: number
}

export interface IterationStats {
  total: number
  done: number
  open: number
  inProgress: number
}

export interface SavedView {
  id: string
  workspaceId: string
  name: string
  filters: Record<string, string>
  createdAt: string
}

export interface Group {
  id: string
  workspaceId: string
  name: string
  description: string
  /** The group's flow as saved before flows had slots; absent works the default. */
  flow?: GroupFlow
  /** The group's own flow; it replaces flow once saved. */
  ownFlow?: Flow
  createdAt: string
}

export interface GroupMember {
  groupId: string
  agentId: string
  role: string
}

/** A lesson a group keeps across tasks; every member's prompt includes it. */
export interface GroupMemory {
  id: string
  groupId: string
  body: string
  /** The run that wrote it, or "manual". */
  source: string
  createdAt: string
}

export interface GroupAssignment {
  agentId: string
  task: string
  runId?: string
  /** Index of the flow step the part belongs to. */
  step?: number
}

export type GroupStepKind = 'plan' | 'confirm' | 'work' | 'review' | 'summary'
export type GroupTaskKind = 'investigate' | 'bug' | 'feature'

/** One step of a group's flow. Empty agentId means the step's usual owner. */
export interface GroupStep {
  id?: string
  kind: GroupStepKind
  agentId?: string
  prompt?: string
  when?: GroupTaskKind[]
  maxRounds?: number
}

export interface GroupFlow {
  steps: GroupStep[]
}

/** A flow drafted from the charter; a person saves it or not. */
export interface GroupFlowDraft {
  status: 'drafting' | 'ready' | 'failed'
  runId: string
  attempt: number
  spec?: Flow
  notes?: string
  errors: string[]
  error?: string
}

/** A group's flow in use: its own or the default, and what is wrong with it. */
export interface GroupFlowView {
  flow: GroupFlow
  /** The group's own flow in the steps every flow uses. */
  spec: Flow
  custom: boolean
  errors: string[]
}

/** One step of a flow. It names a slot, filled with a member when a run starts. */
export interface FlowStep {
  id: string
  kind: 'agent' | 'person' | 'publish'
  slot?: string
  ask?: string
  access?: 'change' | 'read'
  result?: '' | 'verdict' | 'parts' | 'gather'
  labels?: string[]
  ends?: string[]
  when?: string[]
  back?: string
  rounds?: number
  pullRequest?: boolean
  comment?: boolean
}

/** The steps a group takes a task through. */
export interface Flow {
  steps: FlowStep[]
}

/** One task worked by a group through its flow. */
export interface GroupRun {
  id: string
  groupId: string
  repo?: string
  /** The group's own flow, copied when the run started; step indexes it. */
  spec?: Flow
  slots?: Record<string, string>
  taskId: string
  status: 'running' | 'succeeded' | 'failed' | 'cancelled'
  phase: GroupStepKind
  round: number
  kind?: GroupTaskKind
  /** The flow this run follows, fixed when it started; step indexes it. */
  flow?: GroupFlow
  step?: number
  /** The lead's plan, before work starts. */
  planned?: GroupAssignment[]
  sequential: boolean
  assignments: GroupAssignment[]
  planRunId?: string
  reviewRunId?: string
  summaryRunId?: string
  feedback?: string
  approvalNote?: string
  gateId?: string
  error?: string
  /** Set once the finished work is committed, pushed and a draft opened. */
  publishJobId?: string
  pullRequest?: string
  publishError?: string
  createdAt: string
}

export interface RuntimeInfo {
  command?: string
  id: string
  name: string
  install: string
  docs: string
  acp: boolean
  /** ACP Registry agent that provides this backend's launcher. */
  registryId?: string
}

/** Where new machines get the agentd installer: a release, never the plane. */
export interface AgentdInstaller {
  sh: string
  ps1: string
  /** Release matching the plane; absent for a development build. */
  version?: string
  /** Release base when it is not GitHub. */
  releaseUrl?: string
}

export type RuntimeState = 'ready' | 'adapter-missing' | 'broken' | 'missing' | 'unsupported'

export interface RuntimeStatus {
  directTransports?: DirectTransport[]
  id: string
  name?: string
  status: RuntimeState
  version?: string
  cli?: string
  launcher?: string
  source?: 'flag' | 'custom' | 'registry' | 'path'
  registryId?: string
  registryVersion?: string
  /** Why a broken launcher cannot start. */
  error?: string
  /** Whether interrupted runs can resume this agent's session; absent when not probed. */
  loadSession?: boolean
  /** Whether its CLI says it is signed in; absent when it cannot tell. */
  signedIn?: boolean
  /** Whether it can run inside a sandbox here; absent from machines too old to know. */
  canIsolate?: boolean
  /** Why it cannot. */
  isolationError?: string
  /** What it offered when last checked; absent when it did not say. */
  models?: { id: string; name?: string }[]
  defaultModel?: string
}

export interface MachineJob {
  id: string
  machineId: string
  kind: 'runtime-check' | 'acp-install' | 'acp-uninstall'
  status: 'pending' | 'running' | 'done' | 'failed'
  error?: string
  requestedAt: string
  completedAt?: string
}

export interface Machine {
  id: string
  name: string
  labels: string[]
  agents: string[]
  runtimes?: Record<string, string>
  runtimeDetails?: RuntimeStatus[]
  concurrency: number
  status: string
  version?: string
  lastSeen: string
  metrics?: MachineMetrics
}

export interface MachineMetrics {
  cpuPercent: number
  memoryUsedBytes: number
  memoryTotalBytes: number
  diskUsedBytes: number
  diskTotalBytes: number
  collectedAt: string
}

export interface Skill {
  id: string
  workspaceId: string
  name: string
  description: string
  version?: string
  source: string
  sourceUrl?: string
  tags?: string[]
  enabled: boolean
  checksum?: string
  /** Files beside SKILL.md. */
  files?: { path: string; size: number }[]
  body: string
  createdAt: string
  updatedAt: string
}

export interface MarketSkill {
  id: string
  name: string
  description: string
  version: string
  author: string
  tags: string[]
  body: string
  installed: boolean
  source?: string
  sourceUrl?: string
  /** Paths of the files installed with SKILL.md. */
  files?: string[]
}

/** A GitHub repository the skill market lists. */
export interface SkillSource {
  repo: string
  skills: number
  error?: string
}

export interface TaskComment {
  id: string
  taskId: string
  author: string
  body: string
  createdAt: string
}

export interface TaskPullRequest {
  id: string
  taskId: string
  workspaceId: string
  provider: string
  repo: string
  number: number
  url: string
  title: string
  state: string
  branch?: string
  author?: string
  createdAt: string
  updatedAt: string
}

export interface ImportBatch {
  id: string
  workspaceId: string
  provider: string
  connectionId: string
  query: string
  status: string
  imported: number
  nextStartAt: number
  failed: number
  error?: string
  createdAt: string
  finishedAt?: string
}
export interface FieldMetadata {
  id: string
  name: string
  type?: string
  required: boolean
  allowed?: string[]
}
export interface TaskAttachment {
  id: string
  taskId: string
  provider: string
  externalId: string
  name: string
  url: string
  mime?: string
  size?: number
  author?: string
  createdAt: string
}
export interface TaskCommit {
  id: string
  taskId: string
  workspaceId: string
  provider: string
  repo: string
  sha: string
  url: string
  message: string
  author?: string
  createdAt: string
}

export interface ExternalComment {
  id: string
  taskId: string
  provider: string
  externalId: string
  author: string
  body: string
  threadId?: string
  parentExternalId?: string
  authorExternalId?: string
  authorMemberId?: string
  direction?: 'inbound' | 'outbound'
  createdAt: string
}

export interface CommentThread {
  id: string
  workspaceId: string
  taskId: string
  provider: string
  externalId: string
  source: string
  resolved: boolean
  createdAt: string
  updatedAt: string
}

export interface TaskNote {
  id: string
  taskId: string
  author: string
  body: string
  createdAt: string
}

export interface TaskActivityItem {
  source: 'task' | 'run' | string
  type: string
  ts: string
  actor?: string
  runId?: string
  agentId?: string
  agentIds?: string[]
  agents?: { agentId: string; prompt?: string; model?: string; role?: string }[]
  seq?: number
  payload?: Record<string, unknown>
}

export interface ProviderConfigField {
  key: string
  label?: string
  labelKey?: string
  type?: 'text' | 'password' | 'url' | 'textarea' | 'select' | 'toggle'
  placeholder?: string
  help?: string
  helpKey?: string
  required?: boolean
  secret?: boolean
  options?: string[]
  /** Has a working default; shown under the advanced section. */
  advanced?: boolean
  /** Can be changed after connecting, in the edit dialog. */
  edit?: boolean
}

export interface ProviderAuthOption {
  kind: string
  labelKey?: string
  default?: boolean
  fields?: ProviderConfigField[]
}

export interface Provider {
  id: string
  name: string
  kind: 'task' | 'chat' | 'doc' | 'email' | 'agent'
  auth: string
  authOptions?: ProviderAuthOption[]
  capabilities: string[]
  configFields?: ProviderConfigField[]
  /** Options a connection keeps and shows when edited, such as where agents write. */
  settings?: ProviderConfigField[]
  /** Present when the provider offers OAuth sign-in. */
  oauth?: { authorizeUrl: string; tokenUrl: string; scopes?: string; selfHosted?: boolean }
  /** Optional adapter interfaces, e.g. "webhook.register", "pullRequests". */
  features: ProviderFeature[]
  /** Per-binding switches the platform supports; each is a binding setting. */
  bindingOptions?: ('backlink' | 'trustedAuthorsOnly')[]
  /** Structured fields the platform can show and edit. */
  fieldSchema?: { key: string; labelKey: string; type?: string; multi?: boolean; labelPrefix?: string }[]
}

export type ProviderFeature =
  | 'webhook.register'
  | 'work.list'
  | 'work.import'
  | 'pullRequests'
  | 'commits'
  | 'states'
  | 'catalog'
  | 'fields.catalog'
  | 'fields.metadata'
  | 'fields.update'
  | 'users.search'

/** Reports whether a provider's adapter implements a feature. */
/** A platform group or resource; `instance` is the binding ID that selects it. */
export interface CatalogItem {
  id: string
  name: string
  slug?: string
  instance?: string
}

export function hasFeature(providers: Provider[] | undefined, id: string | undefined, feature: ProviderFeature): boolean {
  return !!providers?.find((p) => p.id === id)?.features?.includes(feature)
}

export interface Automation {
  id: string
  name: string
  schedule: string
  agentId: string
  repo: string
  base: string
  prompt: string
  enabled: boolean
  precheck?: string
  missedGraceSeconds: number
  sessionId?: string
  reuseSession: boolean
  lastStatus?: string
  lastError?: string
  nextRun?: string
  lastRun?: string
  createdAt: string
}

export interface UsageTotals {
  runs: number
  /** The runs whose agent said what it spent. */
  reportedRuns: number
  /** Without the cached ones. */
  inputTokens: number
  outputTokens: number
  cacheReadTokens: number
  cacheWriteTokens: number
}

export interface UsageSummary extends UsageTotals {
  items: (UsageTotals & { agentId: string; model: string })[]
  tasks: (UsageTotals & { taskId: string; title: string; workspaceId: string })[]
  points: { date: string; tokens: number; runs: number }[]
}
export interface ACPRegistryEntry {
  id: string
  name: string
  version: string
  description?: string
  repository?: string
  website?: string
  license?: string
}
export interface UnifiedAutomation {
  id: string
  kind: 'schedule' | 'event'
  name: string
  enabled: boolean
  agentId: string
  /** A group takes the work through its flow instead of the agent. */
  groupId?: string
  triggerKind: string
  triggerValue?: string
  provider?: string
  instance?: string
  schedule?: string
  prompt?: string
  repo?: string
  precheck?: string
  missedGraceSeconds?: number
  reuseSession?: boolean
  writeback?: Record<string, unknown>
  skip?: SkipCheck
  nextRun?: string
  lastRun?: string
  lastStatus?: string
  lastError?: string
}

/** The basic check a work item must pass before an agent starts on it, on every platform. */
export interface SkipCheck {
  /** An item with one of these labels is left alone. */
  labels?: string[]
  /** An item whose title or description contains one of these is left alone. */
  words?: string[]
}

export interface SessionShare {
  token: string
  sessionId: string
  createdBy?: string
  createdAt: string
  expiresAt?: string
}

export interface AuditLog {
  id: string
  workspaceId: string
  actor: string
  action: string
  resource: string
  detail?: string
  createdAt: string
}

export interface Agent {
  id: string
  workspaceId: string
  workspaceIds?: string[]
  machineId?: string
  name: string
  instructions: string
  backend: string
  /** Set only on the assistant; the API never changes it. */
  role?: string
  model: string
  sessionMode?: 'off' | 'task' | 'agent'
  tools?: Record<string, unknown>
}

export interface Notification {
  id: string
  workspaceId: string
  type: string
  title: string
  body?: string
  link?: string
  readAt?: string
  createdAt: string
}
export interface AssignmentRule {
  id: string
  workspaceId: string
  name: string
  provider: string
  instance: string
  label: string
  author: string
  assignee: string
  agentId: string
  groupId: string
  repo: string
  autoDispatch: boolean
  enabled: boolean
  priority: number
  skip?: SkipCheck
  createdAt: string
}

/** Reads every page of a paged list, for pickers that must offer every row. */
export async function allPages<T>(fetchPage: (cursor?: string) => Promise<List<T>>): Promise<T[]> {
  const items: T[] = []
  let cursor: string | undefined
  do {
    const page = await fetchPage(cursor)
    items.push(...page.items)
    cursor = page.nextCursor
  } while (cursor)
  return items
}

export interface List<T> {
  items: T[]
  /** Cursor of the next page of a paged list; absent on the last page. */
  nextCursor?: string
}

/** A platform account link. Global: workspaces get its resources through bindings. */
export interface Connection {
  id: string
  provider: string
  name: string
  status: 'pending' | 'connected' | 'needs_reauth' | 'revoked'
  authMethod: 'oauth' | 'oauth2' | 'access_token' | 'github_app'
  syncDirection: 'read' | 'read_write'
  instance: string
  baseUrl: string
  accountLogin: string
  executionMode: string
  runnerMachineId: string
  enabled: boolean
  createdAt: string
  updatedAt: string
  /** Bindings in the workspace the list was requested for. */
  bindings?: ConnectionBinding[]
  /** Bindings in every workspace the viewer can see. */
  allBindings?: ConnectionBinding[]
  /** A chat connection's long connection: "connected" or the last error. */
  listener?: string
  /** The connection's own options, as the platform's settings declare them. */
  settings?: Record<string, string>
}

export interface ConnectionBinding {
  id: string
  workspaceId: string
  externalId: string
  name: string
  kind: string
  direction?: string
  enabled: boolean
  settings?: Record<string, string>
}

export interface ConnectionAccount {
  id: string
  connectionId: string
  provider: string
  kind: 'org' | 'user' | 'bot'
  login: string
  email?: string
  externalId?: string
  credentialSubject: string
  isDefault: boolean
  createdAt: string
  updatedAt: string
}

export interface ExternalIdentity {
  id: string
  workspaceId: string
  provider: string
  externalId: string
  login: string
  email?: string
  memberId: string
  createdAt: string
  updatedAt: string
}

export interface ProviderUser {
  id: string
  login: string
  name?: string
  email?: string
}

export interface MemberIdentity {
  id: string
  /** Where it was linked; the account serves every workspace. */
  workspaceId: string
  memberId: string
  provider: string
  /** The platform server; absent for the cloud service. */
  baseUrl?: string
  externalId: string
  login: string
  email?: string
  credentialSubject: string
  createdAt: string
  updatedAt: string
}

export interface ResourceBinding {
  id: string
  workspaceId: string
  connectionId: string
  provider: string
  externalId: string
  name: string
  kind: string
  direction: 'read' | 'read_write'
  settings?: Record<string, string>
  enabled: boolean
  lastSyncedAt?: string
  lastError?: string
  createdAt: string
  updatedAt: string
}

/** A viewer reads; a collaborator also has agents work on tasks. */
export type GuestRole = 'viewer' | 'collaborator'

/** Someone invited to one workspace; joined once joinedAt is set. */
export interface Guest {
  id: string
  name: string
  role: GuestRole
  /** Their agents work without a sandbox. */
  unisolated?: boolean
  inviteExpiresAt: string
  expiresAt: string
  deviceName?: string
  joinedAt?: string
  lastUsedAt?: string
  revokedAt?: string
}

export interface MobileHost {
  url: string
  host: string
  kind: string
  name: string
  port: string
  /** The plane's own tailnet node; machines reach it with agentd's node. */
  builtin?: boolean
}

export interface TailscaleStatus {
  state: 'off' | 'starting' | 'needs_login' | 'running' | 'error'
  hostname?: string
  dnsName?: string
  addresses?: string[]
  urls?: string[]
  loginUrl?: string
  /** Who the node is signed in as, such as alice@github. */
  account?: string
  controlUrl?: string
  https: boolean
  error?: string
  /** The plane's public address once Funnel is open. */
  funnelUrl?: string
  /** Why Funnel is not open, such as missing permission on the tailnet. */
  funnelError?: string
  /** Tailscale's page to allow it; Funnel opens by itself afterwards. */
  funnelSetupUrl?: string
}

export interface MobileDevice {
  id: string
  name: string
  platform: string
  createdAt: number
  lastUsedAt: number
  revokedAt: number
}

export type ChangesSource = 'conversations' | 'terminal-sessions'

/** What a preview is opened from; its machine and folder are the session's. */
export type PreviewSource = ChangesSource | 'sessions'

/** A TCP port a program on a machine listens on. */
export interface LocalPort {
  port: number
  process?: string
  /** The program was started in the session's folder. */
  here?: boolean
}

export interface FolderChanges {
  cwd: string
  repository: boolean
  branch?: string
  head?: string
  files: { path: string; status: string }[]
  truncated?: boolean
  patch?: { path: string; staged: string; unstaged: string; truncated: boolean }
}

export const api = {
  directChanges: (source: ChangesSource, id: string, file: string, signal: AbortSignal) => {
    const query = file ? `?file=${encodeURIComponent(file)}` : ''
    return request<FolderChanges>(`/api/v1/${source}/${encodeURIComponent(id)}/changes${query}`, { signal })
  },
  localPorts: (source: PreviewSource, id: string) => request<{ items: LocalPort[] }>(`/api/v1/${source}/${encodeURIComponent(id)}/ports`),
  openPreview: (source: PreviewSource, id: string, port: number, path: string) =>
    request<{ id: string; port: number; listenPort: number; path: string }>(`/api/v1/${source}/${encodeURIComponent(id)}/previews`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ port, path: path.split('#')[0] }),
    }),
  folderFiles: (source: ChangesSource, id: string, path: string) =>
    request<FileFolder>(`/api/v1/${source}/${encodeURIComponent(id)}/files?path=${encodeURIComponent(path)}`),
  folderFile: (source: ChangesSource, id: string, path: string) =>
    request<FileText>(`/api/v1/${source}/${encodeURIComponent(id)}/files/content?path=${encodeURIComponent(path)}`),
  runDiff: (runId: string) => request<{ runId: string; diff: string; truncated: boolean; detailsClearedAt?: string }>(`/api/v1/runs/${runId}/diff`),
  /** A run's timeline, as the web and the phones draw it. */
  runTimeline: (id: string, limit?: number) =>
    request<RunTimeline>(`/api/v1/runs/${id}/timeline${limit ? `?limit=${limit}` : ''}`),
  runTranscript: (id: string, before?: number) =>
    request<{ items: { kind: string; text: string; tsMs: number; seq: number }[]; runId: string }>(`/api/v1/runs/${id}/transcript?limit=500${before ? `&before=${before}` : ''}`),

  /** status "attention" lists runs waiting on a person. */
  runs: (workspace: string, status?: string, cursor?: string) => {
    const query = new URLSearchParams({ workspace })
    // Runs waiting on you include the assistant's; the history leaves them to its chats.
    if (status === 'attention') query.set('attention', '1')
    else {
      query.set('excludeRole', 'assistant')
      if (status) query.set('status', status)
    }
    if (cursor) query.set('cursor', cursor)
    return request<List<Run>>(`/api/v1/runs?${query.toString()}`)
  },
  run: (id: string) => request<Run>(`/api/v1/runs/${id}`),
  /** The last few transcript blocks of a run, for a one-line glance at what it is doing. */
  runTail: (id: string) =>
    request<{ items: { kind: string; text: string; tsMs: number; seq: number }[] }>(`/api/v1/runs/${id}/transcript?limit=40`),
  createTask: (body: { title: string; body?: string; workspaceId?: string; labels?: string[]; agentId?: string; memberId?: string }) =>
    request<Task>('/api/v1/tasks', { method: 'POST', body: JSON.stringify(body) }),
  tasks: (params?: {
    workspace?: string
    status?: string
    execution?: string
    provider?: string
    /** One project of the provider, such as a repository or Plane project. */
    instance?: string
    type?: string
    label?: string
    agent?: string
    inbox?: string
    assignee?: string
    member?: string
    iteration?: string
    unassigned?: boolean
    assigneeAgent?: string
    assigneeGroup?: string
    cursor?: string
  }) => {
    const query = new URLSearchParams()
    if (params?.cursor) query.set('cursor', params.cursor)
    if (params?.workspace) query.set('workspace', params.workspace)
    if (params?.inbox) query.set('inbox', params.inbox)
    if (params?.assignee) query.set('assignee', params.assignee)
    if (params?.member) query.set('member', params.member)
    if (params?.iteration) query.set('iteration', params.iteration)
    if (params?.status) query.set('status', params.status)
    if (params?.execution) query.set('execution', params.execution)
    if (params?.provider) query.set('provider', params.provider)
    if (params?.instance) query.set('instance', params.instance)
    if (params?.type) query.set('type', params.type)
    if (params?.label) query.set('label', params.label)
    if (params?.agent) query.set('agent', params.agent)
    if (params?.unassigned) query.set('unassigned', '1')
    if (params?.assigneeAgent) query.set('assigneeAgent', params.assigneeAgent)
    if (params?.assigneeGroup) query.set('assigneeGroup', params.assigneeGroup)
    const suffix = query.toString() ? `?${query.toString()}` : ''
    return request<List<Task>>(`/api/v1/tasks${suffix}`)
  },
  /** The projects tasks come from, by the project each task is in. */
  taskSources: (workspace: string) =>
    request<List<{ provider: string; instance: string; name: string; count: number }>>(
      `/api/v1/tasks/sources?workspace=${encodeURIComponent(workspace)}`,
    ),
  /** Open items waiting on a person, oldest first. */
  attention: (workspace = 'all', mine = false) =>
    request<List<AttentionItem> & { work?: WorkState[] }>(`/api/v1/attention?direct=1&workspace=${encodeURIComponent(workspace)}${mine ? '&mine=1' : ''}`),
  /** Counts of the acting user's tasks (My tasks) in each state. */
  inboxCounts: (workspace: string, member?: string) => {
    const query = new URLSearchParams({ workspace })
    if (member) query.set('member', member)
    return request<{ counts: Record<'inbox' | 'later' | 'cleared', number>; unread: number }>(
      `/api/v1/tasks/inbox/counts?${query.toString()}`,
    )
  },
  task: (id: string) => request<{ task: Task; runs: Run[] }>(`/api/v1/tasks/${id}`),
  deleteTask: (id: string) => request<void>(`/api/v1/tasks/${id}`, { method: 'DELETE' }),
  notifications: (workspaceId: string, options?: { unread?: boolean; cursor?: string; limit?: number }) => {
    const query = new URLSearchParams({ workspaceId })
    if (options?.unread) query.set('unread', '1')
    if (options?.cursor) query.set('cursor', options.cursor)
    if (options?.limit) query.set('limit', String(options.limit))
    return request<{ notifications: Notification[]; nextCursor?: string }>(`/api/v1/notifications?${query.toString()}`)
  },
  markNotificationRead: (id: string) =>
    request<{ status: string }>(`/api/v1/notifications/${id}/read`, { method: 'POST' }),
  markAllNotificationsRead: (workspaceId: string) =>
    request<{ status: string }>(
      `/api/v1/notifications/read-all?workspaceId=${encodeURIComponent(workspaceId)}`,
      { method: 'POST' },
    ),
  listPlatformComments: (id: string) =>
    request<{ items: ExternalComment[] }>(`/api/v1/tasks/${id}/platform-comments`),
  commentThreads: (id: string) =>
    request<{ items: CommentThread[]; comments: Record<string, ExternalComment[]> }>(`/api/v1/tasks/${id}/comment-threads`),
  resolveCommentThread: (taskId: string, threadId: string, resolved: boolean) =>
    request<{ resolved: boolean }>(`/api/v1/tasks/${taskId}/comment-threads/${threadId}`, {
      method: 'PATCH',
      headers: JSON_HEADERS,
      body: JSON.stringify({ resolved }),
    }),
  addPlatformComment: (id: string, body: string, threadId?: string) =>
    request<{ comment: ExternalComment; url: string }>(`/api/v1/tasks/${id}/platform-comments`, {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify({ body, threadId }),
    }),
  updateTaskFields: (id: string, body: { fields?: Record<string, string[]>; priority?: string; components?: string[]; fixVersions?: string[]; customFields?: Record<string, string> }) =>
    request<{ status: string }>(`/api/v1/tasks/${id}/fields`, {
      method: 'PATCH',
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
    }),  assignLocalMember: (id: string, memberId: string, login?: string, autoDispatch?: boolean) =>
    request<Task>(`/api/v1/tasks/${id}/member-assignee`, { method: 'PATCH', body: JSON.stringify({ memberId, login, autoDispatch }) }),
  assignTaskMember: (id: string, memberId: string) =>
    request<{ assignee: string }>(`/api/v1/tasks/${id}/assignee`, {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify({ memberId }),
    }),
  taskPullRequests: (id: string) =>
    request<{ items: TaskPullRequest[] }>(`/api/v1/tasks/${id}/pull-requests`),
  mergeStatus: (id: string) => request<MergeStatus>(`/api/v1/tasks/${id}/merge`),
  mergePullRequest: (id: string, body: { headSha: string; method: string }) =>
    request<void>(`/api/v1/tasks/${id}/merge`, { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(body) }),
  markPullRequestReady: (id: string) => request<void>(`/api/v1/tasks/${id}/merge/ready`, { method: 'POST' }),
  /** Has the assigned agent look at whether the pull request is ready. */
  checkPullRequest: (id: string) =>
    request<Run>(`/api/v1/tasks/${id}/merge/check`, { method: 'POST', headers: JSON_HEADERS, body: '{}' }),
  syncTaskPullRequests: (id: string) =>
    request<{ items: TaskPullRequest[]; linked: number }>(`/api/v1/tasks/${id}/pull-requests/sync`, { method: 'POST' }),
  taskAttachments: (id: string) =>
    request<{ items: TaskAttachment[] }>(`/api/v1/tasks/${id}/attachments`),
  taskFieldOptions: (id: string) =>
    request<{ options: Record<string, string[]> }>(`/api/v1/tasks/${id}/field-options`),  taskFieldMetadata: (id: string) =>
    request<{ fields: Record<string, FieldMetadata> }>(`/api/v1/tasks/${id}/field-metadata`),  taskCommits: (id: string) =>
    request<{ items: TaskCommit[] }>(`/api/v1/tasks/${id}/commits`),
  syncTaskCommits: (id: string) =>
    request<{ items: TaskCommit[]; linked: number }>(`/api/v1/tasks/${id}/commits/sync`, { method: 'POST' }),
  deleteTaskPullRequest: (id: string) =>
    request<void>(`/api/v1/pull-requests/${id}`, { method: 'DELETE' }),
  taskActivity: (id: string, limit = 100, offset?: number, view?: 'milestones') => {
    const query = new URLSearchParams({ limit: String(limit) })
    if (view) query.set('view', view)
    if (offset !== undefined) query.set('offset', String(offset))
    return request<{
      items: TaskActivityItem[]
      total: number
      offset: number
      hasMore: boolean
      task: Task
    }>(`/api/v1/tasks/${id}/activity?${query.toString()}`)
  },
  patchTask: (id: string, status: string) =>
    request<Task>(`/api/v1/tasks/${id}`, {
      method: 'PATCH',
      headers: JSON_HEADERS,
      body: JSON.stringify({ status }),
    }),
  setTaskInbox: (id: string, state: 'inbox' | 'later' | 'cleared') =>
    request<Task>(`/api/v1/tasks/${id}/inbox`, {
      method: 'PATCH',
      headers: JSON_HEADERS,
      body: JSON.stringify({ state }),
    }),
  markTaskRead: (id: string) => request<void>(`/api/v1/tasks/${id}/read`, { method: 'POST' }),
  batchTaskInbox: (body: {
    ids?: string[]
    closed?: boolean
    workspace?: string
    member?: string
    from?: 'inbox' | 'later' | 'cleared'
    state?: 'inbox' | 'later' | 'cleared'
    read?: boolean
  }) =>
    request<{ updated: number }>('/api/v1/tasks/inbox', {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
    }),
  /** Who is signed in, and their role (owner, admin, member, viewer) in the workspace. */
  me: (workspace?: string) =>
    request<{ name: string; role: string }>(`/api/v1/me${workspace ? `?workspace=${encodeURIComponent(workspace)}` : ''}`),
  search: (q: string, workspace: string) =>
    request<{ tasks: Task[]; groups: Group[]; agents: Agent[]; conversations: Conversation[]; automations: { id: string; workspaceId: string; name: string }[]; rules: AssignmentRule[] }>(
      `/api/v1/search?q=${encodeURIComponent(q)}&workspace=${encodeURIComponent(workspace)}`,
    ),
  sessions: (workspaceId: string, taskId?: string, status?: string, agentId?: string, page?: { cursor?: string; active?: boolean; attention?: boolean; role?: string; excludeRole?: string }) => {
    const query = new URLSearchParams({ workspaceId })
    if (taskId) query.set('taskId', taskId)
    if (status) query.set('status', status)
    if (agentId) query.set('agentId', agentId)
    if (page?.active) query.set('active', '1')
    if (page?.attention) query.set('attention', '1')
    if (page?.role) query.set('role', page.role)
    if (page?.excludeRole) query.set('excludeRole', page.excludeRole)
    if (page?.cursor) query.set('cursor', page.cursor)
    return request<{ sessions: AgentSession[]; nextCursor?: string }>(`/api/v1/sessions?${query.toString()}`)
  },
  createSession: (body: { workspaceId: string; taskId?: string; agentId?: string; backend?: string; model?: string; mode?: string; title?: string; repo?: string; base?: string; worktreeId?: string; reasoning?: string }) =>
    request<AgentSession>('/api/v1/sessions', { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(body) }),
  session: (id: string) => request<{ session: AgentSession; runCount: number }>(`/api/v1/sessions/${id}`),
  createSessionShare: (id: string, ttlHours = 168) =>
    request<SessionShare>(`/api/v1/sessions/${id}/share`, { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify({ ttlHours }) }),
  revokeSessionShare: (id: string, token: string) =>
    request<{ status: string }>(`/api/v1/sessions/${id}/share/${token}`, { method: 'DELETE' }),
  sharedSession: (token: string) =>
    request<{ session: { title: string; repo?: string; backend?: string; model?: string; createdAt: string }; messages: SessionMessage[] }>(`/api/v1/shared/sessions/${token}`),
  auditLogs: (workspaceId: string, cursor?: string) =>
    request<{ auditLogs: AuditLog[]; nextCursor?: string }>(
      `/api/v1/audit-logs?workspaceId=${encodeURIComponent(workspaceId)}${cursor ? `&cursor=${encodeURIComponent(cursor)}` : ''}`,
    ),
  sessionHistory: (query?: string) =>
    request<{ items: HistoryEntry[]; host: string }>(`/api/v1/session-history?all=1${query ? `&query=${encodeURIComponent(query)}` : ''}`),
  scanHistory: () =>
    request<{ queued: number }>('/api/v1/session-history/scan', { method: 'POST' }),
  resumeHistory: (body: { workspaceId: string; sessionId: string; title?: string; repo?: string; model?: string; agentId?: string; machineId?: string }) =>
    request<AgentSession>('/api/v1/session-history/resume', {
      method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(body),
    }),
  closeSession: (id: string) => request<AgentSession>(`/api/v1/sessions/${id}/close`, { method: 'POST' }),
  renameSession: (id: string, title: string) =>
    request<AgentSession>(`/api/v1/sessions/${id}`, { method: 'PATCH', headers: JSON_HEADERS, body: JSON.stringify({ title }) }),
  /** Changes the model from the next message on. */
  setSessionModel: (id: string, model: string) =>
    request<AgentSession>(`/api/v1/sessions/${id}`, { method: 'PATCH', headers: JSON_HEADERS, body: JSON.stringify({ model }) }),
  archiveSession: (id: string) =>
    request<AgentSession>(`/api/v1/sessions/${id}/archive`, { method: 'POST' }),
  stopSession: (id: string) => request<{ stopped: number }>(`/api/v1/sessions/${id}/stop`, { method: 'POST' }),
  sessionRuns: (id: string) => request<{ items: Run[] }>(`/api/v1/sessions/${id}/runs`),
  createSessionRun: (id: string, body: { prompt: string; repo?: string; base?: string; skipUserMessage?: boolean }) =>
    request<Run>(`/api/v1/sessions/${id}/runs`, { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(body) }),
  regenerateSession: (id: string, runId?: string) =>
    request<Run>(`/api/v1/sessions/${id}/regenerate`, {
      method: 'POST', headers: JSON_HEADERS, body: JSON.stringify({ runId: runId ?? '' }),
    }),
  editSessionMessage: (id: string, messageId: string, text: string) =>
    request<{ status: string }>(`/api/v1/sessions/${id}/messages/${messageId}`, { method: 'PATCH', headers: JSON_HEADERS, body: JSON.stringify({ text }) }),
  /** The newest transcript page, or the one before a `before` cursor. */
  sessionMessages: (id: string, before?: string) =>
    request<{ messages: SessionMessage[]; before?: string; cursor?: string }>(
      `/api/v1/sessions/${id}/messages${before ? `?before=${encodeURIComponent(before)}` : ''}`,
    ),
  sessionDiff: (id: string) =>
    request<{ runId?: string; diff: string; truncated: boolean }>(`/api/v1/sessions/${id}/diff`),
  sessionComments: (id: string) =>
    request<{ items: SessionComment[] }>(`/api/v1/sessions/${id}/comments`),
  createSessionComment: (id: string, body: { file: string; line: number; side?: string; body: string }) =>
    request<SessionComment>(`/api/v1/sessions/${id}/comments`, {
      method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(body),
    }),
  sendSessionComments: (id: string) =>
    request<Run>(`/api/v1/sessions/${id}/comments/send`, { method: 'POST' }),
  updateSessionComment: (id: string, body: string) =>
    request<SessionComment>(`/api/v1/session-comments/${id}`, { method: 'PATCH', headers: JSON_HEADERS, body: JSON.stringify({ body }) }),
  deleteSessionComment: (id: string) =>
    request<{ status: string }>(`/api/v1/session-comments/${id}`, { method: 'DELETE' }),
  resolveSessionComment: (id: string) =>
    request<SessionComment>(`/api/v1/session-comments/${id}/resolve`, { method: 'POST' }),
  sessionQuestions: (id: string, status = 'pending') =>
    request<{ items: AgentQuestion[] }>(`/api/v1/sessions/${id}/questions?status=${encodeURIComponent(status)}`),
  answerQuestion: (id: string, answer: string) =>
    request<AgentQuestion>(`/api/v1/questions/${id}/answer`, {
      method: 'POST', headers: JSON_HEADERS, body: JSON.stringify({ answer }),
    }),
  sessionGit: (id: string) => request<SessionGitStatus>(`/api/v1/sessions/${id}/git`),
  shipSession: (id: string, message: string) =>
    request<SessionGitStatus | { status: 'queued'; jobId: string; machineId: string }>(`/api/v1/sessions/${id}/git/ship`, {
      method: 'POST', headers: JSON_HEADERS, body: JSON.stringify({ message }),
    }),
  createSessionPR: (id: string) =>
    request<{ url: string } | { status: 'queued'; jobId: string; machineId: string }>(`/api/v1/sessions/${id}/git/pr`, { method: 'POST' }),
  sessionPRStatus: (id: string) =>
    request<PRState>(`/api/v1/sessions/${id}/git/pr`),
  refreshSessionPR: (id: string) =>
    request<PRState | { status: 'queued'; jobId: string; machineId: string }>(`/api/v1/sessions/${id}/git/pr/refresh`, { method: 'POST' }),
  sessionGitJob: (id: string, jobId: string) =>
    request<GitJob>(`/api/v1/sessions/${id}/git/jobs/${jobId}`),
  /** Every workspace's: a machine's terminals are not one workspace's. */
  listTerminalSessions: () => request<{ items: TerminalSession[] }>('/api/v1/terminal-sessions'),
  createTerminalSession: (body: { workspaceId: string; agentSessionId?: string; machineId?: string; shell?: string; cwd?: string; name?: string; cols?: number; rows?: number }) =>
    request<TerminalSession>('/api/v1/terminal-sessions', { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(body) }),
  terminalSession: (id: string) => request<TerminalSession>(`/api/v1/terminal-sessions/${id}`),
  renameTerminal: (id: string, name: string) =>
    request<TerminalSession>(`/api/v1/terminal-sessions/${id}`, { method: 'PATCH', headers: JSON_HEADERS, body: JSON.stringify({ name }) }),
  terminalInput: (id: string, data: string) =>
    request<void>(`/api/v1/terminal-sessions/${id}/input`, { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify({ data }) }),
  terminalOutput: (id: string, after: number) =>
    request<{ terminal: TerminalSession; events: TerminalEvent[] }>(`/api/v1/terminal-sessions/${id}/output?after=${after}`),
  closeTerminalSession: (id: string) =>
    request<{ status: string }>(`/api/v1/terminal-sessions/${id}/close`, { method: 'POST' }),
  /** Starts an ended terminal again, below what it printed. */
  reopenTerminal: (id: string, size: { cols: number; rows: number }) =>
    request<TerminalSession>(`/api/v1/terminal-sessions/${id}/reopen`, { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(size) }),
  seenTerminalStatus: (id: string) =>
    request<{ status: string }>(`/api/v1/terminal-sessions/${id}/status/seen`, { method: 'POST' }),
  resizeTerminal: (id: string, cols: number, rows: number) =>
    request<{ cols: number; rows: number }>(`/api/v1/terminal-sessions/${id}/resize`, { method: 'POST', body: JSON.stringify({ cols, rows }) }),
  worktrees: (params: { workspaceId?: string; taskId?: string; repo?: string; status?: string }) => {
    const q = new URLSearchParams()
    if (params.workspaceId) q.set('workspaceId', params.workspaceId)
    if (params.taskId) q.set('taskId', params.taskId)
    if (params.repo) q.set('repo', params.repo)
    if (params.status) q.set('status', params.status)
    return request<{ worktrees: Worktree[] }>(`/api/v1/worktrees?${q.toString()}`)
  },
  repositories: (workspaceId: string) =>
    request<{ items: { repo: string; baseRef?: string; branch?: string; path?: string; worktreeCount: number }[] }>(`/api/v1/repositories?workspaceId=${encodeURIComponent(workspaceId)}`),
  worktree: (id: string) => request<Worktree>(`/api/v1/worktrees/${id}`),
  sessionWorktree: (id: string) =>
    request<{ worktree: Worktree; cleanup?: WorktreeCleanup }>(`/api/v1/sessions/${id}/worktree`),
  archiveSessionWorktree: (id: string) =>
    request<Worktree>(`/api/v1/sessions/${id}/worktree/archive`, { method: 'POST' }),
  cleanupSessionWorktree: (id: string) =>
    request<WorktreeCleanup>(`/api/v1/sessions/${id}/worktree/cleanup`, { method: 'POST' }),
  runWorktree: (runId: string) => request<Worktree>(`/api/v1/runs/${runId}/worktree`),
  setWorktreeCheckpoint: (id: string, body: { comment: string; workspaceStatus?: string }) =>
    request<Worktree>(`/api/v1/worktrees/${id}/checkpoint`, {
      method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(body),
    }),
  checkpointRunWorktree: (runId: string, body: { comment: string; workspaceStatus?: string }) =>
    request<Worktree>(`/api/v1/runs/${runId}/worktree/checkpoint`, {
      method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(body),
    }),
  cleanupWorktree: (id: string) => request<{ id: string; status: string }>(`/api/v1/worktrees/${id}/cleanup`, { method: 'POST' }),
  archiveWorktree: (id: string) => request<Worktree>(`/api/v1/worktrees/${id}/archive`, { method: 'POST' }),  listDispatches: (taskId: string) => request<{ dispatches: Dispatch[] }>(`/api/v1/tasks/${taskId}/dispatches`),
  completeDispatch: (id: string, body: { taskId: string; outcome: 'succeeded' | 'failed'; result?: string; filesModified?: string[] }) =>
    request<{ task: Task; promoted?: string[]; duplicate?: boolean }>(`/api/v1/dispatches/${id}/complete`, {
      method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(body),
    }),
  listGates: (taskId: string) => request<{ gates: DecisionGate[] }>(`/api/v1/tasks/${taskId}/gates`),
  createGate: (taskId: string, body: { question: string; options?: string[]; dispatchId?: string }) =>
    request<DecisionGate>(`/api/v1/tasks/${taskId}/gates`, {
      method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(body),
    }),
  resolveGate: (id: string, resolution: string) =>
    request<DecisionGate>(`/api/v1/gates/${id}/resolve`, {
      method: 'POST', headers: JSON_HEADERS, body: JSON.stringify({ resolution }),
    }),
  taskMessages: (taskId: string, runId?: string) =>
    request<{ messages: AgentMessage[] }>(`/api/v1/tasks/${taskId}/messages${runId ? `?runId=${encodeURIComponent(runId)}` : ''}`),
  sendTaskMessage: (taskId: string, body: { to: string; type?: string; subject?: string; body?: string; fromRunId?: string; dispatchId?: string }) =>
    request<{ messages: AgentMessage[] }>(`/api/v1/tasks/${taskId}/messages`, {
      method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(body),
    }),
  checkTaskMessage: (taskId: string, runId: string) =>
    request<{ messages: AgentMessage[] }>(`/api/v1/tasks/${taskId}/messages/check?runId=${encodeURIComponent(runId)}`, { method: 'POST' }),
  ackTaskMessage: (id: string) => request<void>(`/api/v1/messages/${id}/ack`, { method: 'POST' }),
  listAnnotations: (taskId: string, runId?: string) =>
    request<{ annotations: DiffAnnotation[] }>(`/api/v1/tasks/${taskId}/annotations${runId ? `?runId=${encodeURIComponent(runId)}` : ''}`),
  createAnnotation: (taskId: string, body: { runId?: string; filePath: string; line: number; side?: string; body: string }) =>
    request<DiffAnnotation>(`/api/v1/tasks/${taskId}/annotations`, {
      method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(body),
    }),
  sendAnnotations: (taskId: string, body: { runId?: string }) =>
    request<{ batchId: string; count: number; runId: string; prompt: string; message: AgentMessage }>(`/api/v1/tasks/${taskId}/annotations/send`, {
      method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(body),
    }),
  resolveAnnotation: (id: string) => request<DiffAnnotation>(`/api/v1/annotations/${id}/resolve`, { method: 'POST' }),  startTaskRun: (id: string, body: { agentId: string; repo: string; role?: string; prompt?: string }) =>
    request<Run>(`/api/v1/tasks/${id}/runs`, {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
    }),
  workspaces: () => request<List<Workspace>>('/api/v1/workspaces'),
  stoppedWorkspaces: () => request<List<Workspace>>('/api/v1/workspaces?disabled=1'),
  stopWorkspace: (id: string) => request<Workspace>(`/api/v1/workspaces/${id}/disable`, { method: 'POST' }),
  restoreWorkspace: (id: string) => request<Workspace>(`/api/v1/workspaces/${id}/enable`, { method: 'POST' }),
  workspaceContents: (id: string) => request<WorkspaceContents>(`/api/v1/workspaces/${id}/contents`),
  deleteWorkspace: (id: string, name: string) =>
    request<void>(`/api/v1/workspaces/${id}?confirm=${encodeURIComponent(name)}`, { method: 'DELETE' }),
  updateWorkspace: (id: string, body: { name?: string; workdir?: string; instructions?: string; isolation?: { enabled: boolean; domains: string[] } }) =>
    request<Workspace>(`/api/v1/workspaces/${id}`, {
      method: 'PATCH',
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
    }),
  guests: (workspace: string) => request<List<Guest>>(`/api/v1/workspaces/${workspace}/guests`),
  inviteGuest: (workspace: string, body: { name: string; role: GuestRole; expiresInDays: number; isolate?: boolean }) =>
    request<{ guest: Guest; invite: string; hosts?: MobileHost[] | null }>(`/api/v1/workspaces/${workspace}/guests`, {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
    }),
  revokeGuest: (workspace: string, guest: string) =>
    request<void>(`/api/v1/workspaces/${workspace}/guests/${guest}`, { method: 'DELETE' }),
  createWorkspace: (body: { name: string; slug?: string }) =>
    request<Workspace>('/api/v1/workspaces', {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
    }),
  savedViews: (id: string) => request<List<SavedView>>(`/api/v1/workspaces/${id}/views`),
  iterations: (id: string) => request<List<Iteration>>(`/api/v1/workspaces/${id}/iterations`),
  iterationBurndown: (id: string) =>
    request<{ iteration: Iteration; points: BurndownPoint[]; stats: IterationStats }>(
      `/api/v1/iterations/${id}/burndown`,
    ),
  createIteration: (
    id: string,
    body: { name: string; startDate: string; endDate: string; status?: string },
  ) =>
    request<Iteration>(`/api/v1/workspaces/${id}/iterations`, {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
    }),
  patchIteration: (id: string, status: string) =>
    request<{ status: string }>(`/api/v1/iterations/${id}`, {
      method: 'PATCH',
      headers: JSON_HEADERS,
      body: JSON.stringify({ status }),
    }),
  deleteIteration: (id: string) =>
    request<void>(`/api/v1/iterations/${id}`, { method: 'DELETE' }),
  setTaskIteration: (taskId: string, iterationId: string) =>
    request<Task>(`/api/v1/tasks/${taskId}/iteration`, {
      method: 'PATCH',
      headers: JSON_HEADERS,
      body: JSON.stringify({ iterationId }),
    }),
  setTaskParent: (taskId: string, parentId: string) =>
    request<Task>(`/api/v1/tasks/${taskId}/parent`, {
      method: 'PATCH',
      headers: JSON_HEADERS,
      body: JSON.stringify({ parentId }),
    }),
  taskChildren: (taskId: string) => request<List<Task>>(`/api/v1/tasks/${taskId}/children`),
  taskDependencies: (taskId: string) =>
    request<List<Task>>(`/api/v1/tasks/${taskId}/dependencies`),
  addTaskDependency: (taskId: string, dependsOn: string) =>
    request<void>(`/api/v1/tasks/${taskId}/dependencies`, {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify({ dependsOn }),
    }),
  removeTaskDependency: (taskId: string, dependsOn: string) =>
    request<void>(`/api/v1/tasks/${taskId}/dependencies/${dependsOn}`, { method: 'DELETE' }),
  createSavedView: (id: string, body: { name: string; filters: Record<string, string> }) =>
    request<SavedView>(`/api/v1/workspaces/${id}/views`, {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
    }),
  deleteSavedView: (id: string, view: string) =>
    request<void>(`/api/v1/workspaces/${id}/views/${view}`, { method: 'DELETE' }),
  renameSavedView: (id: string, view: string, name: string) =>
    request<{ name: string }>(`/api/v1/workspaces/${id}/views/${view}`, {
      method: 'PATCH',
      headers: JSON_HEADERS,
      body: JSON.stringify({ name }),
    }),
  groups: (workspace: string) =>
    request<List<Group>>(`/api/v1/groups?workspace=${encodeURIComponent(workspace)}`),
  createGroup: (body: { workspaceId: string; name: string; description?: string }) =>
    request<Group>('/api/v1/groups', {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
    }),
  group: (id: string) =>
    request<{ group: Group; members: GroupMember[] }>(`/api/v1/groups/${id}`),
  addGroupMember: (id: string, body: { agentId: string; role: string }) =>
    request<GroupMember>(`/api/v1/groups/${id}/members`, {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
    }),
  updateGroup: (id: string, body: { name: string; description: string }) =>
    request<Group>(`/api/v1/groups/${id}`, { method: 'PATCH', headers: JSON_HEADERS, body: JSON.stringify(body) }),
  deleteGroup: (id: string) => request<void>(`/api/v1/groups/${id}`, { method: 'DELETE' }),
  removeGroupMember: (id: string, agentId: string) =>
    request<void>(`/api/v1/groups/${id}/members/${encodeURIComponent(agentId)}`, { method: 'DELETE' }),
  groupFlow: (id: string) => request<GroupFlowView>(`/api/v1/groups/${id}/flow`),
  putGroupFlow: (id: string, flow: GroupFlow) =>
    request<GroupFlowView>(`/api/v1/groups/${id}/flow`, { method: 'PUT', headers: JSON_HEADERS, body: JSON.stringify(flow) }),
  draftGroupFlow: (id: string) => request<GroupFlowDraft>(`/api/v1/groups/${id}/flow/draft`, { method: 'POST' }),
  groupFlowDraft: (id: string) => request<GroupFlowDraft>(`/api/v1/groups/${id}/flow/draft`),
  putGroupOwnFlow: (id: string, steps: FlowStep[]) =>
    request<GroupFlowView>(`/api/v1/groups/${id}/own-flow`, { method: 'PUT', headers: JSON_HEADERS, body: JSON.stringify({ steps }) }),
  resetGroupFlow: (id: string) => request<GroupFlowView>(`/api/v1/groups/${id}/flow`, { method: 'DELETE' }),
  groupMemories: (id: string) => request<List<GroupMemory>>(`/api/v1/groups/${id}/memories`),
  addGroupMemory: (id: string, body: string) =>
    request<GroupMemory>(`/api/v1/groups/${id}/memories`, { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify({ body }) }),
  deleteGroupMemory: (id: string, memoryId: string) =>
    request<void>(`/api/v1/groups/${id}/memories/${memoryId}`, { method: 'DELETE' }),
  taskGroupRuns: (taskId: string) => request<List<GroupRun>>(`/api/v1/tasks/${taskId}/group-runs`),
  /** Hands the task to a group; its lead decides who works on it. */
  startGroupRun: (taskId: string, body: { groupId: string; repo?: string; prompt?: string }) =>
    request<GroupRun>(`/api/v1/tasks/${taskId}/group-runs`, { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(body) }),
  cancelGroupRun: (id: string) => request<GroupRun>(`/api/v1/group-runs/${id}/cancel`, { method: 'POST' }),
  discussGroupPlan: (id: string) => request<AgentSession>(`/api/v1/group-runs/${id}/discuss`, { method: 'POST' }),
  openGroupChat: (groupId: string, repo?: string) =>
    request<AgentSession>(`/api/v1/groups/${groupId}/chat`, { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify({ repo }) }),
  handOffSession: (id: string, body: { title: string; body?: string; repo?: string }) =>
    request<{ task: Task; groupRun: GroupRun }>(`/api/v1/sessions/${id}/handoff`, { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(body) }),

  connectProvider: (body: {
    provider: string
    token: string
    baseUrl?: string
    instance?: string
    name?: string
    workspaceId?: string
    webhookSecret?: string
    reuseConnectionId?: string
    fields?: Record<string, string>
  }) =>
    request<{ provider: string; connection?: Connection; webhookId?: string }>('/api/v1/integrations/connect', {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
    }),
  githubAppStatus: () =>
    request<{ enabled: boolean; source?: 'env' | 'console'; slug?: string; htmlUrl?: string; owner?: string }>('/api/v1/integrations/github/app/status'),
  deleteGithubApp: () => request<void>('/api/v1/integrations/github/app', { method: 'DELETE' }),
  githubOAuthStatus: () =>
    request<{ enabled: boolean }>('/api/v1/integrations/github/oauth/status'),
  oauthStatus: () =>
    request<{ providers: string[] }>('/api/v1/integrations/oauth/status'),
  capabilities: () =>
    request<{ profile: string; authMode: string; publicUrl: string; oauthRedirect: string; webhook: boolean; polling: boolean }>('/api/v1/capabilities'),
  liveHosts: () => request<{ items: LiveHost[] }>('/api/v1/live/hosts'),
  agentConversations: (agentId: string, workspaceId: string) =>
    request<{ items: Conversation[] }>(
      `/api/v1/agents/${encodeURIComponent(agentId)}/conversations?workspaceId=${encodeURIComponent(workspaceId)}`,
    ),
  conversations: (workspaceId: string, cursor?: string) =>
    request<List<Conversation>>(
      `/api/v1/conversations?workspaceId=${encodeURIComponent(workspaceId)}${cursor ? `&cursor=${encodeURIComponent(cursor)}` : ''}`,
    ),
  openWorktreeConversation: (body: { transport?: DirectTransport | 'auto'; workspaceId: string; machineId: string; runtimeId: string; title?: string; cwd: string }) =>
    request<Conversation>('/api/v1/conversations/worktree', { method: 'POST', body: JSON.stringify(body) }),
  directories: (path: string, machineId?: string) =>
    request<DirectoryListing>(
      `/api/v1/fs/dirs?path=${encodeURIComponent(path)}${machineId ? `&machineId=${encodeURIComponent(machineId)}` : ''}`,
    ),
  openConversation: (body: { transport?: DirectTransport | 'auto'; workspaceId: string; machineId: string; runtimeId: string; title?: string; cwd?: string; isolated?: boolean }) =>
    request<Conversation>('/api/v1/conversations', { method: 'POST', body: JSON.stringify(body) }),
  createConversation: (
    agentId: string,
    body: { workspaceId: string; machineId?: string; runtimeId?: string; title?: string; provider?: string; cwd?: string },
  ) =>
    request<Conversation>(`/api/v1/agents/${encodeURIComponent(agentId)}/conversations`, {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  conversation: (id: string) =>
    request<{ conversation: Conversation; messages: ConversationMessage[] }>(`/api/v1/conversations/${encodeURIComponent(id)}`),
  renameConversation: (id: string, title: string) =>
    request<Conversation>(`/api/v1/conversations/${encodeURIComponent(id)}`, { method: 'PATCH', headers: JSON_HEADERS, body: JSON.stringify({ title }) }),
  closeConversation: (id: string, hard = false) =>
    request<void>(`/api/v1/conversations/${encodeURIComponent(id)}${hard ? '?hard=1' : ''}`, { method: 'DELETE' }),
  resumeConversation: (id: string) =>
    request<Conversation>(`/api/v1/conversations/${encodeURIComponent(id)}/resume`, { method: 'POST' }),
  stopLiveHost: (id: string) => request<void>(`/api/v1/live/hosts/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  catalog: (provider: string, body: { token?: string; baseUrl?: string; workspace?: string; connectionId?: string }) =>
    request<{ workspaces?: CatalogItem[]; projects?: CatalogItem[] }>('/api/v1/integrations/' + provider + '/catalog', { method: 'POST', body: JSON.stringify(body) }),
  oauthApp: (provider: string) =>
    request<{ provider: string; configured: boolean; clientId: string; clientSecret: string; callbackUrl: string; registerUrl?: string }>('/api/v1/integrations/' + provider + '/oauth/config'),
  saveOAuthApp: (provider: string, body: { clientId: string; clientSecret: string }) =>
    request<{ provider: string; configured: boolean; clientId: string; callbackUrl: string }>('/api/v1/integrations/' + provider + '/oauth/config', { method: 'PUT', body: JSON.stringify(body) }),
  deleteOAuthApp: (provider: string) =>
    request<void>('/api/v1/integrations/' + provider + '/oauth/config', { method: 'DELETE' }),
  assignmentRules: (workspace: string) =>
    request<List<AssignmentRule>>(`/api/v1/assignment-rules?workspace=${workspace}`),
  createAssignmentRule: (body: Partial<AssignmentRule> & { workspaceId: string }) =>
    request<AssignmentRule>('/api/v1/assignment-rules', { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(body) }),
  updateAssignmentRule: (id: string, body: Partial<AssignmentRule>) =>
    request<AssignmentRule>(`/api/v1/assignment-rules/${id}`, { method: 'PUT', headers: JSON_HEADERS, body: JSON.stringify(body) }),
  deleteAssignmentRule: (id: string) =>
    request<void>(`/api/v1/assignment-rules/${id}`, { method: 'DELETE' }),
  registerWebhook: (id: string) =>
    request<{ webhookIds: string[]; url: string }>(`/api/v1/connections/${id}/register-webhook`, { method: 'POST' }),
  connectionWebhook: (id: string) =>
    request<{ url: string; automationId: string }>(`/api/v1/connections/${id}/webhook`),
  bindings: (connectionId: string) =>
    request<List<ResourceBinding>>(`/api/v1/connections/${connectionId}/bindings`),
  /** Binds a connection's resource to a workspace. Who works its items is set by automations. */
  createBinding: (connectionId: string, body: { workspaceId: string; externalId: string; name?: string; kind?: string; direction?: string; accountId?: string; settings?: Record<string, string> }) =>
    request<{ binding: ResourceBinding }>(`/api/v1/connections/${connectionId}/bindings`, {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
    }),
  patchBinding: (id: string, body: { settings?: Record<string, string>; enabled?: boolean; name?: string }) =>
    request<{ binding: ResourceBinding }>(`/api/v1/bindings/${id}`, {
      method: 'PATCH',
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
    }),
  bindingStates: (id: string) =>
    request<List<{ id: string; name: string; group?: string }>>(`/api/v1/bindings/${id}/states`),
  deleteBinding: (id: string) =>
    request<void>(`/api/v1/bindings/${id}`, { method: 'DELETE' }),
  accounts: (connectionId: string) =>
    request<List<ConnectionAccount>>(`/api/v1/connections/${connectionId}/accounts`),
  createAccount: (connectionId: string, body: { token: string; kind?: string; login?: string; email?: string; externalId?: string; isDefault?: boolean }) =>
    request<{ account: ConnectionAccount }>(`/api/v1/connections/${connectionId}/accounts`, {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
    }),
  setDefaultAccount: (id: string) =>
    request<{ account: ConnectionAccount }>(`/api/v1/accounts/${id}`, {
      method: 'PATCH',
      headers: JSON_HEADERS,
      body: JSON.stringify({ isDefault: true }),
    }),
  deleteAccount: (id: string) =>
    request<void>(`/api/v1/accounts/${id}`, { method: 'DELETE' }),
  identities: (workspace: string) =>
    request<List<ExternalIdentity>>(`/api/v1/workspaces/${workspace}/identities`),
  createIdentity: (workspace: string, body: { provider: string; externalId: string; login?: string; email?: string; memberId: string }) =>
    request<{ identity: ExternalIdentity }>(`/api/v1/workspaces/${workspace}/identities`, {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
    }),
  linkIdentity: (id: string, memberId: string) =>
    request<{ identity: ExternalIdentity }>(`/api/v1/identities/${id}`, {
      method: 'PATCH',
      headers: JSON_HEADERS,
      body: JSON.stringify({ memberId }),
    }),  deleteIdentity: (id: string) =>
    request<void>(`/api/v1/identities/${id}`, { method: 'DELETE' }),
  memberIdentities: (workspace: string) =>
    request<List<MemberIdentity>>(`/api/v1/workspaces/${workspace}/member-identities`),
  createMemberIdentity: (workspace: string, body: { memberId: string; provider: string; externalId: string; login?: string; email?: string; token?: string }) =>
    request<{ identity: MemberIdentity }>(`/api/v1/workspaces/${workspace}/member-identities`, {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
    }),
  deleteMemberIdentity: (id: string) =>
    request<void>(`/api/v1/member-identities/${id}`, { method: 'DELETE' }),
  connectionUsers: (id: string, q: string) =>
    request<{ items: ProviderUser[] }>(`/api/v1/connections/${id}/users?q=${encodeURIComponent(q)}`),
  createJiraImport: (workspace: string, body: { connectionId: string; jql: string; limit?: number; startAt?: number }) =>
    request<{ batch: ImportBatch }>(`/api/v1/workspaces/${workspace}/imports/jira`, {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
    }),
  importRuntime: () =>
    request<{ concurrency: number; active: number; queued: number; running: number }>('/api/v1/imports/runtime'),  imports: (workspace: string) => request<{ items: ImportBatch[] }>(`/api/v1/workspaces/${workspace}/imports`),
  cancelImport: (id: string) =>
    request<{ status: string }>(`/api/v1/imports/${id}/cancel`, { method: 'POST' }),  resumeImport: (id: string) =>
    request<{ batch: ImportBatch }>(`/api/v1/imports/${id}/resume`, { method: 'POST' }),  rollbackImport: (id: string) =>
    request<{ deleted: number; skipped: number }>(`/api/v1/imports/${id}/rollback`, { method: 'POST' }),  connectionSyncStatus: (id: string) =>
    request<{ cursor: { lastSyncedAt: string; lastFullAt: string; lastError: string }; webhookLive?: boolean; intervalMinutes?: number }>(`/api/v1/connections/${id}/sync-status`),
  webhookDeliveries: (automationId: string) =>
    request<{ items: { id: string; provider: string; kind: string; status: string; reason: string; runId: string; body?: string; createdAt: string }[] }>('/api/v1/webhook-deliveries/' + automationId),
  replayWebhookDelivery: (id: string) =>
    request<{ status: number; result: string }>('/api/v1/webhook-deliveries/' + id + '/replay', { method: 'POST' }),
  registerBindingWebhook: (connectionId: string, bindingId: string) =>
    request<{ webhookId: string; url: string; bindingId: string }>(
      '/api/v1/connections/' + connectionId + '/bindings/' + bindingId + '/register-webhook',
      { method: 'POST' },
    ),
  mergeConnection: (targetId: string, sourceId: string) =>
    request<{ moved: number }>('/api/v1/connections/' + targetId + '/merge/' + sourceId, { method: 'POST' }),
  connections: (workspace: string) =>
    request<List<Connection>>(`/api/v1/connections?workspace=${workspace}`),
  reconnectConnection: (id: string, body: { token: string; baseUrl?: string }) =>
    request<{ connection: Connection }>(`/api/v1/connections/${id}/reconnect`, {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
    }),
  patchConnection: (id: string, body: { name?: string; baseUrl?: string; instance?: string; enabled?: boolean; fields?: Record<string, string>; webhookSecret?: string; settings?: Record<string, string> }) =>
    request<{ connection: Connection }>(`/api/v1/connections/${id}`, {
      method: 'PATCH',
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
    }),
  connectionStates: (id: string) =>
    request<List<{ id: string; name: string; group?: string }>>(`/api/v1/connections/${id}/states`),
  deleteConnection: (id: string) =>
    request<void>(`/api/v1/connections/${id}`, { method: 'DELETE' }),
  workSync: (provider: string, instance?: string, workspaceId?: string, connectionId?: string) =>
    request<{ synced: number; provider: string }>('/api/v1/work/sync', {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify({ provider, instance, workspaceId, connectionId }),
    }),
  summonTask: (id: string) =>
    request<{ agent: Agent; run: Run }>(`/api/v1/tasks/${id}/summon`, { method: 'POST' }),
  assignTask: (id: string, body: { agentId?: string; groupId?: string }) =>
    request<Task>(`/api/v1/tasks/${id}/assignee`, {
      method: 'PATCH',
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
    }),
  startTaskTeam: (
    id: string,
    body: { repo: string; roles: { role: string; agentId: string }[] },
  ) =>
    request<{ items: Run[] }>(`/api/v1/tasks/${id}/team`, {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
    }),
  taskNotes: (id: string) => request<List<TaskNote>>(`/api/v1/tasks/${id}/notes`),
  taskComments: (id: string) => request<List<TaskComment>>(`/api/v1/tasks/${id}/comments`),
  /** Without an author, the comment is the signed-in user's. */
  addTaskComment: (id: string, body: string, author = '') =>
    request<TaskComment>(`/api/v1/tasks/${id}/comments`, {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify({ body, author }),
    }),
  /** Comments, here or on the platform, and hands the words to the task's agent, which goes on in its session on the task. */
  commentAndStart: (id: string, body: string, platform = false, agentId = '') =>
    request<{ comment?: TaskComment; platformComment?: ExternalComment; run: Run }>(`/api/v1/tasks/${id}/comments`, {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify({ body, start: true, platform, agentId: agentId || undefined }),
    }),
  addTaskNote: (id: string, body: string, author = 'human') =>
    request<TaskNote>(`/api/v1/tasks/${id}/notes`, {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify({ body, author }),
    }),
  createRun: (body: { repo: string; prompt: string; agentId?: string; workspaceId: string }) =>
    request<Run>('/api/v1/runs', {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify({
        work: { provider: 'manual', instance: 'web', type: 'task', id: String(Date.now()) },
        workspaceId: body.workspaceId,
        agentId: body.agentId || 'claude',
        repo: body.repo,
        prompt: body.prompt,
      }),
    }),
  /** Tells a run's agent something while it works. */
  messageRun: (id: string, text: string) =>
    request<{ id: string }>(`/api/v1/runs/${id}/messages`, { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify({ text }) }),
  retryRun: (id: string) => request<Run>(`/api/v1/runs/${id}/retry`, { method: 'POST' }),
  cancelRun: (id: string) =>
    request<{ status: string }>(`/api/v1/runs/${id}/cancel`, { method: 'POST' }),
  approvals: (workspace: string, cursor?: string) =>
    request<List<Approval>>(
      `/api/v1/approvals?status=pending&workspace=${encodeURIComponent(workspace)}${cursor ? `&cursor=${encodeURIComponent(cursor)}` : ''}`,
    ),
  decide: (id: string, decision: 'approved' | 'denied') =>
    request<{ status: string }>(`/api/v1/approvals/${id}/decision`, {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify({ decision, by: 'console' }),
    }),

  providers: () => request<List<Provider>>('/api/v1/providers'),
  probeProvider: (id: string) =>
    request<{ ok: boolean; error?: string }>(`/api/v1/providers/${encodeURIComponent(id)}/probe`, {
      method: 'POST',
    }),
  acpRegistry: (q = '') => request<{ items: ACPRegistryEntry[]; fetchedAt: string }>(`/api/v1/acp/registry?q=${encodeURIComponent(q)}`),
  usage: (workspace: string, days = 30) => request<UsageSummary>(`/api/v1/usage?workspace=${workspace}&days=${days}`),
  automations: (workspace: string) =>
    request<List<UnifiedAutomation>>(`/api/v1/automations?workspace=${workspace}`),
  createAutomation: (body: {
    workspaceId: string
    kind?: 'schedule' | 'event'
    name: string
    schedule?: string
    agentId: string
    groupId?: string
    repo?: string
    prompt?: string
    precheck?: string
    missedGraceSeconds?: number
    reuseSession?: boolean
    provider?: string
    instance?: string
    triggerKind?: string
    triggerValue?: string
    writeback?: Record<string, unknown>
    stateMap?: Record<string, string>
    skip?: SkipCheck
    enabled: boolean
  }) =>
    request<UnifiedAutomation>('/api/v1/automations', {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
    }),
  updateAutomation: (id: string, body: Record<string, unknown>) =>
    request<UnifiedAutomation>(`/api/v1/automations/${id}`, {
      method: 'PUT',
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
    }),
  runAutomation: (id: string) =>
    request<Run>(`/api/v1/automations/${id}/run`, { method: 'POST' }),
  deleteAutomation: (id: string) =>
    request<void>(`/api/v1/automations/${id}`, { method: 'DELETE' }),

  machines: () => request<List<Machine>>('/api/v1/machines'),
  machine: (id: string) => request<Machine>(`/api/v1/machines/${id}`),
  deleteMachine: (id: string) => request<void>(`/api/v1/machines/${id}`, { method: 'DELETE' }),
  upgradeMachineAgentd: (id: string) => request<MachineJob>(`/api/v1/machines/${id}/agentd-upgrades`, { method: 'POST' }),
  checkMachineRuntimes: (id: string) =>
    request<MachineJob>(`/api/v1/machines/${id}/runtime-checks`, { method: 'POST' }),
  installMachineACP: (id: string, registryId: string) =>
    request<MachineJob>(`/api/v1/machines/${id}/acp-installs`, { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify({ registryId }) }),
  uninstallMachineACP: (id: string, registryId: string) =>
    request<MachineJob>(`/api/v1/machines/${id}/acp-installs?registryId=${encodeURIComponent(registryId)}`, { method: 'DELETE' }),
  machineJob: (id: string) => request<MachineJob>(`/api/v1/machine-jobs/${id}`),
  /** baseUrl reaches this plane; machines' agentd should match its version. */
  systemInfo: () =>
    request<{ baseUrl: string; version: string; hosts?: MobileHost[]; agentdInstaller?: AgentdInstaller }>('/api/v1/system/info'),
  storage: () => request<StorageStatus>('/api/v1/system/storage'),
  setRunRetention: (runRetentionDays: number) =>
    request<StorageStatus>('/api/v1/system/storage', { method: 'PUT', body: JSON.stringify({ runRetentionDays }) }),
  compactStorage: () => request<StorageStatus>('/api/v1/system/storage/compact', { method: 'POST' }),
  machineJoinToken: () =>
    request<{ token: string; expiresAt: string }>('/api/v1/machines/join-token', {
      method: 'POST',
    }),
  runtimes: () => request<List<RuntimeInfo>>('/api/v1/runtimes'),
  takeoverMachine: (id: string, targetId: string) =>
    request<{ agents: number; runs: number }>(`/api/v1/machines/${id}/takeover`, {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify({ targetId }),
    }),
  setMachineStatus: (id: string, status: string) =>
    request<{ status: string }>(`/api/v1/machines/${id}/status`, { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify({ status }) }),
  skills: (workspace: string) => request<List<Skill>>(`/api/v1/skills?workspace=${workspace}`),
  deleteSkill: (id: string) => request<void>(`/api/v1/skills/${id}`, { method: 'DELETE' }),
installSkill: (body: { workspaceId: string; name?: string; body?: string; sourceUrl?: string; version?: string; source?: string; tags?: string[] }) =>
    request<Skill>('/api/v1/skills/install', { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify(body) }),
  skillMarket: (workspace: string) =>
    request<List<MarketSkill> & { sources: SkillSource[] }>(`/api/v1/skills/market?workspace=${encodeURIComponent(workspace)}`),
  skillFiles: (id: string) =>
    request<List<{ path: string; size: number; content?: string }>>(`/api/v1/skills/${id}/files`),
  addSkillSource: (repo: string) =>
    request<SkillSource>('/api/v1/skills/sources', { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify({ repo }) }),
  removeSkillSource: (repo: string) =>
    request<void>(`/api/v1/skills/sources?repo=${encodeURIComponent(repo)}`, { method: 'DELETE' }),
  installMarketSkill: (id: string, body: { workspaceId: string }) =>
    request<{ skill: Skill }>(`/api/v1/skills/market/${id}/install`, {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
    }),
  setSkillEnabled: (id: string, enabled: boolean) =>
    request<Skill>(`/api/v1/skills/${id}/enabled`, { method: 'POST', headers: JSON_HEADERS, body: JSON.stringify({ enabled }) }),

  /** Agents serving a workspace; never the assistant. */
  agents: (workspace: string) => request<List<Agent>>(`/api/v1/agents?workspace=${workspace}`),
  /** The plane's assistant, or null before it is set up. */
  assistant: () => request<{ agent: Agent | null }>('/api/v1/assistant'),
  putAssistant: (body: { name?: string; machineId: string; backend: string; model?: string }) =>
    request<{ agent: Agent }>('/api/v1/assistant', { method: 'PUT', headers: JSON_HEADERS, body: JSON.stringify(body) }),
  createAgent: (body: {
    name: string
    instructions?: string
    backend: string
    model: string
    sessionMode?: 'off' | 'task' | 'agent'
    workspaceId: string
    workspaceIds?: string[]
    machineId?: string
    tools?: Record<string, unknown>
  }) =>
    request<Agent>('/api/v1/agents', {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
    }),
  deleteAgent: (id: string) =>
    request<void>(`/api/v1/agents/${id}`, { method: 'DELETE' }),
  updateAgent: (id: string, body: Record<string, unknown>) =>
    request<Agent>(`/api/v1/agents/${id}`, {
      method: 'PUT',
      headers: JSON_HEADERS,
      body: JSON.stringify(body),
    }),
  agentEnv: (id: string) => request<{ keys: string[] }>(`/api/v1/agents/${id}/env`),
  putAgentEnv: (id: string, vars: Record<string, string>) =>
    request<{ keys: number }>(`/api/v1/agents/${id}/env`, {
      method: 'PUT',
      headers: JSON_HEADERS,
      body: JSON.stringify({ vars }),
    }),
  createMobilePairing: (workspaceId?: string) =>
    request<{ id: string; code: string; expiresAt: number; hosts: MobileHost[] }>('/api/v1/mobile/pairings', {
      method: 'POST',
      headers: JSON_HEADERS,
      body: JSON.stringify({ workspaceId: workspaceId ?? '' }),
    }),
  mobileDevices: () => request<{ items: MobileDevice[] }>('/api/v1/mobile/devices'),
  tailscale: () => request<TailscaleStatus>('/api/v1/tailscale'),
  tailscaleLogout: () => request<TailscaleStatus>('/api/v1/tailscale/logout', { method: 'POST' }),
  revokeMobileDevice: (id: string) =>
    request<void>(`/api/v1/mobile/devices/${id}`, { method: 'DELETE' }),
}

/**
 * Polls a machine job until the host finishes it. Installs can take minutes
 * (npm, uv or a binary download), hence the generous timeout.
 */
export async function waitForMachineJob(id: string, timeoutMs = 10 * 60 * 1000): Promise<MachineJob> {
  const deadline = Date.now() + timeoutMs
  for (;;) {
    const job = await api.machineJob(id)
    if (job.status === 'done' || job.status === 'failed') return job
    if (Date.now() > deadline) throw new Error('timed out waiting for the host')
    await new Promise((resolve) => setTimeout(resolve, 1500))
  }
}
