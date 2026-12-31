import type { ThreadMessageLike } from '@assistant-ui/react'
import type { ChatMessage } from '../components/live-session-chat'

/** What the user said, or everything the agent did until they spoke again. */
export type Turn = { id: string; entries: ChatMessage[]; running: boolean; approval?: string }

// A waiting request is in the history, without its id, and comes again when the socket opens.
const resent = (before: ChatMessage, message: ChatMessage) =>
  message.kind === 'permission' && before.kind === 'permission' && before.text === message.text &&
  (!before.requestId || before.requestId === message.requestId)

/**
 * Groups entries into turns. A turn that did not change stays the same object, so only the one
 * being written converts and renders again.
 */
export function toTurns(messages: ChatMessage[], busy: boolean, approval: string | undefined, before: Turn[]): Turn[] {
  const groups: ChatMessage[][] = []
  for (const message of messages) {
    if (message.kind === 'turn-start' || message.kind === 'turn-end') continue
    const last = groups.at(-1)
    if (message.role !== 'user' && last && last[0].role !== 'user') {
      if (resent(last[last.length - 1], message)) last.pop()
      last.push(message)
    }
    else groups.push([message])
  }
  // Agents reuse request ids, so only the latest entry with this one is the open question.
  const asked = approval ? messages.findLast((message) => message.requestId === approval) : undefined
  return groups.map((entries, index) => {
    const agent = entries[0].role !== 'user'
    const turn: Turn = {
      id: String(entries[0].id),
      entries,
      running: busy && agent && index === groups.length - 1,
      approval: asked && entries.includes(asked) ? approval : undefined,
    }
    const old = before[index]
    const same = old && old.id === turn.id && old.running === turn.running && old.approval === turn.approval &&
      old.entries.length === entries.length && old.entries.every((entry, i) => entry === entries[i])
    return same ? old : turn
  })
}

type Part = Exclude<ThreadMessageLike['content'], string>[number]

export function toThreadMessage(turn: Turn): ThreadMessageLike {
  const first = turn.entries[0]
  if (first.role === 'user') {
    return { id: turn.id, role: 'user', content: [{ type: 'text', text: first.text }], metadata: { custom: { command: first.kind === 'command', key: first.key } } }
  }
  // A request sent twice is one question; the later entry carries it.
  const asked = turn.approval ? turn.entries.findLastIndex((entry) => entry.requestId === turn.approval) : -1
  return {
    id: turn.id,
    role: 'assistant',
    content: turn.entries.map((entry, index) => toPart(entry, index === asked)),
    status: asked >= 0 ? { type: 'requires-action', reason: 'tool-calls' } : turn.running ? { type: 'running' } : { type: 'complete', reason: 'stop' },
  }
}

function toPart(entry: ChatMessage, asked: boolean): Part {
  const id = String(entry.id)
  if (entry.role === 'permission') {
    return asked
      ? { type: 'tool-call', toolCallId: id, toolName: 'permission', argsText: entry.text, approval: { id: entry.requestId ?? id } }
      : { type: 'data-permission', data: entry }
  }
  if (entry.kind === 'thinking') return { type: 'reasoning', text: entry.text }
  if (entry.kind === 'tool' || (entry.kind === 'activity' && !/"kind":"plan"/.test(entry.text))) {
    return { type: 'tool-call', toolCallId: id, toolName: entry.kind, argsText: entry.text, result: entry.result ?? '' }
  }
  if (entry.role === 'system' || ['activity', 'plan', 'error'].includes(entry.kind)) return { type: `data-${entry.kind}`, data: entry }
  return { type: 'text', text: entry.text }
}
