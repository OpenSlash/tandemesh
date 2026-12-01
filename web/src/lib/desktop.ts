/** Calls to the desktop shell's own server (not the plane), for updates. */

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

export const desktopApi = {
  checkUpdate: () => desktopRequest<DesktopUpdate>('/desktop/update'),
  installUpdate: () => desktopRequest<{ version: string }>('/desktop/update/install', { method: 'POST' }),
  /** Opens the native folder chooser; an empty path means cancelled. */
  pickDirectory: (body: { title?: string; current?: string }) =>
    desktopRequest<{ path: string }>('/desktop/pick-directory', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    }),
}
