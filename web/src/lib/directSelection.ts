import type { DirectTransport } from './api'

export type DirectMode = 'terminal' | DirectTransport

/**
 * The ways to start a runtime, the one to use first: its own CLI in a terminal, then the
 * chats. A ready runtime without transports comes from an older plane, which picks the
 * chat's protocol itself, so there is nothing to choose.
 */
export function directModes(runtime: { status: string; directTransports?: DirectTransport[] } | undefined, terminal: boolean, requested?: DirectMode) {
  const transports = runtime?.directTransports ?? []
  const modes: DirectMode[] = [...(terminal && (transports.length || runtime?.status !== 'ready') ? ['terminal' as const] : []), ...transports]
  return { modes, mode: requested && modes.includes(requested) ? requested : modes[0] }
}
