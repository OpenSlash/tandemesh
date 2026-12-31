import { cacheGeneration, isKept, recall, remember } from './cache'
import { routed } from './tailnet'

export interface MobileDevice {
  id: string
  name: string
  platform: string
  createdAt: number
  lastUsedAt: number
}

export interface Workspace {
  id: string
  name: string
}

export interface TaskExecution {
  state: 'needs_you' | 'running' | 'queued' | 'failed' | 'to_review' | 'skipped'
  /** What a task in needs_you waits for, such as approval or unpublished. */
  reason?: string
  /** The agent's reason when it skipped the task or handed it back. */
  note?: string
  since: string
  agentId?: string
}

export interface Task {
  id: string
  workspaceId?: string
  title: string
  status: string
  /** Where the task lives: a platform id such as github, or local for one made here. */
  provider?: string
  origin?: string
  instance?: string
  /** Display name of the source project, resolved by the API. */
  instanceName?: string
  workType?: string
  workId?: string
  url?: string
  body?: string
  labels?: string[]
  /** The person on the task's platform, or the member here for a local task. */
  assignee?: string
  assigneeMemberId?: string
  assigneeAgentId?: string
  assigneeGroupId?: string
  inboxState?: 'inbox' | 'later' | 'cleared'
  inboxReadAt?: string
  runCount?: number
  activeRuns?: number
  failedRuns?: number
  succeededRuns?: number
  readyToClose?: boolean
  /** Where agents are with the task; absent when nothing happens on it. */
  execution?: TaskExecution
  updatedAt: string
}

/** One line of a task's story: a status change, an assignment, a comment, a run event. */
export interface TaskActivityItem {
  source: string
  type: string
  ts: string
  actor?: string
  runId?: string
  agentId?: string
  payload?: Record<string, unknown>
}

/** A comment on the task's platform, read or posted through Tandemesh. */
export interface ExternalComment {
  id: string
  taskId: string
  provider: string
  author: string
  body: string
  direction?: 'inbound' | 'outbound'
  createdAt: string
}

export interface TaskCommit {
  id: string
  repo: string
  sha: string
  url: string
  message: string
  createdAt: string
}

export interface TaskNote {
  id: string
  taskId: string
  author: string
  body: string
  createdAt: string
}

export type InboxState = 'inbox' | 'later' | 'cleared'

/** What a queued run waits for, or a new one would; no machine means any would do. */
export interface RunWait {
  reason: 'offline' | 'busy' | 'runtime'
  machine?: string
  runtime?: string
}

export interface AgentSession {
  waitingFor?: RunWait
  id: string
  workspaceId: string
  taskId?: string
  agentId: string
  backend?: string
  model?: string
  title: string
  repo?: string
  status: string
  lastRunStatus?: string
  lastRunId?: string
  attention?: Attention
  updatedAt: string
}

export interface Agent {
  id: string
  name: string
  backend: string
  machineId?: string
  model?: string
  workspaceId: string
  // 'assistant' marks the plane's own assistant, whose chats are kept apart.
  role?: string
}

/** Agents that work a task together: a lead plans, members work, a reviewer checks. */
export interface Group {
  id: string
  workspaceId: string
  name: string
  description: string
}

export interface GroupMember {
  groupId: string
  agentId: string
  role: string
}

/** One time a group worked a task. */
export interface GroupRun {
  id: string
  groupId: string
  taskId: string
  status: 'running' | 'succeeded' | 'failed' | 'cancelled'
}

/** The role of the agent behind the global assistant (internal/assistant). */
export const ASSISTANT_ROLE = 'assistant'
/** The assistant's chats live in the default workspace; its tools reach every workspace. */
export const ASSISTANT_WORKSPACE = 'ws_default'

export type DirectTransport = 'native' | 'acp'

export interface RuntimeCatalogEntry {
  id: string
  name: string
  command?: string
}

export interface RuntimeInfo {
  cli?: string
  directTransports?: DirectTransport[]
  loadSession?: boolean
  id: string
  name: string
  status: string
  version?: string
  launcher?: string
  registryId?: string
  /** What it offered when last checked; absent when it did not say. */
  models?: { id: string; name?: string }[]
  defaultModel?: string
}

export interface DirectoryEntry {
  name: string
  path: string
}

export interface DirectoryListing {
  path: string
  parent: string
  roots?: DirectoryEntry[]
  entries: DirectoryEntry[]
}

