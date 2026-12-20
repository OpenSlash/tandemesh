import type { DirectTransport, HistoryEntry, Machine } from './api'

export const directRuntimes = (machine?: Machine) =>
  (machine?.runtimeDetails ?? []).filter((runtime) => runtime.directTransports?.length || runtime.status === 'ready')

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

// Pin Auto to its visible preview. A legacy machine without a preview still
// delegates selection to the plane by omitting the field.
export function directSelection(protocols: DirectTransport[], requested: DirectTransport | 'auto') {
  const mode = requested !== 'auto' && protocols.includes(requested) ? requested : 'auto'
  return { mode, resolved: mode === 'auto' ? protocols[0] : mode } as const
}
