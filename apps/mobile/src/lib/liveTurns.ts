import type { ThreadMessageLike } from '@assistant-ui/react-native'
import type { ChatItem } from '../components/chat/ChatMessage'

/** One entry of a live conversation, as the panel keeps it. */
export type LiveMessage = Omit<ChatItem, 'kind'> & { kind: ChatItem['kind'] | 'turn-start' | 'turn-end'; requestId?: string }

/** What the user said, or everything the agent did until they spoke again. */
export type Turn = { id: string; entries: LiveMessage[]; running: boolean; approval?: string }

// Turn marks, and what a command printed, which history leaves out too.
const hidden = (message: LiveMessage) =>
  message.kind === 'turn-start' || message.kind === 'turn-end' || (message.role === 'system' && message.kind === 'text')

// A waiting request is in the history, without its id, and comes again when the socket opens.
const resent = (before: LiveMessage, message: LiveMessage) =>
  message.kind === 'permission' && before.kind === 'permission' && before.text === message.text &&
  (!before.requestId || before.requestId === message.requestId)

/**
 * Groups entries into turns, as web/src/lib/live-turns.ts does. A turn that did not change stays
 * the same object, so only the one being written converts and renders again.
 */
export function toTurns(messages: LiveMessage[], busy: boolean, approval: string | undefined, before: Turn[]): Turn[] {
  const groups: LiveMessage[][] = []
  let asked: LiveMessage | undefined
  for (const message of messages) {
    if (hidden(message)) continue
    // Agents reuse request ids, so only the latest entry with this one is the open question.
    if (approval && message.requestId === approval) asked = message
    const last = groups[groups.length - 1]
    if (message.role !== 'user' && last && last[0].role !== 'user') {
      if (resent(last[last.length - 1], message)) last.pop()
      last.push(message)
    }
    else groups.push([message])
  }
  return groups.map((entries, index) => {
    const turn: Turn = {
      id: String(entries[0].id),
      entries,
      running: busy && entries[0].role !== 'user' && index === groups.length - 1,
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
  const { id, entries, approval, running } = turn
  if (entries[0].role === 'user') {
    return { id, role: 'user', content: [{ type: 'text', text: entries[0].text }], metadata: { custom: { kind: entries[0].kind } } }
  }
  // A request sent twice is one question; the later entry carries it.
  const asked = approval ? entries.map(entry => entry.requestId).lastIndexOf(approval) : -1
  return {
    id,
    role: 'assistant',
    content: entries.map((entry, index) => toPart(entry, index === asked)),
    status: asked >= 0 ? { type: 'requires-action', reason: 'tool-calls' } : running ? { type: 'running' } : { type: 'complete', reason: 'stop' },
  }
}

function toPart(entry: LiveMessage, asked: boolean): Part {
  const id = String(entry.id)
  if (asked) return { type: 'tool-call', toolCallId: id, toolName: 'permission', argsText: entry.text, approval: { id: entry.requestId ?? id } }
  if (entry.kind === 'thinking') return { type: 'reasoning', text: entry.text }
  if (entry.kind === 'tool' || (entry.kind === 'activity' && !/"kind":"plan"/.test(entry.text))) {
    return { type: 'tool-call', toolCallId: id, toolName: entry.kind, argsText: entry.text, result: '' }
  }
  if (entry.kind === 'text' && entry.role === 'assistant') return { type: 'text', text: entry.text }
  return { type: `data-${entry.kind}`, data: entry }
}

/** Whether the agent only repeats the prompt it was just sent from here. */
export function echoes(messages: LiveMessage[], text: string) {
  const last = messages.filter(message => message.kind !== 'turn-start').at(-1)
  return last?.role === 'user' && last.text.trim() === text.trim()
}

/**
 * Adds what is new in a session's record to what is shown. The record holds the last messages
 * only, so each new one pushes an old one out: naming them by position would rename every row,
 * and dropping rows above moves the ones being read.
 */
export function mergeTranscript(shown: LiveMessage[], items: { role: string; text: string; at?: string }[]): LiveMessage[] {
  const seen = new Map<string, number>()
  const next = items.map(({ role, text, at }): LiveMessage => {
    const key = `history-${at ?? ''}-${role}-${at ? '' : text.slice(0, 80)}`
    const count = seen.get(key) ?? 0
    seen.set(key, count + 1)
    return { id: `${key}-${count}`, role: role === 'user' ? 'user' : 'assistant', kind: 'text', text }
  })
  const last = shown.at(-1)
  const from = last ? next.findIndex(message => message.id === last.id) : -1
  if (from < 0) return next
  return from === next.length - 1 ? shown : [...shown, ...next.slice(from + 1)]
}

/** Joins the chunks a streamed reply is stored in. */
export function joinChunks(messages: LiveMessage[]): LiveMessage[] {
  const out: LiveMessage[] = []
  for (const message of messages) {
    const last = out[out.length - 1]
    if (last?.role === 'assistant' && message.role === 'assistant' && last.kind === message.kind && (message.kind === 'text' || message.kind === 'thinking')) {
      out[out.length - 1] = { ...last, text: last.text + message.text }
    } else out.push(message)
  }
  return out
}