export interface RuntimeOwner {
  kind: 'unknown' | 'tandemesh' | 'terminal' | 'other' | string
  pid?: number
  detail?: string
}

export interface NativeProcess {
  pid: number
  command: string
  kind: string
}

export interface ConversationRuntime {
  capabilities: {
    resumeMode: string
    providerWriterLock: boolean
    supportsObserver: boolean
    supportsTakeover: boolean
    supportsNativePermissions: boolean
  }
  owner: RuntimeOwner
}

export interface TranscriptMessage {
  role: 'user' | 'assistant' | string
  text: string
  at?: string
}

export interface HistoryEntry {
  machineId?: string
  id: string
  agent: string
  title: string
  cwd: string
  preview: string
  updatedAt: string
}

export interface Machine {
  id: string
  name: string
  status: string
  labels?: string[]
  lastSeen?: string
  runtimeDetails?: RuntimeInfo[]
}

export interface UsageSummary {
  runs: number
  inputTokens: number
  outputTokens: number
}

export interface Conversation {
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
  // Whether the session is connected now, and what it is doing: working,
  // waiting on a permission, or nothing when idle.
  online?: boolean
  activity?: 'working' | 'waiting'
  updatedAt: string
}

export interface ConversationMessage {  id: string
  conversationId: string
  role: string
  kind: string
  text: string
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

export interface TaskComment {
  id: string
  taskId: string
  author: string
  body: string
  createdAt: string
}

export interface TerminalProgram {
  state: 'blocked' | 'error' | 'working' | 'done' | 'idle'
  app?: string
  title?: string
}

export interface TerminalSession {
  programStatus?: TerminalProgram[]
  exitCode?: number
  id: string
  machineId: string
  workspaceId: string
  shell: string
  // Given by the user; replaces the automatic name.
  name?: string
  cwd?: string
  status: string
  cols: number
  rows: number
  // Set when the terminal belongs to an agent session; such terminals are listed with it.
  agentSessionId?: string
  sessionArchived?: boolean
  createdAt?: string
  lastSeenAt?: string
}

export interface Attention {
  terminalId?: string
  reason: 'direct' | 'paused' | 'approval' | 'question' | 'interrupted' | 'failed' | 'terminal' | 'confirm' | 'review' | 'handed_back'
  // The approval, question or notification id; for interrupted and review, the run id.
  ref: string
  since: string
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

export interface Notification {
  id: string
  workspaceId: string
  type: string
  title: string
  body?: string
  /** A path of the web console. */
  link?: string
  readAt?: string
  createdAt: string
}

export interface AttentionItem extends Attention {
  conversationId?: string
  workspaceId: string
  runId?: string
  sessionId?: string
  /** Set when the item is answered on a task: a plan to confirm, a group that stopped, work to review. */
  taskId?: string
  title: string
  count?: number
  /** The agent's reason for a task it handed back. */
  note?: string
}

export interface Approval {
  id: string
  runId: string
  tool: string
  command?: string
  risk?: string
  status: string
}

export interface AgentQuestion {
  id: string
  sessionId: string
  runId: string
  question: string
  options?: string[]
  status: string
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

export interface Run {
  /** When the plane's retention setting deleted what the agent did on the way. */
  detailsClearedAt?: string
  id: string
  waitingFor?: RunWait
  workspaceId?: string
  status: string
  agentId?: string
  prompt?: string
  errorCode?: string
  errorMessage?: string
  sessionId?: string
  attention?: Attention
  role?: string
  snapshot?: { title?: string }
  // The external item the run works on, such as an issue.
  work?: { provider: string; type?: string; id?: string; url: string }
  variantLabel?: string
  /** What the run changed, once it has a worktree. */
  diffStat?: { files: number; additions: number; deletions: number }
  machineId?: string
  attempt?: number
  /** While queued after a failed try: when it is tried again, and how often it was. */
  retryAt?: string
  retries?: number
  model?: string
  inputTokens?: number
  outputTokens?: number
  usageEstimated?: boolean
  createdAt: string
}

export interface TaskPullRequest {
  id: string
  repo: string
  number: number
  url: string
  title: string
  state: string
}

interface PairingResponse {
  token: string
  device: MobileDevice
  user: string
}

interface ListResponse<T> {
  items: T[]
}

export function normalizeBaseUrl(value: string) {
  return value.trim().replace(/\/+$/, '')
}

// Unreachable LAN addresses can stall fetch for minutes before the OS gives up.
const DEFAULT_TIMEOUT_MS = 30000
export const PROBE_TIMEOUT_MS = 6000
// Starting or resuming a live session waits up to 60 seconds on the plane while the agent boots.
const LIVE_START_TIMEOUT_MS = 65000

async function fetchWithTimeout(url: string, init: RequestInit = {}, timeoutMs = DEFAULT_TIMEOUT_MS): Promise<Response> {
  const controller = new AbortController()
  let timer: ReturnType<typeof setTimeout> | null = null
  const timeout = new Promise<never>((_, reject) => {
    timer = setTimeout(() => {
      controller.abort()
      reject(new TandemeshApiError('Cannot reach the desktop app.', 0, 'E_NETWORK'))
    }, timeoutMs)
  })
  try {
    // The race also covers runtimes whose fetch ignores the abort signal.
    return await Promise.race([fetch(routed(url), { ...init, signal: controller.signal }), timeout])
  } catch (error) {
    if (error instanceof TandemeshApiError) throw error
    throw new TandemeshApiError('Cannot reach the desktop app.', 0, 'E_NETWORK')
  } finally {
    if (timer) clearTimeout(timer)
  }
}

async function readJson<T>(response: Response): Promise<T> {
  if (!response.ok) {
    const raw = await response.text()
    const parsed = apiErrorMessage(raw, response.status)
    throw new TandemeshApiError(parsed.message, response.status, parsed.code)
  }
  if (response.status === 204) return undefined as T
  return (await response.json()) as T
}

export async function exchangePairing(
  baseUrl: string,
  code: string,
  deviceName: string,
  platform: string,
  /** There is another address to try after this one, so do not wait long for it. */
  hasFallback = false,
): Promise<PairingResponse> {
  const response = await fetchWithTimeout(
    `${normalizeBaseUrl(baseUrl)}/api/v1/mobile/pairings/exchange`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ code, deviceName, platform }),
    },
    // Giving up on a slow answer can waste the code: the plane may have used it already.
    hasFallback ? PROBE_TIMEOUT_MS : DEFAULT_TIMEOUT_MS,
  )
  return readJson<PairingResponse>(response)
}

