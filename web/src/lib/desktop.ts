/** Calls to the desktop shell's own server (not the plane): updates and where the plane runs. */
import type { List, RunStatus, TailscaleStatus } from './api'
import { apiErrorFrom, networkError } from './errors'

export interface DesktopUpdate {
  version: string
  /** False for dev builds and platforms without self-update. */
  supported: boolean
  available?: string
  notes?: string
}

/** The update under way, or the one that failed last. */
export interface DesktopUpdateProgress {
  /** Empty until an update starts. */
  phase: '' | 'downloading' | 'installing' | 'restarting' | 'failed'
  version?: string
  received: number
  /** 0 when the size is not known. */
  total: number
  elapsedMs: number
  error?: string
}

async function desktopRequest<T>(path: string, init?: RequestInit): Promise<T> {
  let response: Response
  try {
    response = await fetch(path, {
      ...init,
      // The shell rejects requests without this header, so other sites cannot
      // trigger an install through the local server.
      headers: { 'X-Tandemesh-Desktop': '1', ...init?.headers },
    })
  } catch (cause) {
    throw networkError(cause)
  }
  if (!response.ok) throw apiErrorFrom(response.status, await response.text().catch(() => ''))
  if (response.status === 204) return undefined as T
  return (await response.json()) as T
}

export interface DesktopPlane {
  /** False until the user chooses where the plane runs (first launch). */
  configured: boolean
  /** False when the environment pins the plane. */
  switchable: boolean
  mode: 'local' | 'remote'
  url?: string
  auth?: 'bearer' | 'basic' | 'none'
  /** Whether this computer's agentd is registered with the plane. */
  agentd: boolean
  agentdError?: string
  /** The local plane's access token, for another desktop on the LAN. */
  accessToken?: string
  /** The local plane's own address, for AI tools on this computer. */
  localUrl?: string
  /** The name this computer's agentd registers under. */
  hostname?: string
  /** The local plane's embedded Tailscale node. */
  tailscale?: DesktopTailscale
  /** Whether a remote plane is reached through this desktop's own node. */
  remoteTailscale?: DesktopTailscale
  remoteTailnet?: TailscaleStatus
  /** What a node of this computer is called unless renamed. */
  tailnetName?: string
}

export interface DesktopTailscale {
  enabled: boolean
  /** Headscale or another control server; empty means Tailscale's. */
  controlUrl?: string
  /** The node's name on the tailnet; empty means tandemesh-<host>. */
  hostname?: string
  /** Opens the webhook paths to the internet through Tailscale Funnel. */
  funnel?: boolean
  /** Lets invited guests in from the internet the same way. */
  funnelGuests?: boolean
}

export interface DesktopPlaneInput {
  mode: 'local' | 'remote'
  url?: string
  /** Admin password of a public plane, or the access token of a LAN one. */
  credential?: string
  /** Copy the local plane's setup (and history) to the remote first. */
  migrate?: boolean
  history?: boolean
  /** Reach the remote plane through this desktop's own Tailscale node. */
  tailscale?: boolean
}

const jsonBody = (body: unknown) => ({
  headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify(body),
})

/** What the desktop app tells through the system while its window is not in front. */
export interface DesktopAlerts {
  enabled: boolean
  sound: boolean
  /** Also when work finished and waits on nobody. */
  done: boolean
  /** Show what an alert is about, even on a locked screen. */
  titles: boolean
}

export type TerminalsOnQuit = 'ask' | 'keep' | 'end'

