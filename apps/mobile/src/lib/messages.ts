import type { SessionMessage } from './api'

export interface DisplayMessage {
  id: string
  role: string
  kind: string
  text: string
  runId: string
  toolCallId?: string
  /** On a tool: the status it ended with, once it has. */
  outcome?: string
}

// Chain-of-thought is rendered separately and collapsed by default.
const REASONING_KINDS = new Set(['thought', 'thinking', 'reasoning'])
const STREAM_KINDS = new Set(['message.chunk', 'delta', 'reasoning'])

export interface PlanStep {
  text: string
  status: 'pending' | 'started' | 'completed'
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

// Streaming backends append one event per token chunk. Merge consecutive
// chunks from the same run so each logical message renders as one block.
export function groupSessionMessages(messages: SessionMessage[]): DisplayMessage[] {
  const out: DisplayMessage[] = []
  const calls = new Map<string, DisplayMessage>()
  const plans = new Map<string, DisplayMessage>()
  for (let index = 0; index < messages.length; index += 1) {
    const message = messages[index]
    const kind = REASONING_KINDS.has(message.kind) ? 'reasoning' : message.kind
    const previous = out[out.length - 1]
    if (
      STREAM_KINDS.has(kind) &&
      previous &&
      previous.kind === kind &&
      previous.runId === message.runId &&
      previous.role === message.role
    ) {
      previous.text += message.text
      continue
    }
    const callKey = message.toolCallId ? `${message.runId}/${message.toolCallId}` : ''
    const call = kind === 'result' ? calls.get(callKey) : undefined
    if (call) {
      call.outcome = message.text.split(': ', 1)[0] || call.outcome
      continue
    }
    // Each plan is whole and replaces the earlier one of its run.
    const plan = kind === 'plan' ? plans.get(message.runId) : undefined
    if (plan) {
      plan.text = message.text
      continue
    }
    const entry: DisplayMessage = {
      id: message.id ?? `${message.runId}-${message.ts}-${index}`,
      role: message.role,
      kind,
      text: message.text,
      runId: message.runId,
      toolCallId: message.toolCallId,
    }
    if (kind === 'tool' && callKey) calls.set(callKey, entry)
    if (kind === 'plan') plans.set(message.runId, entry)
    out.push(entry)
  }
  // Some ACP backends replay the prior transcript on session resume, and the
  // replay is recorded as output of the new run. Drop assistant blocks whose
  // text already appeared earlier in this session.
  const seen = new Set<string>()
  const deduped: DisplayMessage[] = []
  for (const message of out) {
    if (message.role === 'assistant') {
      const text = message.text.trim()
      // The same command run twice is two calls; a replayed one keeps its id.
      const key = `${message.kind}|${message.toolCallId ?? ''}|${text}`
      if (text && seen.has(key)) continue
      if (text) seen.add(key)
    }
    deduped.push(message)
  }
  return deduped
}
