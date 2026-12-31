import type { SessionMessage } from './api'
import type { ChatMessage } from '../components/live-session-chat'

/** How a tool ended and what it printed. */
export type ToolOutcome = { status: string; output: string }

export type PlanStep = { text: string; status: 'pending' | 'started' | 'completed' }

// Streamed pieces of one reply or thought, merged into one entry.
const STREAMED = new Set(['message.chunk', 'thought'])

// A thread row keeps its id while older pages load above it, so an open edit
// stays on its message: ids follow the stored message, not its position.
const rowIds = new WeakMap<SessionMessage, number>()
let lastRowId = 0
const rowId = (m: SessionMessage) => {
  let id = rowIds.get(m)
  if (id === undefined) rowIds.set(m, (id = ++lastRowId))
  return id
}

const KINDS = new Set<ChatMessage['kind']>(['text', 'thinking', 'activity', 'tool', 'command', 'permission', 'plan', 'error'])

/**
 * A session's stored messages as the shared thread reads them: streamed
 * pieces joined, each run's plan brought up to date in place, and every
 * result put on the tool call it answers.
 */
export function sessionChat(messages: SessionMessage[]): ChatMessage[] {
  const out: (ChatMessage & { runId: string })[] = []
  const seen = new Set<string>()
  const calls = new Map<string, ChatMessage>()
  const plans = new Map<string, ChatMessage>()
  messages.forEach((m) => {
    if (m.id && seen.has(m.id)) return
    if (m.id) seen.add(m.id)
    const previous = out[out.length - 1]
    const kind = (m.kind === 'thought' ? 'thinking' : STREAMED.has(m.kind) || m.kind.startsWith('message') ? 'text' : m.kind) as ChatMessage['kind']
    const role = (m.kind === 'permission' ? 'permission' : ['user', 'assistant'].includes(m.role) ? m.role : 'system') as ChatMessage['role']
    if (STREAMED.has(m.kind) && previous && previous.runId === m.runId && previous.kind === kind && previous.role === role) {
      previous.text += m.text
      return
    }
    const callKey = m.toolCallId ? `${m.runId}/${m.toolCallId}` : ''
    if (m.kind === 'result') {
      const outcome = readOutcome(m.text)
      // Messages from before calls had ids: a result follows its call.
      const call = callKey ? calls.get(callKey) : previous?.kind === 'tool' && previous.runId === m.runId ? previous : undefined
      if (call) {
        // An update carries only what changed since the one before.
        call.result = { status: outcome.status || call.result?.status || '', output: outcome.output || call.result?.output || '' }
        return
      }
      // That some call or other ended well says nothing on its own.
      if (outcome.status === 'completed' && !outcome.output.trim()) return
    }
    // A shared session does not say which run a message is from.
    if (m.kind === 'plan' && m.runId) {
      const plan = plans.get(m.runId)
      if (plan) {
        plan.text = m.text
        return
      }
    }
    // The run's own state shows in the header; other notes (a stop, a worktree tidied away) stay in line.
    if (m.kind === 'status') return
    const entry = { id: rowId(m), key: m.id, runId: m.runId, role, kind: KINDS.has(kind) ? kind : 'text', text: m.text } as ChatMessage & { runId: string }
    if (m.kind === 'tool' && callKey) calls.set(callKey, entry)
    if (m.kind === 'plan' && m.runId) plans.set(m.runId, entry)
    out.push(entry)
  })
  return out
}

/** The agent's latest answer: what it said after its last step. */
export function lastReply(messages: ChatMessage[]): string | undefined {
  const parts: string[] = []
  for (let i = messages.length - 1; i >= 0; i--) {
    const m = messages[i]
    if (m.role === 'assistant' && m.kind === 'text') parts.unshift(m.text)
    else if (parts.length > 0 || m.role === 'user') break
  }
  const text = parts.join('').trim()
  return text || undefined
}

function readOutcome(text: string): ToolOutcome {
  const divider = text.indexOf(': ')
  return divider >= 0 ? { status: text.slice(0, divider), output: text.slice(divider + 2) } : { status: text, output: '' }
}

const MARKS: Record<string, PlanStep['status']> = { x: 'completed', '-': 'started', ' ': 'pending' }

/** The steps of a plan the plane wrote as a checklist; null for any other text. */
export function readPlan(text: string): PlanStep[] | null {
  const steps: PlanStep[] = []
  for (const line of text.split('\n')) {
    const match = /^- \[([x -])\] (.+)$/.exec(line)
    if (!match) return null
    steps.push({ status: MARKS[match[1]], text: match[2] })
  }
  return steps
}

/** The steps in an agent.plan event. */
export function planSteps(payload: Record<string, unknown> | undefined): PlanStep[] {
  const raw = Array.isArray(payload?.steps) ? (payload.steps as { text?: unknown; status?: unknown }[]) : []
  return raw
    .filter((step) => typeof step?.text === 'string' && step.text.trim())
    .map((step) => ({
      text: String(step.text),
      status: step.status === 'completed' ? 'completed' : step.status === 'in_progress' ? 'started' : 'pending',
    }))
}