export interface LiveHost {
  id: string
  name?: string
  runtime?: string
  runtimeSession?: string
  connectedAt: string
  clients: number
}

export class TandemeshApiError extends Error {
  code: string
  status: number

  constructor(message: string, status: number, code = '') {
    super(message)
    this.name = 'TandemeshApiError'
    this.status = status
    this.code = code
  }
}

function apiErrorMessage(raw: string, status: number): { message: string; code: string } {
  try {
    const parsed = JSON.parse(raw) as { error?: { code?: string; message?: string } }
    if (parsed.error?.message) {
      return { message: parsed.error.message, code: parsed.error.code ?? '' }
    }
  } catch {
    // Not a JSON error envelope.
  }
  return { message: raw || `HTTP ${status}`, code: '' }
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

export const WORKSPACES_PATH = '/api/v1/workspaces'

export class TandemeshClient {
  constructor(
    private readonly baseUrl: string,
    private readonly token: string,
  ) {}

  protected async request<T>(path: string, init?: RequestInit, timeoutMs = DEFAULT_TIMEOUT_MS): Promise<T> {
    const headers = new Headers(init?.headers)
    headers.set('Authorization', `Bearer ${this.token}`)
    const asked = cacheGeneration()
    const response = await fetchWithTimeout(`${normalizeBaseUrl(this.baseUrl)}${path}`, { ...init, headers }, timeoutMs)
    if (init || response.status !== 200 || !isKept(path)) return readJson<T>(response)
    const text = await response.text()
    const value = JSON.parse(text) as T
    remember(path, text, asked)
    return value
  }

  /** The same requests answered from what the phone kept; one it has nothing for fails. */
  get saved(): TandemeshClient {
    return new SavedClient(this.baseUrl, this.token)
  }

  /** An ACP Registry icon: a single-colour SVG drawn with currentColor. */
  async acpIcon(registryId: string): Promise<string> {
    const response = await fetchWithTimeout(
      `${normalizeBaseUrl(this.baseUrl)}/api/v1/acp/icons/${encodeURIComponent(registryId)}`,
      { headers: { Authorization: `Bearer ${this.token}` } },
      DEFAULT_TIMEOUT_MS,
    )
    if (!response.ok) throw new Error(`icon ${registryId}: ${response.status}`)
    return response.text()
  }

  workspaces(timeoutMs = DEFAULT_TIMEOUT_MS) {
    return this.request<ListResponse<Workspace>>(WORKSPACES_PATH, undefined, timeoutMs)
  }

  liveHosts() {
    return this.request<ListResponse<LiveHost>>('/api/v1/live/hosts')
  }

  tasks(workspaceId: string, status?: string) {
    const query = `workspace=${encodeURIComponent(workspaceId)}${status ? `&status=${encodeURIComponent(status)}` : ''}`
    return this.request<ListResponse<Task>>(`/api/v1/tasks?${query}`)
  }

  /** My work: tasks in one inbox state, across all workspaces, like the web's inbox. */
  inbox(state: InboxState) {
    return this.request<ListResponse<Task>>(`/api/v1/tasks?workspace=all&inbox=${state}`)
  }

  inboxCounts() {
    return this.request<{ counts: Record<InboxState, number>; unread: number }>('/api/v1/tasks/inbox/counts?workspace=all')
  }

  setTaskInbox(id: string, state: InboxState) {
    return this.request<Task>(`/api/v1/tasks/${encodeURIComponent(id)}/inbox`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ state }),
    })
  }

  markTaskRead(id: string) {
    return this.request<unknown>(`/api/v1/tasks/${encodeURIComponent(id)}/read`, { method: 'POST' })
  }

  /** Runs of one workspace; status "attention" lists the runs waiting on a person. */
  runs(workspaceId: string, status = '') {
    // Runs waiting on you include the assistant's; the history leaves them to its chats.
    const filter =
      status === 'attention'
        ? '&attention=1'
        : `&excludeRole=${ASSISTANT_ROLE}${status ? `&status=${encodeURIComponent(status)}` : ''}`
    return this.request<ListResponse<Run>>(`/api/v1/runs?workspace=${encodeURIComponent(workspaceId)}${filter}`)
  }

  task(id: string) {
    return this.request<{ task: Task; runs: Run[] }>(`/api/v1/tasks/${id}`)
  }

  patchTask(id: string, status: string) {
    return this.request<Task>(`/api/v1/tasks/${id}`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ status }),
    })
  }

  comments(id: string) {
    return this.request<ListResponse<TaskComment>>(`/api/v1/tasks/${id}/comments`)
  }

  addComment(id: string, body: string) {
    return this.request<TaskComment>(`/api/v1/tasks/${id}/comments`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ body }),
    })
  }

  /** Who is signed in. */
  me() {
    return this.request<{ name: string; role: string }>('/api/v1/me')
  }

  /** The task's story; the milestones view leaves out each run's step-by-step events. */
  taskActivity(id: string, limit = 500) {
    return this.request<ListResponse<TaskActivityItem>>(`/api/v1/tasks/${encodeURIComponent(id)}/activity?limit=${limit}&view=milestones`)
  }

  platformComments(id: string) {
    return this.request<ListResponse<ExternalComment>>(`/api/v1/tasks/${encodeURIComponent(id)}/platform-comments`)
  }

  addPlatformComment(id: string, body: string) {
    return this.request<{ comment: ExternalComment; url: string }>(`/api/v1/tasks/${encodeURIComponent(id)}/platform-comments`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ body }),
    })
  }

  /** Comments, here or on the platform, and hands the words to an agent, which goes on in its session on the task. */
  commentAndStart(id: string, body: string, platform: boolean, agentId: string) {
    return this.request<{ run: Run }>(`/api/v1/tasks/${encodeURIComponent(id)}/comments`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ body, start: true, platform, agentId }),
    })
  }

  /** Gives the task to an agent or a group to work on. */
  assignTask(id: string, body: { agentId?: string; groupId?: string }) {
    return this.request<Task>(`/api/v1/tasks/${encodeURIComponent(id)}/assignee`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    })
  }

  /** Assigns a platform task to a member through their linked account. */
  assignTaskMember(id: string, memberId: string) {
    return this.request<{ assignee: string }>(`/api/v1/tasks/${encodeURIComponent(id)}/assignee`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ memberId }),
    })
  }

  /** Assigns a local task to a member here. */
  assignLocalMember(id: string, memberId: string) {
    return this.request<unknown>(`/api/v1/tasks/${encodeURIComponent(id)}/member-assignee`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ memberId, login: memberId, autoDispatch: false }),
    })
  }

  taskCommits(id: string) {
    return this.request<ListResponse<TaskCommit>>(`/api/v1/tasks/${encodeURIComponent(id)}/commits`)
  }

  taskNotes(id: string) {
    return this.request<ListResponse<TaskNote>>(`/api/v1/tasks/${encodeURIComponent(id)}/notes`)
  }

  /** The times groups worked the task, newest first. */
  taskGroupRuns(id: string) {
    return this.request<ListResponse<GroupRun>>(`/api/v1/tasks/${encodeURIComponent(id)}/group-runs`)
  }

  /** Opens the chat with the group's lead about one group run, or the one already open. */
  chatWithLead(groupRunId: string) {
    return this.request<AgentSession>(`/api/v1/group-runs/${encodeURIComponent(groupRunId)}/discuss`, { method: 'POST' })
  }

  addTaskNote(id: string, body: string) {
    return this.request<TaskNote>(`/api/v1/tasks/${encodeURIComponent(id)}/notes`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ body, author: 'human' }),
    })
  }

  /** The platforms the plane knows, with the names they call themselves. */
  providers() {
    return this.request<ListResponse<{ id: string; name: string }>>('/api/v1/providers')
  }

  /** Items waiting on the signed-in person, across their workspaces. */
  attention() {
    return this.request<ListResponse<AttentionItem> & { work?: WorkState[] }>('/api/v1/attention?workspace=all&mine=1&direct=1')
  }

  sessionQuestions(sessionId: string) {
    return this.request<ListResponse<AgentQuestion>>(`/api/v1/sessions/${encodeURIComponent(sessionId)}/questions`)
  }

  answerQuestion(id: string, answer: string) {
    return this.request<AgentQuestion>(`/api/v1/questions/${encodeURIComponent(id)}/answer`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ answer }),
    })
  }

  run(id: string) {
    return this.request<Run>(`/api/v1/runs/${id}`)
  }

  cancelRun(id: string) {
    return this.request<{ status: string }>(`/api/v1/runs/${encodeURIComponent(id)}/cancel`, { method: 'POST' })
  }

  /** Tells a run's agent something while it works. */
  messageRun(id: string, text: string) {
    return this.request<{ id: string }>(`/api/v1/runs/${encodeURIComponent(id)}/messages`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ text }),
    })
  }

  // The retry is a new run; its id replaces the old one on screen.
  retryRun(id: string) {
    return this.request<Run>(`/api/v1/runs/${encodeURIComponent(id)}/retry`, { method: 'POST' })
  }

  startTaskRun(id: string, body: { agentId: string; repo: string; prompt?: string }) {
    return this.request<Run>(`/api/v1/tasks/${encodeURIComponent(id)}/runs`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    })
  }

  taskPullRequests(id: string) {
    return this.request<ListResponse<TaskPullRequest>>(`/api/v1/tasks/${encodeURIComponent(id)}/pull-requests`)
  }

  /** A run's timeline, as the web draws it. */
  runTimeline(id: string) {
    return this.request<RunTimeline>(`/api/v1/runs/${encodeURIComponent(id)}/timeline`)
  }

  runTranscript(id: string) {
    return this.request<{ items: { kind: string; text: string; tsMs: number; seq: number }[]; runId: string }>(
      `/api/v1/runs/${id}/transcript`,
    )
  }

  approval(id: string) {
    return this.request<Approval>(`/api/v1/approvals/${id}`)
  }

  decideApproval(id: string, decision: 'approved' | 'denied') {
    return this.request<{ status: string }>(`/api/v1/approvals/${id}/decision`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ decision, by: 'mobile' }),
    })
  }

  markNotificationRead(id: string) {
    return this.request<{ status: string }>(`/api/v1/notifications/${id}/read`, { method: 'POST' })
  }

  runDiff(id: string) {
    return this.request<{ runId: string; diff: string; truncated: boolean; detailsClearedAt?: string }>(`/api/v1/runs/${id}/diff`)
  }

  /** Changes the model from the next message on. */
  setSessionModel(id: string, model: string) {
    return this.request<AgentSession>(`/api/v1/sessions/${id}`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ model }),
    })
  }

  createSession(workspaceId: string, title: string, agentId?: string, model?: string) {
    return this.request<AgentSession>('/api/v1/sessions', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ workspaceId, title, mode: 'chat', agentId, model }),
    })
  }

  /** Sessions of one agent, of the assistant (role) or of every other agent (excludeRole). */
  sessions(workspaceId: string, filter: { agentId?: string; role?: string; excludeRole?: string } = {}) {
    // Built by hand: React Native's URLSearchParams lacks set().
    const query = Object.entries({ workspaceId, ...filter })
      .filter(([, value]) => value)
      .map(([key, value]) => `${key}=${encodeURIComponent(value as string)}`)
      .join('&')
    return this.request<{ sessions: AgentSession[] }>(`/api/v1/sessions?${query}`)
  }

  conversations(workspaceId: string) {
    return this.request<{ items: Conversation[] }>(
      `/api/v1/conversations?workspaceId=${encodeURIComponent(workspaceId)}`,
    )
  }

  groups(workspaceId: string) {
    return this.request<{ items: Group[] }>(`/api/v1/groups?workspace=${encodeURIComponent(workspaceId)}`)
  }

  group(id: string) {
    return this.request<{ group: Group; members: GroupMember[] }>(`/api/v1/groups/${encodeURIComponent(id)}`)
  }

  /** Agents serving a workspace; the plane lists the assistant only when asked for by role. */
  agents(workspaceId: string, role?: string) {
    const filter = role ? `&role=${encodeURIComponent(role)}` : ''
    return this.request<{ items: Agent[] }>(`/api/v1/agents?workspace=${encodeURIComponent(workspaceId)}${filter}`)
  }

  runtimeCatalog() {
    return this.request<{ items: RuntimeCatalogEntry[] }>('/api/v1/runtimes')
  }

  /** Every workspace's: a machine's terminals are not one workspace's. */
  terminals() {
    return this.request<{ items: TerminalSession[] }>('/api/v1/terminal-sessions')
  }

  terminal(id: string) {
    return this.request<TerminalSession>(`/api/v1/terminal-sessions/${encodeURIComponent(id)}`)
  }

  createTerminal(workspaceId: string, machineId: string, cwd: string, shell?: string, name?: string) {
    return this.request<TerminalSession>('/api/v1/terminal-sessions', {
      method: 'POST', body: JSON.stringify({ workspaceId, machineId, cwd, shell, name }),
    })
  }

  closeTerminal(id: string) {
    return this.request<unknown>(`/api/v1/terminal-sessions/${encodeURIComponent(id)}/close`, { method: 'POST' })
  }

  machines() {
    return this.request<{ items: Machine[] }>('/api/v1/machines')
  }

  usage(workspaceId: string, days = 30) {
    return this.request<UsageSummary>(`/api/v1/usage?workspace=${encodeURIComponent(workspaceId)}&days=${days}`)
  }

  directories(path: string, machineId: string) {
    return this.request<DirectoryListing>(
      `/api/v1/fs/dirs?machineId=${encodeURIComponent(machineId)}&path=${encodeURIComponent(path)}`,
    )
  }

  history(machineId: string, query: string) {
    return this.request<{ items: HistoryEntry[]; refreshing?: boolean }>(
      `/api/v1/session-history?machineId=${encodeURIComponent(machineId)}&query=${encodeURIComponent(query)}`,
    )
  }

  nativeProcesses(runtimeId: string) {
    return this.request<{ items: NativeProcess[] }>(
      `/api/v1/runtime/processes?runtime=${encodeURIComponent(runtimeId)}`,
    )
  }

  nativeTakeover(conversationId: string, pid: number) {
    return this.request<{ killed: boolean; pid: number }>(
      `/api/v1/conversations/${encodeURIComponent(conversationId)}/native-takeover`,
      {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ pid }),
      },
    )
  }

  localPorts(source: PreviewSource, id: string) {
    return this.request<{ items: LocalPort[] }>(`/api/v1/${source}/${encodeURIComponent(id)}/ports`, undefined, 18000)
  }

  openPreview(source: PreviewSource, id: string, port: number, path: string) {
    return this.request<{ id: string; port: number; listenPort: number; path: string }>(
      `/api/v1/${source}/${encodeURIComponent(id)}/previews`,
      { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ port, path: path.split('#')[0] }) },
      18000,
    )
  }

  directChanges(source: ChangesSource, id: string, file = '') {
    const query = file ? `?file=${encodeURIComponent(file)}` : ''
    return this.request<FolderChanges>(`/api/v1/${source}/${encodeURIComponent(id)}/changes${query}`, undefined, 18000)
  }

  conversationRuntime(id: string) {
    return this.request<ConversationRuntime>(
      `/api/v1/conversations/${encodeURIComponent(id)}/runtime`,
    )
  }

  conversationTranscript(id: string) {
    return this.request<{ items: TranscriptMessage[]; readOnly: boolean; working?: boolean }>(
      `/api/v1/conversations/${encodeURIComponent(id)}/transcript`,
    )
  }

  conversation(id: string) {
    return this.request<{ conversation: Conversation; messages: ConversationMessage[] }>(
      `/api/v1/conversations/${encodeURIComponent(id)}`,
    )
  }

  /** Opens a direct conversation with a runtime on a machine; no agent is involved. */
  openConversation(body: {
    transport?: DirectTransport | 'auto'
    workspaceId: string
    machineId: string
    runtimeId: string
    provider?: string
    title?: string
    cwd?: string
    backendSessionId?: string
  }, isolated = false) {
    return this.request<Conversation>(isolated ? '/api/v1/conversations/worktree' : '/api/v1/conversations', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    }, isolated ? 85000 : LIVE_START_TIMEOUT_MS)
  }

  resumeConversation(id: string) {
    return this.request<Conversation>(`/api/v1/conversations/${encodeURIComponent(id)}/resume`, { method: 'POST' }, LIVE_START_TIMEOUT_MS)
  }

  disconnectConversation(id: string) {
    return this.request<void>(`/api/v1/conversations/${encodeURIComponent(id)}/disconnect`, { method: 'POST' })
  }

  deleteConversation(id: string) {
    return this.request<void>(`/api/v1/conversations/${encodeURIComponent(id)}?hard=1`, { method: 'DELETE' })
  }

  session(id: string) {
    return this.request<{ session: AgentSession; runCount: number }>(`/api/v1/sessions/${id}`)
  }

  sessionMessages(id: string) {
    return this.request<{ messages: SessionMessage[] }>(`/api/v1/sessions/${id}/messages`)
  }

  /** Stops the session's run under way; the session stays open for the next message. */
  stopSession(id: string) {
    return this.request<{ stopped: number }>(`/api/v1/sessions/${id}/stop`, { method: 'POST' })
  }

  createSessionRun(id: string, prompt: string) {
    return this.request<Run>(`/api/v1/sessions/${id}/runs`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ prompt }),
    })
  }

  /** Of every workspace, newest first. */
  notifications(unreadOnly = false) {
    return this.request<{ notifications: Notification[]; nextCursor?: string }>(`/api/v1/notifications?workspaceId=all&limit=200${unreadOnly ? '&unread=1' : ''}`)
  }

  markAllNotificationsRead() {
    return this.request<{ status: string }>('/api/v1/notifications/read-all?workspaceId=all', { method: 'POST' })
  }
}

