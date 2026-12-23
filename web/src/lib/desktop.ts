/** Calls to the desktop shell's own server (not the plane): updates and where the plane runs. */
import type { TailscaleStatus } from './api'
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
