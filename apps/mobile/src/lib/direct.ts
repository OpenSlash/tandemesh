import type { DirectTransport, HistoryEntry, Machine } from './api'

/** The runtimes that start as a chat, or in a terminal when their CLI is among `programs`. */
export const directRuntimes = (machine?: Machine, programs: { id: string }[] = []) =>
  (machine?.runtimeDetails ?? []).filter((runtime) =>
    runtime.directTransports?.length || runtime.status === 'ready' || programs.some(({ id }) => id === runtime.id))

// A server without scoped history may return local entries. Never import them.
export function matchingHistory(items: HistoryEntry[], machineId: string, cwd: string, runtime: string) {
  const normalize = (path: string) => /^[A-Za-z]:[\\/]/.test(path)
    ? path.replace(/\\/g, '/').replace(/\/$/, '').toLowerCase()
    : path.replace(/\/$/, '')
  const target = normalize(cwd)
  // History names DSH sessions after the CLI; the runtime is deepseek.
  const agent = (name?: string) => name === 'dsh' ? 'deepseek' : name
  return items.filter((item) => item.machineId === machineId && agent(item.agent) === runtime &&
    item.cwd && normalize(item.cwd) === target)
}

export function completionRequest(input: string, id: string) {
  const command = input.match(/^[/\\／＼⁄∕]([^\s/]*)$/)
  if (command) return { type: 'list-commands', payload: { query: command[1], request_id: id } }
  const file = input.match(/[@＠]([^\s@＠]*)$/)
  if (file) return { type: 'list-dir', payload: { query: file[1], request_id: id, recursive: true, limit: 12 } }
  return null
}

export function completionValues(type: string, payload?: Record<string, unknown>): string[] {
  const commands = type === 'list-commands-response'
  const items = commands ? payload?.commands : payload?.entries
  if (!Array.isArray(items)) return []
  const values: string[] = []
  for (const item of items) {
    const name: unknown = commands ? item?.name : item?.display_path || item?.name
    if (typeof name !== 'string' || !name) continue
    values.push(commands ? `/${name.replace(/^\//, '')}` : `@${name}`)
  }
  return [...new Set(values)]
}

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