export const desktopApi = {
  plane: () => desktopRequest<DesktopPlane>('/desktop/plane'),
  testPlane: (body: DesktopPlaneInput) =>
    desktopRequest<{ version: string; auth: string }>('/desktop/plane/test', { method: 'POST', ...jsonBody(body) }),
  setPlane: (body: DesktopPlaneInput) =>
    desktopRequest<DesktopPlane>('/desktop/plane', { method: 'PUT', ...jsonBody(body) }),
  /** Restarts the local plane with the embedded Tailscale node on or off. */
  setTailscale: (body: DesktopTailscale) =>
    desktopRequest<DesktopPlane>('/desktop/plane/tailscale', { method: 'PUT', ...jsonBody(body) }),
  /** Starts or stops this desktop's own node for reaching a remote plane. */
  setRemoteTailscale: (body: DesktopTailscale) =>
    desktopRequest<DesktopPlane>('/desktop/plane/remote-tailscale', { method: 'PUT', ...jsonBody(body) }),
  /** Signs this desktop's node out; its status then has a new login URL. */
  logoutRemoteTailscale: () => desktopRequest<DesktopPlane>('/desktop/plane/remote-tailscale/logout', { method: 'POST' }),
  checkUpdate: () => desktopRequest<DesktopUpdate>('/desktop/update'),
  updateProgress: () => desktopRequest<DesktopUpdateProgress>('/desktop/update/progress'),
  /** Starts the update in the background; see updateProgress. */
  installUpdate: () => desktopRequest<{ version: string }>('/desktop/update/install', { method: 'POST' }),
  /** Opens the native folder chooser; an empty path means cancelled. */
  pickDirectory: (body: { title?: string; current?: string }) =>
    desktopRequest<{ path: string }>('/desktop/pick-directory', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    }),
  /** Opens the native file chooser; no paths means cancelled. */
  pickFiles: (body: { title?: string; current?: string }) =>
    desktopRequest<{ paths: string[] }>('/desktop/pick-files', { method: 'POST', ...jsonBody(body) }),
  openUrl: (url: string) => desktopRequest<{ opened: boolean }>('/desktop/open-url', { method: 'POST', ...jsonBody({ url }) }),
  /** Opens the macOS pane that lets the app read protected folders. */
  openPrivacySettings: () => desktopRequest<{ opened: boolean }>('/desktop/privacy-settings', { method: 'POST' }),
  /** Whether the app starts at login. */
  autostart: () => desktopRequest<{ enabled: boolean }>('/desktop/autostart'),
  setAutostart: (enabled: boolean) =>
    desktopRequest<{ enabled: boolean }>('/desktop/autostart', { method: 'PUT', ...jsonBody({ enabled }) }),
  alerts: () => desktopRequest<DesktopAlerts & { permission: 'allowed' | 'denied' | 'unavailable' }>('/desktop/alerts'),
  setAlerts: ({ enabled, sound, done, titles }: DesktopAlerts) =>
    desktopRequest<DesktopAlerts & { permission: 'allowed' | 'denied' | 'unavailable' }>('/desktop/alerts', {
      method: 'PUT',
      ...jsonBody({ enabled, sound, done, titles }),
    }),
  /** What quitting the app does with programs running in this computer's terminals. */
  terminalsOnQuit: () => desktopRequest<{ mode: TerminalsOnQuit }>('/desktop/terminals-on-quit'),
  setTerminalsOnQuit: (mode: TerminalsOnQuit) =>
    desktopRequest<{ mode: TerminalsOnQuit }>('/desktop/terminals-on-quit', { method: 'PUT', ...jsonBody({ mode }) }),
  /** Shows the app's log folder in the file manager. */
  openLogs: () => desktopRequest<{ opened: boolean }>('/desktop/open-logs', { method: 'POST' }),
  /** Has the tray and the shell's dialogs speak the panel's language. */
  setLanguage: (lang: string) => desktopRequest<{ lang: string }>('/desktop/language', { method: 'POST', ...jsonBody({ lang }) }),
}

/**
 * Starts a sign-in or install flow. The desktop app opens it in the system
 * browser, where the person is already signed in to the platform; the flow
 * then ends on a page asking them to return to the app. Resolves true when
 * the flow went to the system browser and this page stays open.
 */
export async function openFlow(path: string): Promise<boolean> {
  if (!(window as unknown as { wails?: unknown }).wails) {
    window.location.href = path
    return false
  }
  const url = new URL(path, window.location.origin)
  url.searchParams.set('external', '1')
  try {
    await desktopApi.openUrl(url.toString())
    return true
  } catch {
    window.location.href = path
    return false
  }
}

/**
 * The desktop window does not follow links that open a new tab, so in the
 * app those go to the system browser instead; same-window links inside the
 * console are left to the router. The check runs per click: on macOS the
 * shell injects window.wails only once the page has loaded, after this
 * module may already have run.
 */
export function openExternalLinksInBrowser() {
  document.addEventListener('click', (event) => {
    if (!(window as unknown as { wails?: unknown }).wails) return
    if (event.defaultPrevented || event.button !== 0) return
    const link = (event.target as Element | null)?.closest?.('a[href]') as HTMLAnchorElement | null
    if (!link) return
    const url = new URL(link.href, window.location.href)
    const external = url.origin !== window.location.origin
    if (!(url.protocol === 'https:' || url.protocol === 'http:') || (!external && link.target !== '_blank')) return
    event.preventDefault()
    void desktopApi.openUrl(url.toString())
  })
}

