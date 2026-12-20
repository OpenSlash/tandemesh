const states = ['pending', 'started', 'completed', 'failed', 'returned', 'unknown'] as const
type State = typeof states[number]
export type Activity = {
  id: string
  revision: number
  source: 'native' | 'codex' | 'acp'
} & (
  | { kind: 'plan'; steps?: { text: string; status: State }[] }
  | { kind: 'tool' | 'test'; title: string; status: State; exitCode?: number }
)

// History and the live socket can deliver the same snapshot in either order.
export function readActivity(text: string): Activity | null {
  try {
    const value = JSON.parse(text) as Activity
    if (!value || typeof value.id !== 'string' || !value.id || !Number.isSafeInteger(value.revision) || value.revision < 1 ||
        !['native', 'codex', 'acp'].includes(value.source)) return null
    if (value.kind === 'plan') {
      if (value.steps === undefined) return value
      return Array.isArray(value.steps) && value.steps.length <= 64 && value.steps.every(step =>
        typeof step?.text === 'string' && states.includes(step.status)) ? value : null
    }
    return (value.kind === 'tool' || value.kind === 'test') && typeof value.title === 'string' && states.includes(value.status) &&
      (value.exitCode === undefined || Number.isInteger(value.exitCode)) ? value : null
  } catch {
    return null
  }
}

export function mergeActivity<T extends { kind: string; text: string }>(messages: T[], incoming: T): T[] {
  const next = readActivity(incoming.text)
  if (!next) return messages
  for (let i = messages.length - 1; i >= 0; i--) {
    if (messages[i].kind !== 'activity') continue
    const current = readActivity(messages[i].text)
    if (current?.id !== next.id) continue
    if (current.revision >= next.revision) return messages
    const updated = messages.slice()
    updated[i] = { ...messages[i], text: incoming.text }
    return updated
  }
  return [...messages, incoming]
}
