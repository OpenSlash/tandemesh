/** Calls to the desktop shell's own server (not the plane): updates and where the plane runs. */

import { apiErrorFrom, networkError } from './errors'

export interface DesktopUpdate {
  version: string
  /** False for dev builds and platforms without self-update. */
  supported: boolean
  available?: string
  notes?: string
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
}

export interface DesktopPlaneInput {
  mode: 'local' | 'remote'
  url?: string
  /** Admin password of a public plane, or the access token of a LAN one. */
  credential?: string
  /** Copy the local plane's setup (and history) to the remote first. */
  migrate?: boolean
  history?: boolean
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
  checkUpdate: () => desktopRequest<DesktopUpdate>('/desktop/update'),
  installUpdate: () => desktopRequest<{ version: string }>('/desktop/update/install', { method: 'POST' }),
  /** Opens the native folder chooser; an empty path means cancelled. */
  pickDirectory: (body: { title?: string; current?: string }) =>
    desktopRequest<{ path: string }>('/desktop/pick-directory', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    }),
  /** Opens the macOS pane that lets the app read protected folders. */
  openPrivacySettings: () => desktopRequest<{ opened: boolean }>('/desktop/privacy-settings', { method: 'POST' }),
}