/** A workspace on someone else's plane that this computer joined. */
export interface SharedWorkspace {
  id: string
  plane: string
  workspaceName: string
  role: string
  expiresAt: string
}

/** What a guest sees of a task and of the runs that worked on it. */
export interface SharedTask {
  id: string
  provider: string
  instanceName?: string
  workId: string
  url?: string
  title: string
  body: string
  labels: string[]
  author?: string
  status: string
  runCount: number
  activeRuns: number
  commentCount: number
  createdAt: string
  updatedAt: string
}

export interface SharedRun {
  id: string
  agentName?: string
  status: RunStatus
  model?: string
  errorCode?: string
  /** This guest started it, and may stop it. */
  mine?: boolean
  createdAt: string
}

/** A guest's own conversation with one of the owner's agents. */
export interface SharedChat {
  id: string
  title: string
  agentName?: string
  /** Absent when the agent is idle or has stopped; waiting is for the owner's approval. */
  state?: 'starting' | 'working' | 'waiting'
  /** It cannot go on. */
  closed?: boolean
  updatedAt: string
}

const sharedRead = <T>(id: string, path: string) => desktopRequest<T>(`/desktop/shared/${encodeURIComponent(id)}/api/${path}`)
const seg = encodeURIComponent
const sharedDo = <T>(id: string, path: string, body: object = {}) =>
  desktopRequest<T>(`/desktop/shared/${seg(id)}/api/${path}`, { method: 'POST', ...jsonBody(body) })

/** Workspaces others share, read through the desktop, which holds the credentials. */
export const sharedApi = {
  list: () => desktopRequest<List<SharedWorkspace>>('/desktop/shared'),
  preview: (link: string) =>
    desktopRequest<Pick<SharedWorkspace, 'workspaceName' | 'role' | 'expiresAt'> & { name: string }>('/desktop/shared/preview', { method: 'POST', ...jsonBody({ link }) }),
  join: (link: string) => desktopRequest<SharedWorkspace>('/desktop/shared', { method: 'POST', ...jsonBody({ link }) }),
  leave: (id: string) => desktopRequest<void>(`/desktop/shared/${seg(id)}`, { method: 'DELETE' }),
  tasks: (id: string, cursor?: string) => sharedRead<List<SharedTask>>(id, `tasks?limit=50${cursor ? `&cursor=${seg(cursor)}` : ''}`),
  task: (id: string, task: string) => sharedRead<{ task: SharedTask; runs: SharedRun[] }>(id, `tasks/${seg(task)}`),
  comments: (id: string, task: string) =>
    sharedRead<List<{ id: string; author: string; body: string; createdAt: string }>>(id, `tasks/${seg(task)}/comments`),
  transcript: (id: string, run: string) =>
    sharedRead<{ items: { kind: string; text: string; toolCallId?: string; tsMs: number; seq: number }[] }>(id, `runs/${seg(run)}/transcript?limit=500`),
  /** folder: a session can start without a task. Absent from an older plane. */
  agents: (id: string) => sharedRead<List<{ id: string; name: string }> & { folder?: boolean }>(id, 'agents'),
  start: (id: string, task: string, body: { agentId: string; prompt: string }) => sharedDo<{ id: string }>(id, `tasks/${seg(task)}/runs`, body),
  stop: (id: string, run: string) => sharedDo<void>(id, `runs/${seg(run)}/cancel`),
  chats: (id: string) => sharedRead<List<SharedChat>>(id, 'conversations'),
  chat: (id: string, chat: string) =>
    sharedRead<{ conversation: SharedChat; messages: { id: string; role: string; kind: string; turnId?: string; text: string; tsMs: number }[] }>(id, `conversations/${seg(chat)}`),
  openChat: (id: string, task: string, body: { agentId: string; text: string }) => sharedDo<{ id: string }>(id, `tasks/${seg(task)}/conversations`, body),
  openSession: (id: string, body: { agentId: string; text: string }) => sharedDo<{ id: string }>(id, 'conversations', body),
  say: (id: string, chat: string, text: string) => sharedDo<void>(id, `conversations/${seg(chat)}/messages`, { text }),
  stopChat: (id: string, chat: string) => sharedDo<void>(id, `conversations/${seg(chat)}/stop`),
  diff: (id: string, run: string) => sharedRead<{ diff: string; truncated: boolean }>(id, `runs/${seg(run)}/diff`),
}
