import { PROBE_TIMEOUT_MS, TandemeshApiError, TandemeshClient, normalizeBaseUrl, type Workspace } from './api'
import { prepareTailnet, tailnetMayRoute } from './tailnet'

export interface Connected {
  host: string
  workspaces: Workspace[]
}

export function isUnauthorized(error: unknown): boolean {
  return error instanceof TandemeshApiError && (error.status === 401 || error.status === 403)
}

// Network failures say the least about why nothing answered, so any other error wins.
function moreTelling(current: unknown, next: unknown): unknown {
  if (current === undefined) return next
  if (isUnauthorized(current)) return current
  if (isUnauthorized(next)) return next
  const currentIsNetwork = current instanceof TandemeshApiError && current.code === 'E_NETWORK'
  return currentIsNetwork ? next : current
}

// Probes every address at once and settles on the first one that answers: the phone may be
// on the LAN, a VPN or neither, and trying them in turn costs a full timeout per dead address.
export async function connect(hosts: string[], token: string): Promise<Connected> {
  const candidates = [...new Set(hosts.map(normalizeBaseUrl).filter(Boolean))]
  if (candidates.length === 0) {
    throw new TandemeshApiError('No address to connect to.', 0, 'E_NETWORK')
  }
  // Tailnet addresses go through the built-in node when it runs. Only then is
  // there anything to wait for before probing.
  if (tailnetMayRoute(candidates)) await prepareTailnet(candidates)
  return new Promise((resolve, reject) => {
    let pending = candidates.length
    let settled = false
    let failure: unknown
    for (const host of candidates) {
      new TandemeshClient(host, token)
        .workspaces(PROBE_TIMEOUT_MS)
        .then((result) => {
          if (settled) return
          settled = true
          resolve({ host, workspaces: result.items ?? [] })
        })
        .catch((error: unknown) => {
          failure = moreTelling(failure, error)
          pending -= 1
          if (pending === 0 && !settled) reject(failure)
        })
    }
  })
}
