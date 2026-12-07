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

export interface Task {
  id: string
  title: string
  status: string
  assigneeAgentId?: string
  updatedAt: string
}

export interface AgentSession {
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
  updatedAt: string
}

export interface Agent {
  id: string
  name: string
  backend: string
  machineId?: string
  workspaceId: string
}

export interface RuntimeInfo {
  id: string
  name: string
  status: string
  version?: string
  launcher?: string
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
}

export interface HistoryEntry {
  id: string
  agent: string
  title: string
  cwd: string
  preview: string
  updatedAt: string
}

export interface FileEntry {
  name: string
  path: string
  rel: string
}

export interface Machine {
  id: string
  name: string
  status: string
  runtimeDetails?: RuntimeInfo[]
}

export interface Conversation {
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
  ts: number
}

export interface TaskComment {
  id: string
  taskId: string
  author: string
  body: string
  createdAt: string
}

export interface Run {
  id: string
  status: string
  agentId?: string
  prompt?: string
  errorMessage?: string
  createdAt: string
}

interface PairingResponse {
  token: string
  device: MobileDevice
  user: string
}

interface ListResponse<T> {
  items: T[]
}

function normalizeBaseUrl(value: string) {
  return value.trim().replace(/\/+$/, '')
}

export async function exchangePairing(
  baseUrl: string,
  code: string,
  deviceName: string,
  platform: string,
): Promise<PairingResponse> {
  let response: Response
  try {
    response = await fetch(`${normalizeBaseUrl(baseUrl)}/api/v1/mobile/pairings/exchange`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ code, deviceName, platform }),
    })
  } catch {
    throw new TandemeshApiError('Cannot reach the desktop app.', 0, 'E_NETWORK')
  }
  if (!response.ok) {
    const raw = await response.text()
    const parsed = apiErrorMessage(raw, response.status)
    throw new TandemeshApiError(parsed.message, response.status, parsed.code)
  }
  return (await response.json()) as PairingResponse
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

export class TandemeshClient {
  constructor(
    private readonly baseUrl: string,
    private readonly token: string,
  ) {}

  private async request<T>(path: string, init?: RequestInit): Promise<T> {
    const headers = new Headers(init?.headers)
    headers.set('Authorization', `Bearer ${this.token}`)
    let response: Response
    try {
      response = await fetch(`${normalizeBaseUrl(this.baseUrl)}${path}`, { ...init, headers })
    } catch {
      throw new TandemeshApiError('Cannot reach the desktop app.', 0, 'E_NETWORK')
    }
    if (!response.ok) {
      const raw = await response.text()
      const parsed = apiErrorMessage(raw, response.status)
      throw new TandemeshApiError(parsed.message, response.status, parsed.code)
    }
    if (response.status === 204) return undefined as T
    return (await response.json()) as T
  }

  workspaces() {
    return this.request<ListResponse<Workspace>>('/api/v1/workspaces')
  }

  liveHosts() {
    return this.request<ListResponse<LiveHost>>('/api/v1/live/hosts')
  }

  tasks(workspaceId: string, status?: string) {
    const query = `workspace=${encodeURIComponent(workspaceId)}${status ? `&status=${encodeURIComponent(status)}` : ''}`
    return this.request<ListResponse<Task>>(`/api/v1/tasks?${query}`)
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

  approvals(workspaceId: string) {
    return this.request<ListResponse<{ id: string; runId: string; tool: string; risk: string; status: string }>>(
      `/api/v1/approvals?workspace=${encodeURIComponent(workspaceId)}`,
    )
  }

  /** Items waiting on the signed-in person, across their workspaces. */
  attention() {
    return this.request<ListResponse<{ reason: string; ref: string; title: string; runId?: string; sessionId?: string }>>(
      '/api/v1/attention?workspace=all&mine=1',
    )
  }

  run(id: string) {
    return this.request<Run>(`/api/v1/runs/${id}`)
  }

  runTranscript(id: string) {
    return this.request<{ items: { kind: string; text: string; tsMs: number; seq: number }[]; runId: string }>(
      `/api/v1/runs/${id}/transcript`,
    )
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
    return this.request<{ runId: string; diff: string; truncated: boolean }>(`/api/v1/runs/${id}/diff`)
  }

  createSession(workspaceId: string, title: string) {
    return this.request<AgentSession>('/api/v1/sessions', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ workspaceId, title, mode: 'chat' }),
    })
  }

  sessions(workspaceId: string) {
    return this.request<{ sessions: AgentSession[] }>(
      `/api/v1/sessions?workspaceId=${encodeURIComponent(workspaceId)}`,
    )
  }

  conversations(workspaceId: string) {
    return this.request<{ items: Conversation[] }>(
      `/api/v1/conversations?workspaceId=${encodeURIComponent(workspaceId)}`,
    )
  }

  agents(workspaceId: string) {
    return this.request<{ items: Agent[] }>(`/api/v1/agents?workspace=${encodeURIComponent(workspaceId)}`)
  }

  machines() {
    return this.request<{ items: Machine[] }>('/api/v1/machines')
  }

  directories(path: string) {
    return this.request<DirectoryListing>(`/api/v1/fs/dirs?path=${encodeURIComponent(path)}`)
  }

  history(query: string) {
    return this.request<{ items: HistoryEntry[] }>(
      `/api/v1/session-history?query=${encodeURIComponent(query)}`,
    )
  }

  files(path: string, query: string) {
    return this.request<{ items: FileEntry[] }>(
      `/api/v1/fs/files?path=${encodeURIComponent(path)}&query=${encodeURIComponent(query)}`,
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

  conversationRuntime(id: string) {
    return this.request<ConversationRuntime>(
      `/api/v1/conversations/${encodeURIComponent(id)}/runtime`,
    )
  }

  conversationTranscript(id: string) {
    return this.request<{ items: TranscriptMessage[]; readOnly: boolean }>(
      `/api/v1/conversations/${encodeURIComponent(id)}/transcript`,
    )
  }

  conversation(id: string) {
    return this.request<{ conversation: Conversation; messages: ConversationMessage[] }>(
      `/api/v1/conversations/${encodeURIComponent(id)}`,
    )
  }

  createConversation(
    agentId: string,
    body: { workspaceId: string; machineId?: string; runtimeId?: string; title?: string; provider?: string; cwd?: string; backendSessionId?: string },
  ) {
    return this.request<Conversation>(`/api/v1/agents/${encodeURIComponent(agentId)}/conversations`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    })
  }

  resumeConversation(id: string) {
    return this.request<Conversation>(`/api/v1/conversations/${encodeURIComponent(id)}/resume`, { method: 'POST' })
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

  createSessionRun(id: string, prompt: string) {
    return this.request<Run>(`/api/v1/sessions/${id}/runs`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ prompt }),
    })
  }

  notifications(workspaceId: string, unreadOnly = false) {
    return this.request<{ notifications: { id: string; title: string; body?: string; readAt?: string }[]; nextCursor?: string }>(
      `/api/v1/notifications?workspaceId=${encodeURIComponent(workspaceId)}${unreadOnly ? '&unread=1&limit=100' : ''}`,
    )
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
        .map((url) => ({ url }))
    }
  }
  return {
    host: params.host,
    code: params.code,
    hosts,
  }
}