class SavedClient extends TandemeshClient {
  protected async request<T>(path: string, init?: RequestInit): Promise<T> {
    const kept = init ? undefined : recall<T>(path)
    if (!kept) throw new TandemeshApiError('Not kept on this phone.', 0, 'E_NOT_KEPT')
    return kept.value
  }
}

export interface PairingHost {
  url: string
  kind?: string
  name?: string
}

export function parsePairingLink(url: string): { host?: string; code?: string; hosts?: PairingHost[] } {
  if (!url.startsWith('tandemesh://pair')) return {}
  const query = url.split('?')[1] ?? ''
  const params: Record<string, string> = {}
  for (const part of query.split('&')) {
    const [key, value] = part.split('=')
    if (key && value) params[decodeURIComponent(key)] = decodeURIComponent(value)
  }
  let hosts: PairingHost[] = []
  if (params.hosts) {
    try {
      const parsed = JSON.parse(params.hosts) as unknown
      if (Array.isArray(parsed)) {
        hosts = parsed
          .map((entry) => (typeof entry === 'string' ? { url: entry } : (entry as PairingHost)))
          .filter((entry) => entry && typeof entry.url === 'string' && entry.url.length > 0)
      }
    } catch {
      hosts = params.hosts
        .split('|')
        .map((value) => value.trim())
        .filter(Boolean)
        .map((entry) => ({ url: entry }))
    }
  }
  return {
    host: params.host,
    code: params.code,
    hosts,
  }
}
